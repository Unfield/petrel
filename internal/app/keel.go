package app

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"

	"github.com/Unfield/Tern/accounts"
	"github.com/Unfield/Tern/kit"
	"github.com/Unfield/Tern/plugins/oauth"
	"github.com/Unfield/Tern/sealed"

	"petrel/internal/mail"
)

// Sign-in with keel (keel.run), an OpenID Connect provider for people with
// mailboxes on keel-mail. One sign-in reaches every mailbox the user owns:
// keel's access token is a mail token listing them (mbx), and the JMAP
// session lists them as accounts. Petrel connects each one and keeps no
// password, only the grant: the access and refresh tokens, sealed, once per
// user. keel rotates the refresh token at every use and treats a reused one
// as stolen, revoking the sign-in, so the mailboxes share that one grant and
// renew it one at a time.
//
//	PETREL_KEEL_ISSUER         https://api.keel.run
//	PETREL_KEEL_CLIENT_ID      the client configured in keel (KEEL_OIDC_CLIENTS)
//	PETREL_KEEL_CLIENT_SECRET
//	PETREL_KEEL_JMAP_URL       keel-mail's JMAP session, https://jmap.<mail domain>/.well-known/jmap
//	PETREL_KEEL_CALDAV_URL     keel-mail's calendars, https://dav.<mail domain>/dav/cal/ (optional)
//	PETREL_KEEL_ONLY=true      keel is the only way to sign in
//
// The client's redirect URL is <BASE_URL>/auth/keel/callback. Petrel runs as
// one instance with SQLite, so an in-process lock per user is enough.

// KeelProvider is the name of keel's sign-in and of its mailboxes' OAuth.
const KeelProvider = "keel"

// Keel is sign-in with keel, when it's set up.
type Keel struct {
	issuer, clientID, clientSecret, jmapURL, caldavURL string
	// Only: keel is the only way to sign in; passwords, passkeys, sign-up
	// and other providers are off, and mailboxes come from keel alone.
	Only bool
	http *http.Client

	mu        sync.Mutex
	endpoints *keelEndpoints

	locks  sync.Map       // user ID → *sync.Mutex, around renewing the grant
	busy   sync.WaitGroup // renewals under way, which a shutdown waits for
	syncs  sync.Map       // user ID → *sync.Mutex, around connecting mailboxes
	synced sync.Map       // user ID → time.Time of the last sync
}

type keelEndpoints struct {
	Issuer     string `json:"issuer"`
	Token      string `json:"token_endpoint"`
	Revocation string `json:"revocation_endpoint"`
}

func loadKeel() (*Keel, error) {
	issuer := strings.TrimRight(os.Getenv("PETREL_KEEL_ISSUER"), "/")
	only := os.Getenv("PETREL_KEEL_ONLY") == "true"
	if issuer == "" {
		if only {
			return nil, errors.New("app: PETREL_KEEL_ONLY=true needs PETREL_KEEL_ISSUER")
		}
		return nil, nil
	}
	k := &Keel{issuer: issuer, clientID: os.Getenv("PETREL_KEEL_CLIENT_ID"), clientSecret: os.Getenv("PETREL_KEEL_CLIENT_SECRET"),
		jmapURL: os.Getenv("PETREL_KEEL_JMAP_URL"), caldavURL: os.Getenv("PETREL_KEEL_CALDAV_URL"), Only: only, http: &http.Client{Timeout: 20 * time.Second}}
	if k.clientID == "" || k.clientSecret == "" {
		return nil, errors.New("app: sign-in with keel needs PETREL_KEEL_CLIENT_ID and PETREL_KEEL_CLIENT_SECRET")
	}
	if k.jmapURL == "" {
		return nil, errors.New("app: sign-in with keel needs PETREL_KEEL_JMAP_URL, keel-mail's JMAP session")
	}
	return k, nil
}

// signInProvider is keel's provider for plugins/oauth. The mail scope makes
// the access token a mail token; offline_access brings the refresh token.
func (k *Keel) signInProvider() *oauth.Provider {
	return oauth.OIDC(KeelProvider, "keel", k.issuer, k.clientID, k.clientSecret,
		"openid", "email", "profile", "mail", "offline_access")
}

