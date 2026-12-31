package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Unfield/Tern/kit/kittest"

	"petrel/internal/app"
)

// fakeKeel is keel's OIDC provider and keel-mail's JMAP session, as far as
// Petrel uses them: refresh tokens rotate at every use, and a reused one
// revokes the sign-in, as keel does.
type fakeKeel struct {
	t   *testing.T
	srv *httptest.Server
	key ed25519.PrivateKey

	mu        sync.Mutex
	sub       string
	email     string
	mailboxes map[string]string // mbx_… → address
	ttl       time.Duration
	codes     map[string]keelCode
	refresh   map[string]*keelRefresh
	access    map[string][]string // access token → mbx
	refreshes int
	reused    int
	revoked   int
}

type keelCode struct{ nonce, challenge, redirect string }

type keelRefresh struct {
	family int
	used   bool
}

var families int

func newFakeKeel(t *testing.T) *fakeKeel {
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	k := &fakeKeel{t: t, key: key, sub: "usr_ada", email: "ada@keel.test", ttl: 15 * time.Minute,
		mailboxes: map[string]string{"mbx_a": "ada@keel.test", "mbx_b": "ada@papier.test"},
		codes:     map[string]keelCode{}, refresh: map[string]*keelRefresh{}, access: map[string][]string{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		u := k.srv.URL
		writeJSONT(w, map[string]any{"issuer": u, "authorization_endpoint": u + "/authorize", "token_endpoint": u + "/token",
			"jwks_uri": u + "/jwks", "revocation_endpoint": u + "/revoke", "userinfo_endpoint": u + "/userinfo",
			"id_token_signing_alg_values_supported": []string{"EdDSA"}, "response_types_supported": []string{"code"},
			"subject_types_supported": []string{"public"}})
	})
	mux.HandleFunc("GET /jwks", func(w http.ResponseWriter, r *http.Request) {
		pub := k.key.Public().(ed25519.PublicKey)
		writeJSONT(w, map[string]any{"keys": []any{map[string]any{"kty": "OKP", "crv": "Ed25519", "kid": "k1", "alg": "EdDSA", "use": "sig",
			"x": base64.RawURLEncoding.EncodeToString(pub)}}})
	})
	mux.HandleFunc("GET /authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("client_id") != "petrel" || q.Get("code_challenge_method") != "S256" || !strings.HasSuffix(q.Get("redirect_uri"), "/auth/keel/callback") ||
			!slices.Contains(strings.Fields(q.Get("scope")), "mail") || !slices.Contains(strings.Fields(q.Get("scope")), "offline_access") {
			http.Error(w, "bad authorization request: "+r.URL.RawQuery, 400)
			return
		}
		code := rand.Text()
		k.mu.Lock()
		k.codes[code] = keelCode{nonce: q.Get("nonce"), challenge: q.Get("code_challenge"), redirect: q.Get("redirect_uri")}
		k.mu.Unlock()
		http.Redirect(w, r, q.Get("redirect_uri")+"?code="+code+"&state="+url.QueryEscape(q.Get("state")), http.StatusFound)
	})
	mux.HandleFunc("POST /token", k.token)
	mux.HandleFunc("POST /revoke", func(w http.ResponseWriter, r *http.Request) {
		if !clientOK(r) {
			http.Error(w, "invalid_client", 401)
			return
		}
		_ = r.ParseForm()
		k.mu.Lock()
		if rt := k.refresh[r.PostForm.Get("token")]; rt != nil {
			k.revokeFamily(rt.family)
			k.revoked++
		}
		k.mu.Unlock()
	})
	mux.HandleFunc("GET /v1/mail/people", func(w http.ResponseWriter, r *http.Request) {
		// keel's company directory (design-office.md §23.6): only for the
		// user's own mailboxes, only members of the workspace.
		if _, ok := k.bearer(r); !ok {
			w.WriteHeader(401)
			return
		}
		if r.URL.Query().Get("mailbox") != "ada@keel.test" && r.URL.Query().Get("mailbox") != "ada@papier.test" {
			w.WriteHeader(403)
			return
		}
		if r.URL.Query().Get("address") != "grace@keel.test" {
			w.WriteHeader(404)
			return
		}
		writeJSONT(w, map[string]any{"user_id": "usr_grace", "name": "Grace Hopper", "email": "grace@keel.test", "company": "keel",
			"job_title": "Admiral", "department": "Navy", "phone": "+1 555 0100",
			"manager": map[string]any{"user_id": "usr_ada", "name": "Ada", "email": "ada@keel.test"}, "direct_reports": 2})
	})
	mux.HandleFunc("GET /v1/mail/people/pictures", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := k.bearer(r); !ok || r.URL.Query().Get("mailbox") != "ada@keel.test" {
			w.WriteHeader(404) // as a keel without pictures answers
			return
		}
		writeJSONT(w, map[string]any{"pictures": []any{
			map[string]any{"user_id": "usr_grace", "version": "v1", "addresses": []string{"grace@keel.test", "g@keel.test"}},
			map[string]any{"user_id": "usr_../../x", "version": "v1", "addresses": []string{"odd@keel.test"}},
		}})
	})
	mux.HandleFunc("GET /v1/mail/people/picture", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if _, ok := k.bearer(r); !ok || q.Get("mailbox") != "ada@keel.test" || q.Get("v") != "v1" {
			w.WriteHeader(404)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		switch q.Get("user") {
		case "usr_grace":
			_, _ = w.Write([]byte("\xff\xd8\xff\xe0 a face"))
		case "usr_page": // says it is a picture
			_, _ = w.Write([]byte("<script>alert(1)</script>"))
		case "usr_large":
			_, _ = w.Write(append([]byte("\xff\xd8\xff"), make([]byte, 200<<10)...))
		case "usr_svg":
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write([]byte("\xff\xd8\xff"))
		}
	})
	mux.HandleFunc("GET /jmap/session", k.session)
	mux.HandleFunc("POST /jmap/api", k.api)
	k.srv = httptest.NewServer(mux)
	t.Cleanup(k.srv.Close)
	return k
}