// discover reads the token and revocation endpoints, once.
func (k *Keel) discover(ctx context.Context) (*keelEndpoints, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.endpoints != nil {
		return k.endpoints, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, k.issuer+"/.well-known/openid-configuration", nil)
	if err != nil {
		return nil, err
	}
	res, err := k.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("app: keel discovery: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("app: keel discovery: %s", res.Status)
	}
	var e keelEndpoints
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&e); err != nil {
		return nil, fmt.Errorf("app: keel discovery: %w", err)
	}
	if strings.TrimRight(e.Issuer, "/") != k.issuer || e.Token == "" {
		return nil, fmt.Errorf("app: keel discovery: issuer %q or token endpoint doesn't fit", e.Issuer)
	}
	k.endpoints = &e
	return k.endpoints, nil
}

func (k *Keel) config(ctx context.Context) (*oauth2.Config, error) {
	e, err := k.discover(ctx)
	if err != nil {
		return nil, err
	}
	return &oauth2.Config{ClientID: k.clientID, ClientSecret: k.clientSecret,
		Endpoint: oauth2.Endpoint{TokenURL: e.Token, AuthStyle: oauth2.AuthStyleInHeader}}, nil
}

// revoke ends a grant at keel: revoking its refresh token revokes the
// whole sign-in there.
func (k *Keel) revoke(ctx context.Context, refreshToken string) error {
	e, err := k.discover(ctx)
	if err != nil {
		return err
	}
	if e.Revocation == "" || refreshToken == "" {
		return nil
	}
	form := url.Values{"token": {refreshToken}, "token_type_hint": {"refresh_token"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.Revocation, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(url.QueryEscape(k.clientID), url.QueryEscape(k.clientSecret))
	res, err := k.http.Do(req)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("app: keel revoke: %s", res.Status)
	}
	return nil
}

func userLock(m *sync.Map, userID int64) *sync.Mutex {
	l, _ := m.LoadOrStore(userID, &sync.Mutex{})
	return l.(*sync.Mutex)
}

// grantLease is longer than anything done under it.
const grantLease = 40 * time.Second

// lockGrant keeps everyone else from a user's grant, in this process and in
// another on the same database. The function it returns lets go.
func (m *MailAccounts) lockGrant(ctx context.Context, userID int64) (func(), error) {
	k := m.keel
	k.busy.Add(1)
	l := userLock(&k.locks, userID)
	l.Lock()
	name := "grant:" + strconv.FormatInt(userID, 10)
	if err := m.leases.Wait(ctx, name, grantLease); err != nil {
		l.Unlock()
		k.busy.Done()
		return nil, err
	}
	return func() {
		m.leases.Drop(context.WithoutCancel(ctx), name)
		l.Unlock()
		k.busy.Done()
	}, nil
}

// finishRenewals waits for renewals under way: keel has spent the old
// refresh token by then, so a new one that isn't kept ends the sign-in.
func (a *App) finishRenewals(ctx context.Context) error {
	if a.Keel == nil {
		return nil
	}
	done := make(chan struct{})
	go func() { a.Keel.busy.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
	}
	return nil
}

// tokenMailboxes reads mbx from keel's access token: the mailboxes it is
// for. It came from keel's token endpoint over TLS, and keel-mail checks
// its signature; Petrel only compares it.
func tokenMailboxes(access string) ([]string, bool) {
	parts := strings.Split(access, ".")
	if len(parts) != 3 {
		return nil, false
	}
	b, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, false
	}
	var c struct {
		Mailboxes *[]string `json:"mbx"`
	}
	if json.Unmarshal(b, &c) != nil || c.Mailboxes == nil {
		return nil, false
	}
	out := slices.Clone(*c.Mailboxes)
	slices.Sort(out)
	return out, true
}

// Grants: one row per user and provider in oauth_grants.

func (m *MailAccounts) loadGrant(ctx context.Context, userID int64) (*mail.OAuth, []string, error) {
	var secret sealed.String
	var boxes string
	err := m.db.QueryRowContext(ctx, `SELECT secret, mailboxes FROM oauth_grants WHERE user_id = ? AND provider = ?`, userID, KeelProvider).Scan(&secret, &boxes)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, mail.ErrAuth
	}
	if err != nil {
		return nil, nil, err
	}
	var o mail.OAuth
	if err := json.Unmarshal([]byte(secret), &o); err != nil {
		return nil, nil, err
	}
	var list []string
	_ = json.Unmarshal([]byte(boxes), &list)
	return &o, list, nil
}

func (m *MailAccounts) saveGrant(ctx context.Context, userID int64, o mail.OAuth) error {
	o.Provider = KeelProvider
	secret, _ := json.Marshal(o)
	boxes, _ := tokenMailboxes(o.AccessToken)
	if boxes == nil {
		boxes = []string{}
	}
	list, _ := json.Marshal(boxes)
	_, err := m.db.ExecContext(ctx, `INSERT INTO oauth_grants (user_id, provider, secret, mailboxes, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (user_id, provider) DO UPDATE SET secret = excluded.secret, mailboxes = excluded.mailboxes, updated_at = excluded.updated_at`,
		userID, KeelProvider, sealed.String(secret), string(list), time.Now().UnixMilli())
	return err
}

func (m *MailAccounts) dropGrant(ctx context.Context, userID int64) {
	_, _ = m.db.ExecContext(ctx, `DELETE FROM oauth_grants WHERE user_id = ? AND provider = ?`, userID, KeelProvider)
}

// keelRefresher renews the user's shared grant, for any of their mailboxes.
// Under the user's lock it reads the grant again: if another mailbox renewed
// it meanwhile, that token is taken instead of spending the refresh token a
// second time, which keel would take for theft.
func (m *MailAccounts) keelRefresher(userID int64) func(ctx context.Context, o *mail.OAuth) error {
	return func(ctx context.Context, o *mail.OAuth) error {
		k := m.keel
		if k == nil {
			return errors.New("app: sign-in with keel isn't set up")
		}
		// The rotation must finish once started: keel has spent the old
		// refresh token by the time it answers.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		unlock, err := m.lockGrant(ctx, userID)
		if err != nil {
			return err
		}
		defer unlock()
		g, before, err := m.loadGrant(ctx, userID)
		if err != nil {
			return err
		}
		if time.Until(g.Expiry) > time.Minute {
			*o = *g
			return nil
		}
		conf, err := k.config(ctx)
		if err != nil {
			return err
		}
		ctx = context.WithValue(ctx, oauth2.HTTPClient, k.http)
		tok, err := conf.TokenSource(ctx, &oauth2.Token{RefreshToken: g.RefreshToken, Expiry: time.Unix(0, 0)}).Token()
		if err != nil {
			var re *oauth2.RetrieveError
			if errors.As(err, &re) && re.ErrorCode == "invalid_grant" {
				// Revoked or expired at keel: signing in again starts anew.
				m.dropGrant(ctx, userID)
			}
			return err
		}
		n := mail.OAuth{Provider: KeelProvider, AccessToken: tok.AccessToken, RefreshToken: tok.RefreshToken, Expiry: tok.Expiry}
		if n.RefreshToken == "" {
			n.RefreshToken = g.RefreshToken
		}
		if err := m.saveGrant(ctx, userID, n); err != nil {
			return err
		}
		*o = n
		if after, ok := tokenMailboxes(n.AccessToken); ok && !slices.Equal(after, before) {
			// A mailbox was added or removed in keel.
			go func() {
				sctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				if err := m.SyncKeel(sctx, userID); err != nil {
					m.logger.Warn("keel: updating mailboxes", "user", userID, "err", err)
				}
			}()
		}
		return nil
	}
}

// keelCreds fills a keel mailbox's credentials from the user's grant.
func (m *MailAccounts) keelCreds(ctx context.Context, userID int64, c *mail.Credentials) error {
	g, _, err := m.loadGrant(ctx, userID)
	if err != nil {
		return err
	}
	c.OAuth = g
	return nil
}

func isKeel(c mail.Credentials) bool { return c.OAuth != nil && c.OAuth.Provider == KeelProvider }

// SyncKeel connects every mailbox the user's keel sign-in reaches, updates
// renamed ones and disconnects those keel no longer lists (their mail stays
// on keel-mail).
func (m *MailAccounts) SyncKeel(ctx context.Context, userID int64) error {
	k := m.keel
	if k == nil {
		return nil
	}
	l := userLock(&k.syncs, userID)
	l.Lock()
	defer l.Unlock()
	k.synced.Store(userID, time.Now())
	g, _, err := m.loadGrant(ctx, userID)
	if err != nil {
		return err
	}
	opts := m.opts
	opts.Refresh = m.keelRefresher(userID)
	c := mail.Credentials{OAuth: g}
	// Renew first if needed, so mbx is current.
	if time.Until(g.Expiry) < time.Minute {
		if err := opts.Refresh(ctx, c.OAuth); err != nil {
			return err
		}
	}
	var found []mail.JMAPAccount
	if boxes, ok := tokenMailboxes(c.OAuth.AccessToken); !ok || len(boxes) > 0 {
		// keel-mail refuses a token without mailboxes, so ask only when
		// there are some.
		if found, err = mail.JMAPAccounts(ctx, mail.Settings{Protocol: mail.JMAP, JMAPURL: k.jmapURL}, c, opts); err != nil {
			return err
		}
	}
	return m.reconcileKeel(ctx, userID, found)
}