// clientOK checks client_secret_basic, whose parts are form-encoded.
func clientOK(r *http.Request) bool {
	id, secret, _ := r.BasicAuth()
	id, _ = url.QueryUnescape(id)
	secret, _ = url.QueryUnescape(secret)
	return id == "petrel" && secret == "a-client-secret-of-32-characters!"
}

func writeJSONT(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (k *fakeKeel) jwt(claims map[string]any) string {
	h, _ := json.Marshal(map[string]any{"alg": "EdDSA", "kid": "k1", "typ": "JWT"})
	c, _ := json.Marshal(claims)
	in := base64.RawURLEncoding.EncodeToString(h) + "." + base64.RawURLEncoding.EncodeToString(c)
	return in + "." + base64.RawURLEncoding.EncodeToString(ed25519.Sign(k.key, []byte(in)))
}

// revokeFamily drops a sign-in's refresh and access tokens; k.mu is held.
func (k *fakeKeel) revokeFamily(f int) {
	for tok, rt := range k.refresh {
		if rt.family == f {
			delete(k.refresh, tok)
		}
	}
	k.access = map[string][]string{}
}

// issue makes the tokens of a sign-in; k.mu is held.
func (k *fakeKeel) issue(family int, nonce string) map[string]any {
	var boxes []string
	for id := range k.mailboxes {
		boxes = append(boxes, id)
	}
	slices.Sort(boxes)
	now := time.Now()
	access := k.jwt(map[string]any{"iss": k.srv.URL, "aud": "mail", "sub": k.sub, "mbx": boxes, "exp": now.Add(k.ttl).Unix(), "jti": rand.Text()})
	k.access[access] = boxes
	refresh := "keel_ort_" + rand.Text()
	k.refresh[refresh] = &keelRefresh{family: family}
	idc := map[string]any{"iss": k.srv.URL, "sub": k.sub, "aud": "petrel", "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
		"email": k.email, "email_verified": true, "name": "Ada Lovelace"}
	if nonce != "" {
		idc["nonce"] = nonce
	}
	return map[string]any{"access_token": access, "token_type": "Bearer", "expires_in": int(k.ttl.Seconds()), "refresh_token": refresh,
		"id_token": k.jwt(idc), "scope": "openid email profile mail offline_access"}
}

func (k *fakeKeel) token(w http.ResponseWriter, r *http.Request) {
	if !clientOK(r) {
		w.WriteHeader(401)
		writeJSONT(w, map[string]any{"error": "invalid_client"})
		return
	}
	_ = r.ParseForm()
	f := r.PostForm
	k.mu.Lock()
	defer k.mu.Unlock()
	fail := func() {
		w.WriteHeader(400)
		writeJSONT(w, map[string]any{"error": "invalid_grant"})
	}
	switch f.Get("grant_type") {
	case "authorization_code":
		c, ok := k.codes[f.Get("code")]
		delete(k.codes, f.Get("code"))
		sum := sha256.Sum256([]byte(f.Get("code_verifier")))
		if !ok || base64.RawURLEncoding.EncodeToString(sum[:]) != c.challenge || f.Get("redirect_uri") != c.redirect {
			fail()
			return
		}
		families++
		writeJSONT(w, k.issue(families, c.nonce))
	case "refresh_token":
		rt := k.refresh[f.Get("refresh_token")]
		if rt == nil {
			fail()
			return
		}
		if rt.used {
			k.reused++
			k.revokeFamily(rt.family)
			fail()
			return
		}
		rt.used = true
		k.refreshes++
		writeJSONT(w, k.issue(rt.family, ""))
	default:
		fail()
	}
}

// bearer returns the mailboxes of a valid access token.
func (k *fakeKeel) bearer(r *http.Request) ([]string, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	boxes, ok := k.access[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
	return boxes, ok && len(boxes) > 0
}

func (k *fakeKeel) session(w http.ResponseWriter, r *http.Request) {
	boxes, ok := k.bearer(r)
	if !ok {
		w.WriteHeader(401)
		return
	}
	accounts := map[string]any{}
	k.mu.Lock()
	for _, id := range boxes {
		if addr, ok := k.mailboxes[id]; ok {
			accounts[id] = map[string]any{"name": addr, "isPersonal": true, "isReadOnly": false,
				"accountCapabilities": map[string]any{"urn:ietf:params:jmap:mail": map[string]any{}, "urn:ietf:params:jmap:submission": map[string]any{}}}
		}
	}
	k.mu.Unlock()
	writeJSONT(w, map[string]any{"capabilities": map[string]any{"urn:ietf:params:jmap:core": map[string]any{}, "urn:ietf:params:jmap:mail": map[string]any{}},
		"accounts": accounts, "primaryAccounts": map[string]string{"urn:ietf:params:jmap:mail": boxes[0]},
		"username": k.sub, "apiUrl": "/jmap/api", "downloadUrl": "/jmap/download/{accountId}/{blobId}/{name}", "uploadUrl": "/jmap/upload/{accountId}/"})
}

func (k *fakeKeel) api(w http.ResponseWriter, r *http.Request) {
	boxes, ok := k.bearer(r)
	if !ok {
		w.WriteHeader(401)
		return
	}
	var req struct {
		MethodCalls [][3]json.RawMessage `json:"methodCalls"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	var out []any
	for _, c := range req.MethodCalls {
		var name, id string
		var args struct {
			AccountID string `json:"accountId"`
		}
		_ = json.Unmarshal(c[0], &name)
		_ = json.Unmarshal(c[1], &args)
		_ = json.Unmarshal(c[2], &id)
		if !slices.Contains(boxes, args.AccountID) {
			out = append(out, []any{"error", map[string]any{"type": "accountNotFound"}, id})
			continue
		}
		switch name {
		case "Mailbox/get":
			out = append(out, []any{name, map[string]any{"accountId": args.AccountID, "state": "1", "list": []any{
				map[string]any{"id": "inbox", "name": "Inbox " + args.AccountID, "role": "inbox", "totalEmails": 0, "unreadEmails": 0}}, "notFound": []any{}}, id})
		case "Email/get", "Identity/get":
			out = append(out, []any{name, map[string]any{"accountId": args.AccountID, "state": "1", "list": []any{}, "notFound": []any{}}, id})
		default:
			out = append(out, []any{"error", map[string]any{"type": "unknownMethod"}, id})
		}
	}
	writeJSONT(w, map[string]any{"methodResponses": out, "sessionState": "1"})
}

func (k *fakeKeel) env(t *testing.T) {
	t.Setenv("PETREL_ALLOW_PRIVATE_HOSTS", "true")
	t.Setenv("PETREL_KEEL_ISSUER", k.srv.URL)
	t.Setenv("PETREL_KEEL_CLIENT_ID", "petrel")
	t.Setenv("PETREL_KEEL_CLIENT_SECRET", "a-client-secret-of-32-characters!")
	t.Setenv("PETREL_KEEL_JMAP_URL", k.srv.URL+"/jmap/session")
	t.Setenv("PETREL_KEEL_ONLY", "true")
	t.Setenv("OAUTH_SECRET", "an-oauth-state-secret-of-32-characters")
}

// signIn goes through keel's sign-in as the browser would.
func (k *fakeKeel) signIn(t *testing.T, c *kittest.Client) {
	t.Helper()
	page := c.Get("/auth/keel/login?next=/mail")
	if page.Status != 303 || !strings.HasPrefix(page.Location(), k.srv.URL+"/authorize") {
		t.Fatalf("keel login: %d %s", page.Status, page.Location())
	}
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := noFollow.Get(page.Location())
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	back, _ := url.Parse(res.Header.Get("Location"))
	if res.StatusCode != 302 || back == nil {
		t.Fatalf("authorize: %d %s", res.StatusCode, b)
	}
	if page := c.Get(back.RequestURI()); page.Status != 303 || page.Location() != "/mail" {
		t.Fatalf("callback: %d %s %s", page.Status, page.Location(), page.Body)
	}
}

func accountEmails(t *testing.T, c *kittest.Client) []string {
	t.Helper()
	var list []app.AccountView
	if status := api(t, c, "GET", "/api/mail/accounts", nil, &list); status != 200 {
		t.Fatalf("accounts: %d", status)
	}
	var out []string
	for _, a := range list {
		if a.Error != "" {
			t.Errorf("%s: %s", a.Email, a.Error)
		}
		if len(a.Mailboxes) != 1 {
			t.Errorf("%s: folders %+v", a.Email, a.Mailboxes)
		}
		out = append(out, a.Email)
	}
	slices.Sort(out)
	return out
}

func clientAt(t *testing.T, dbPath string) *kittest.Client {
	t.Setenv("DATABASE_PATH", dbPath)
	server, err := newServer(slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return kittest.NewClient(t, server)
}

func TestKeelSignIn(t *testing.T) {
	k := newFakeKeel(t)
	k.env(t)
	c := newClient(t)

	// keel is the only way in.
	if page := c.Get("/"); page.Status/100 != 3 || page.Location() != "/login" {
		t.Errorf("home: %d %s", page.Status, page.Location())
	}
	if page := c.Get("/signup"); page.Status/100 != 3 {
		t.Errorf("sign-up is open: %d", page.Status)
	}
	if page := c.Get("/forgot-password"); page.Status/100 != 3 {
		t.Errorf("password reset is open: %d", page.Status)
	}
	if page := c.Get("/login"); page.Status != 200 || !strings.Contains(page.Body, "Sign in with keel") || strings.Contains(page.Body, `type="password"`) ||
		!strings.Contains(page.Body, "data-tern-reload") { // the client router would 404 on /auth/keel/login
		t.Errorf("login page: %d", page.Status)
	}
	if page := c.PostForm("/login", url.Values{"email": {"ada@keel.test"}, "password": {"whatever password"}}); page.Status != 400 {
		t.Errorf("password sign-in: %d", page.Status)
	}

	// One sign-in, every mailbox.
	k.signIn(t, c)
	want := []string{"ada@keel.test", "ada@papier.test"}
	if got := accountEmails(t, c); !slices.Equal(got, want) {
		t.Fatalf("mailboxes after sign-in: %v", got)
	}
	var stored int
	_ = app.Current.DB.QueryRow(`SELECT COUNT(*) FROM mail_accounts WHERE secret LIKE '%keel_ort_%'`).Scan(&stored)
	if stored != 0 {
		t.Errorf("a mailbox row holds its own copy of the refresh token")
	}

	// Tokens that are always about to expire: every request renews, from
	// both mailboxes at once, and no refresh token is ever spent twice.
	k.mu.Lock()
	k.ttl = 30 * time.Second
	k.mu.Unlock()
	expire := func() {
		// The stored grant looks expired, and open connections, whose
		// copies of the token are as good as the grant, are closed.
		if err := app.Current.Mail.ExpireGrantForTest(t.Context(), 1); err != nil {
			t.Fatal(err)
		}
	}
	expire()
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() { defer wg.Done(); accountEmails(t, c) }()
	}
	wg.Wait()
	k.mu.Lock()
	refreshes, reused := k.refreshes, k.reused
	k.mu.Unlock()
	if reused != 0 || refreshes == 0 {
		t.Fatalf("refreshes %d, reused refresh tokens %d", refreshes, reused)
	}

	// A new version starts while this one still runs, on the same database:
	// between them no refresh token is spent twice either.
	first := app.Current
	second, err := app.Open(slog.New(slog.NewTextHandler(io.Discard, nil)))
	app.Current = first
	if err != nil {
		t.Fatal(err)
	}
	for i := range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := []*app.App{first, second}[i%2].Mail.SyncKeel(context.Background(), 1); err != nil {
				t.Errorf("process %d: %v", i%2+1, err)
			}
		}()
	}
	wg.Wait()
	k.mu.Lock()
	refreshes, reused = k.refreshes-refreshes, k.reused
	k.mu.Unlock()
	if reused != 0 || refreshes < 2 {
		t.Fatalf("two processes: refreshes %d, reused refresh tokens %d", refreshes, reused)
	}

	// A mailbox added in keel shows up after the next refresh; one removed
	// goes.
	k.mu.Lock()
	k.mailboxes["mbx_c"] = "info@papier.test"
	delete(k.mailboxes, "mbx_a")
	k.mu.Unlock()
	expire()
	// The removed mailbox fails until the sync after this refresh drops it.
	api(t, c, "GET", "/api/mail/accounts", nil, nil)
	deadline := time.Now().Add(5 * time.Second)
	want = []string{"ada@papier.test", "info@papier.test"}
	for {
		list, _ := app.Current.Mail.List(t.Context(), 1)
		var got []string
		for _, a := range list {
			got = append(got, a.Email)
		}
		slices.Sort(got)
		if slices.Equal(got, want) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("mailboxes after keel changed: %v", got)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if got := accountEmails(t, c); !slices.Equal(got, want) {
		t.Errorf("accounts after keel changed: %v", got)
	}
	if page := c.Get("/settings/mailboxes"); page.Status != 200 || !strings.Contains(page.Body, "your keel account owns") {
		t.Errorf("mailboxes settings: %d", page.Status)
	}
	list, _ := app.Current.Mail.List(t.Context(), 1)
	if page := c.PostForm("/settings/mailboxes?/remove", url.Values{"id": {fmt.Sprint(list[0].ID)}}); page.Status != 400 {
		t.Errorf("removing a keel mailbox: %d", page.Status)
	}

	// Signing out ends the keel sign-in.
	c.PostForm("/logout", url.Values{})
	k.mu.Lock()
	revoked := k.revoked
	k.mu.Unlock()
	if revoked != 1 {
		t.Errorf("revoked at sign-out: %d", revoked)
	}
	if app.Current.Mail.HasGrant(t.Context(), 1) {
		t.Errorf("the grant stayed after signing out")
	}

	// The user is found by keel's ID, not their address.
	k.mu.Lock()
	k.email = "ada@elsewhere.test"
	k.mu.Unlock()
	k.signIn(t, c)
	var users int
	_ = app.Current.DB.QueryRow(`SELECT COUNT(*) FROM tern_users`).Scan(&users)
	if users != 1 {
		t.Errorf("users after signing in with a new address: %d", users)
	}
	if got := accountEmails(t, c); !slices.Equal(got, want) {
		t.Errorf("accounts after signing in again: %v", got)
	}
}

// TestKeelTakesOver: an installation that had other sign-ins switches to
// keel only. Users from before are signed out, and a keel user with the
// same address gets a new Petrel user rather than theirs.
func TestKeelTakesOver(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	before := clientAt(t, dbPath)
	if page := before.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@keel.test"}, "password": {"a long enough password"}}); page.Status != 303 {
		t.Fatalf("sign-up: %d", page.Status)
	}

	k := newFakeKeel(t)
	k.env(t)
	c := clientAt(t, dbPath)
	if page := before.Get("/mail"); page.Status/100 != 3 {
		t.Errorf("the user from before is still signed in: %d", page.Status)
	}
	k.signIn(t, c)
	var id int64
	var email string
	_ = app.Current.DB.QueryRow(`SELECT u.id, u.email FROM tern_users u JOIN tern_identities i ON i.user_id = u.id WHERE i.provider = 'keel'`).Scan(&id, &email)
	if id == 1 || email != "ada@keel.test" {
		t.Errorf("keel user %d %s: joined by address", id, email)
	}
	var old string
	_ = app.Current.DB.QueryRow(`SELECT email FROM tern_users WHERE id = 1`).Scan(&old)
	if old == "ada@keel.test" {
		t.Errorf("the old user kept the address")
	}
}

// Profile cards come from keel's company directory; for everyone else
// the card says found: false.
func TestKeelPeopleCards(t *testing.T) {
	k := newFakeKeel(t)
	k.env(t)
	c := newClient(t)
	k.signIn(t, c)
	var list []app.AccountView
	if status := api(t, c, "GET", "/api/mail/accounts", nil, &list); status != 200 || len(list) == 0 {
		t.Fatalf("accounts: %d %v", status, list)
	}
	var card app.Card
	if status := api(t, c, "POST", "/api/people", map[string]any{"account": list[0].ID, "address": "Grace@keel.test"}, &card); status != 200 {
		t.Fatalf("card: %d", status)
	}
	if !card.Found || card.JobTitle != "Admiral" || card.Manager == nil || card.Manager.Name != "Ada" || card.DirectReports != 2 {
		t.Fatalf("card: %+v", card)
	}
	card = app.Card{}
	if status := api(t, c, "POST", "/api/people", map[string]any{"account": list[0].ID, "address": "someone@example.com"}, &card); status != 200 || card.Found {
		t.Fatalf("stranger: %d %+v", status, card)
	}
	if status := api(t, c, "POST", "/api/people", map[string]any{"account": list[0].ID, "address": "no address"}, nil); status/100 != 4 {
		t.Fatalf("bad address: %d", status)
	}
}

// Pictures come through Petrel: only JPEGs of a sensible size, and none
// where keel has none.
func TestKeelPictures(t *testing.T) {
	k := newFakeKeel(t)
	k.env(t)
	c := newClient(t)
	k.signIn(t, c)
	var list []app.Picture
	if status := api(t, c, "GET", "/api/people/pictures", nil, &list); status != 200 {
		t.Fatalf("pictures: %d", status)
	}
	if len(list) != 1 || !slices.Equal(list[0].Addresses, []string{"grace@keel.test", "g@keel.test"}) || !strings.Contains(list[0].URL, "user=usr_grace") {
		t.Fatalf("pictures: %+v", list)
	}
	get := func(u string) *kittest.Page {
		req, _ := http.NewRequest("GET", c.URL(u), nil)
		return c.Do(req)
	}
	p := get(list[0].URL)
	if p.Status != 200 || p.Body != "\xff\xd8\xff\xe0 a face" {
		t.Fatalf("picture: %d %q", p.Status, p.Body)
	}
	for h, want := range map[string]string{"Content-Type": "image/jpeg", "X-Content-Type-Options": "nosniff", "Cache-Control": "private, max-age=2592000, immutable"} {
		if got := p.Header.Get(h); got != want {
			t.Errorf("%s: %q", h, got)
		}
	}
	for _, change := range [][2]string{{"usr_grace", "usr_page"}, {"usr_grace", "usr_large"}, {"usr_grace", "usr_svg"}, {"usr_grace", "..%2Fx"}, {"v=v1", "v=v2"}, {"account=", "account=9"}} {
		if p := get(strings.Replace(list[0].URL, change[0], change[1], 1)); p.Status != 404 {
			t.Errorf("%s: %d", change[1], p.Status)
		}
	}
}

// Only keel's mailboxes tell admins about reports, and only where the
// operator says that keel does.
func TestKeelTellsAdmins(t *testing.T) {
	for _, on := range []string{"", "true"} {
		t.Setenv("PETREL_REPORT_ADMINS", on)
		k := newFakeKeel(t)
		k.env(t)
		c := newClient(t)
		k.signIn(t, c)
		if _, err := app.Current.DB.Exec(`INSERT INTO mail_accounts (user_id, email, display_name, protocol, settings, secret, color, position, created_at, updated_at)
			SELECT user_id, 'else@where.test', '', protocol, '{"protocol":"jmap","jmapUrl":"https://where.test/jmap","JMAPURL":"https://where.test/jmap"}', secret, color, 9, created_at, updated_at FROM mail_accounts LIMIT 1`); err != nil {
			t.Fatal(err)
		}
		var user int64
		if err := app.Current.DB.QueryRow(`SELECT user_id FROM mail_accounts LIMIT 1`).Scan(&user); err != nil {
			t.Fatal(err)
		}
		list, err := app.Current.Mail.List(t.Context(), user)
		if err != nil || len(list) != 3 {
			t.Fatalf("%v %+v", err, list)
		}
		for _, a := range list {
			if want := on == "true" && a.Email != "else@where.test"; a.TellsAdmins != want {
				t.Errorf("setting %q, %s: %v", on, a.Email, a.TellsAdmins)
			}
		}
	}
}