// SyncKeelSoon syncs when the last sync is more than five minutes old, for
// pages that show the mailboxes.
func (m *MailAccounts) SyncKeelSoon(ctx context.Context, userID int64) {
	if m.keel == nil {
		return
	}
	if t, ok := m.keel.synced.Load(userID); ok && time.Since(t.(time.Time)) < 5*time.Minute {
		return
	}
	if _, _, err := m.loadGrant(ctx, userID); err != nil {
		return
	}
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := m.SyncKeel(sctx, userID); err != nil {
		m.logger.Warn("keel: updating mailboxes", "user", userID, "err", err)
	}
}

func (m *MailAccounts) reconcileKeel(ctx context.Context, userID int64, found []mail.JMAPAccount) error {
	list, err := m.List(ctx, userID)
	if err != nil {
		return err
	}
	byAccount := map[string]*stored{}
	byEmail := map[string]*stored{}
	for _, a := range list {
		if a.Shared != nil {
			continue // someone else's, kept by their sign-in
		}
		s, err := m.get(ctx, userID, a.ID)
		if err != nil {
			return err
		}
		byEmail[s.Email] = s
		if isKeel(s.creds) {
			byAccount[s.settings.AccountID] = s
		}
	}
	name := ""
	if u, err := m.users(ctx, userID); err == nil {
		name = u
	}
	keep := map[int64]bool{}
	for _, f := range found {
		email := strings.ToLower(f.Name)
		if !strings.Contains(email, "@") {
			continue
		}
		s := mail.Settings{Protocol: mail.JMAP, Username: email, JMAPURL: m.keel.jmapURL, AccountID: f.ID, CalDAV: m.keel.caldavURL}
		c := mail.Credentials{Username: email, OAuth: &mail.OAuth{Provider: KeelProvider}}
		row := byAccount[f.ID]
		if row == nil {
			// The address may be connected already, with a password from
			// before: it moves over to keel, keeping its signatures.
			row = byEmail[email]
		}
		if row != nil {
			keep[row.ID] = true
			if row.Email == email && isKeel(row.creds) && row.settings == s {
				continue
			}
			if err := m.update(ctx, userID, row.ID, email, s, c); err != nil {
				m.logger.Warn("keel: updating a mailbox", "user", userID, "mailbox", f.ID, "err", err)
			}
			continue
		}
		a, err := m.Create(ctx, userID, email, name, s, c)
		if err != nil {
			m.logger.Warn("keel: connecting a mailbox", "user", userID, "mailbox", f.ID, "err", err)
			continue
		}
		keep[a.ID] = true
	}
	for _, s := range byAccount {
		if !keep[s.ID] {
			if err := m.Delete(ctx, userID, s.ID); err != nil && !errors.Is(err, ErrNoAccount) {
				return err
			}
		}
	}
	return nil
}

// update replaces a mailbox's address, settings and credentials.
func (m *MailAccounts) update(ctx context.Context, userID, id int64, email string, s mail.Settings, c mail.Credentials) error {
	settings, _ := json.Marshal(s)
	secret, _ := json.Marshal(c)
	_, err := m.db.ExecContext(ctx, `UPDATE mail_accounts SET email = ?, settings = ?, secret = ?, protocol = ?, updated_at = ? WHERE id = ? AND user_id = ?`,
		email, string(settings), sealed.String(secret), string(s.Protocol), time.Now().UnixMilli(), id, userID)
	return err
}

// users returns a user's name, for new mailboxes' sender name.
func (m *MailAccounts) users(ctx context.Context, userID int64) (string, error) {
	var name string
	err := m.db.QueryRowContext(ctx, `SELECT name FROM tern_users WHERE id = ?`, userID).Scan(&name)
	return name, err
}

// Managed reports whether a mailbox comes from keel, which adds and removes
// it.
func (m *MailAccounts) Managed(ctx context.Context, userID, id int64) bool {
	s, err := m.get(ctx, userID, id)
	return err == nil && isKeel(s.creds)
}

// Sign-in.

// KeelOnly reports whether keel is the only way to sign in.
func (a *App) KeelOnly() bool { return a.Keel != nil && a.Keel.Only }

// onLogin signs in after plugins/oauth checked the provider's answer.
func (a *App) onLogin(ctx *kit.Ctx, id oauth.Identity) error {
	if id.Provider == KeelProvider {
		return a.keelSignIn(ctx, id)
	}
	_, err := a.Accounts.SignInWith(ctx, accounts.Identity{
		Provider: id.Provider, Subject: id.Subject, Email: id.Email, EmailVerified: id.EmailVerified, Name: id.Name,
	})
	return signInResult(ctx, a.Accounts, err)
}

// signInResult answers a sign-in with another provider as plugins/oauth
// does when it signs in to accounts itself.
func signInResult(ctx *kit.Ctx, acc *accounts.Accounts, err error) error {
	code := ""
	switch {
	case err == nil:
		return nil
	case errors.Is(err, accounts.ErrTwoStepRequired):
		return kit.Redirect(http.StatusSeeOther, ctx.BasePath()+acc.TwoStepPath())
	case errors.Is(err, accounts.ErrEmailUnverified):
		code = "unverified"
	case errors.Is(err, accounts.ErrIdentityTaken):
		code = "taken"
	case errors.Is(err, accounts.ErrIdentityNoEmail):
		code = "no_email"
	case errors.Is(err, accounts.ErrTooManyAttempts):
		code = "limited"
	default:
		return err
	}
	slog.Default().Warn("oauth: sign-in failed", "reason", code, "err", err)
	return kit.Redirect(http.StatusSeeOther, ctx.BasePath()+"/login?error="+code)
}

// identityUser finds the user a provider's subject is linked to: keel's
// users are found by their keel ID (usr_…), never by address.
func (a *App) identityUser(ctx context.Context, provider, subject string) (int64, error) {
	var id int64
	err := a.DB.QueryRowContext(ctx, `SELECT user_id FROM tern_identities WHERE provider = ? AND subject = ?`, provider, subject).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

func (a *App) keelSignIn(ctx *kit.Ctx, id oauth.Identity) error {
	k := a.Keel
	linked, err := a.identityUser(ctx, KeelProvider, id.Subject)
	if err != nil {
		return err
	}
	if cur := accounts.Current(ctx); cur != nil && k.Only && cur.ID != linked {
		// Someone else's session, from before keel was the only way in.
		if err := a.Accounts.SignOut(ctx); err != nil {
			return err
		}
	}
	if linked == 0 && accounts.Current(ctx) == nil {
		// A new keel user is never joined to a Petrel user by address.
		if u, err := a.Accounts.UserByEmail(ctx, id.Email); err != nil {
			return err
		} else if u != nil {
			if !k.Only {
				// Sign in to that account and link keel from there.
				return signInResult(ctx, a.Accounts, accounts.ErrEmailUnverified)
			}
			// Only keel signs in here: the address belongs to a user from
			// before (direct sign-in), who can't sign in any more.
			if err := a.retireUser(ctx, u.ID, true); err != nil {
				return err
			}
		}
	}
	_, err = a.Accounts.SignInWith(ctx, accounts.Identity{
		Provider: KeelProvider, Subject: id.Subject, Email: id.Email, EmailVerified: id.EmailVerified, Name: id.Name,
	})
	if err != nil && !errors.Is(err, accounts.ErrTwoStepRequired) {
		return signInResult(ctx, a.Accounts, err)
	}
	userID, lerr := a.identityUser(ctx, KeelProvider, id.Subject)
	if lerr != nil || userID == 0 {
		return errors.Join(errors.New("app: keel sign-in left no linked user"), lerr)
	}
	if id.Token != nil {
		old, _, _ := a.Mail.loadGrant(ctx, userID)
		unlock, serr := a.Mail.lockGrant(ctx, userID)
		if serr != nil {
			return serr
		}
		serr = a.Mail.saveGrant(ctx, userID, mail.OAuth{AccessToken: id.Token.AccessToken, RefreshToken: id.Token.RefreshToken, Expiry: id.Token.Expiry})
		unlock()
		if serr != nil {
			return serr
		}
		if old != nil && old.RefreshToken != id.Token.RefreshToken {
			// The sign-in before this one, from another device, is replaced.
			go func() {
				rctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer cancel()
				_ = k.revoke(rctx, old.RefreshToken)
			}()
		}
		sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
		defer cancel()
		if err := a.Mail.SyncKeel(sctx, userID); err != nil {
			slog.Default().Warn("keel: connecting mailboxes", "user", userID, "err", err)
		}
	}
	return signInResult(ctx, a.Accounts, err)
}

// retireUser signs out a user who can't sign in any more and forgets their
// mailbox passwords. With freeEmail their address goes too, for a keel user
// to have it.
func (a *App) retireUser(ctx context.Context, userID int64, freeEmail bool) error {
	list, err := a.Mail.List(ctx, userID)
	if err != nil {
		return err
	}
	for _, m := range list {
		if err := a.Mail.Delete(ctx, userID, m.ID); err != nil && !errors.Is(err, ErrNoAccount) {
			return err
		}
	}
	if err := a.Accounts.SignOutUser(ctx, userID); err != nil {
		return err
	}
	if freeEmail {
		_, err = a.DB.ExecContext(ctx, `UPDATE tern_users SET email = ? WHERE id = ?`, "retired-"+strconv.FormatInt(userID, 10)+"@petrel.invalid", userID)
	}
	return err
}

// RetireOthers runs at start when keel is the only way in: users who can't
// sign in with keel are signed out and their stored mailbox passwords
// forgotten.
func (a *App) RetireOthers(ctx context.Context) error {
	if !a.KeelOnly() {
		return nil
	}
	rows, err := a.DB.QueryContext(ctx, `SELECT id FROM tern_users WHERE id NOT IN (SELECT user_id FROM tern_identities WHERE provider = ?)`, KeelProvider)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		if err := a.retireUser(ctx, id, false); err != nil {
			return err
		}
	}
	if len(ids) > 0 {
		slog.Default().Info("keel: signed out users who don't sign in with keel", "users", len(ids))
	}
	return nil
}

// KeelSignOut ends the keel sign-in with the user's last Petrel session:
// the grant is revoked at keel and forgotten here. With other devices still
// signed in it stays, since they share it.
func (a *App) KeelSignOut(ctx *kit.Ctx, userID int64) {
	if a.Keel == nil {
		return
	}
	if sessions, err := a.Accounts.Sessions(ctx); err == nil && len(sessions) > 1 {
		return
	}
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	unlock, err := a.Mail.lockGrant(rctx, userID)
	if err != nil {
		slog.Default().Warn("keel: ending the sign-in", "user", userID, "err", err)
		return
	}
	defer unlock()
	g, _, err := a.Mail.loadGrant(rctx, userID)
	if err != nil {
		return
	}
	if err := a.Keel.revoke(rctx, g.RefreshToken); err != nil {
		slog.Default().Warn("keel: revoking the sign-in", "user", userID, "err", err)
	}
	a.Mail.dropGrant(rctx, userID)
}

// StartPlugin runs at start, after the migrations: with keel the only way
// in, users from before are signed out (RetireOthers).
func (a *App) StartPlugin() kit.Plugin { return startPlugin{a} }

type startPlugin struct{ a *App }

func (startPlugin) Name() string { return "petrel-start" }

func (p startPlugin) Setup(s *kit.Setup) error {
	s.OnStart(p.a.RetireOthers)
	s.OnStart(p.a.Push.Start)
	s.OnShutdown(p.a.Push.Stop)
	s.OnShutdown(p.a.finishRenewals)
	return nil
}

// HasGrant reports whether the user's keel sign-in is stored.
func (m *MailAccounts) HasGrant(ctx context.Context, userID int64) bool {
	_, _, err := m.loadGrant(ctx, userID)
	return err == nil
}

// ExpireGrantForTest makes the user's grant look expired and closes the
// open connections, whose copies of the token would last: for tests of
// renewing it.
func (m *MailAccounts) ExpireGrantForTest(ctx context.Context, userID int64) error {
	g, _, err := m.loadGrant(ctx, userID)
	if err != nil {
		return err
	}
	g.Expiry = time.Now()
	secret, _ := json.Marshal(g)
	if _, err := m.db.ExecContext(ctx, `UPDATE oauth_grants SET secret = ? WHERE user_id = ? AND provider = ?`, sealed.String(secret), userID, KeelProvider); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, c := range m.providers {
		c.p.Close()
		delete(m.providers, id)
	}
	return nil
}
