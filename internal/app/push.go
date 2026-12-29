package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/Unfield/Tern/sealed"
)

// Push tells devices about new mail with Web Push, so a phone hears of it
// while Petrel isn't open. While a user has a device subscribed, Push
// watches their mailboxes the way an open tab does, and sends a
// notification for each new unread message in an inbox.
type Push struct {
	db     *sql.DB
	mail   *MailAccounts
	logger *slog.Logger
	client *http.Client

	// Public is the VAPID public key the browser subscribes with.
	Public  string
	private string
	// subscriber is the contact push services see: BASE_URL, or a mailto.
	subscriber string

	// Of several processes on one database, one watches: the one that
	// holds the lease.
	leases  *Leases
	stop    context.CancelFunc
	stopped chan struct{}

	mu      sync.Mutex
	leading bool
	users   map[int64]context.CancelFunc
}

// pushLease is how long the watching stays with a process that died;
// one that stops hands over at once.
const pushLease = 30 * time.Second

// ErrPushEndpoint is a subscription to a URL that isn't a known push
// service: Petrel only sends to those, so a subscription can't make it
// call anywhere else.
var ErrPushEndpoint = errors.New("push: not a known push service")

// pushHosts are the push services of Chrome, Edge, Firefox and Safari. A
// host matches if it is one of these or ends with one starting with a dot.
var pushHosts = []string{
	"fcm.googleapis.com", "android.googleapis.com",
	"updates.push.services.mozilla.com", ".push.services.mozilla.com",
	"web.push.apple.com", ".push.apple.com",
	".notify.windows.com",
}

func pushHostAllowed(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Port() != "" || u.User != nil {
		return false
	}
	h := strings.ToLower(u.Hostname())
	for _, a := range pushHosts {
		if h == strings.TrimPrefix(a, ".") || (strings.HasPrefix(a, ".") && strings.HasSuffix(h, a)) {
			return true
		}
	}
	return false
}

// NewPush makes the notifier. Its keys load at start, after the
// migrations (Start).
func NewPush(db *sql.DB, mail *MailAccounts, logger *slog.Logger) *Push {
	p := &Push{db: db, mail: mail, logger: logger, leases: NewLeases(db), users: map[int64]context.CancelFunc{},
		client: &http.Client{Timeout: 15 * time.Second}}
	p.subscriber = os.Getenv("PETREL_PUSH_CONTACT")
	if p.subscriber == "" {
		p.subscriber = os.Getenv("BASE_URL")
	}
	if p.subscriber == "" {
		p.subscriber = "mailto:postmaster@localhost"
	}
	return p
}

// loadKeys reads the VAPID key pair, making it on first start.
func (p *Push) loadKeys(ctx context.Context) error {
	var priv sealed.String
	err := p.db.QueryRowContext(ctx, `SELECT public_key, private_key FROM push_keys WHERE id = 1`).Scan(&p.Public, &priv)
	if errors.Is(err, sql.ErrNoRows) {
		private, public, err := webpush.GenerateVAPIDKeys()
		if err != nil {
			return err
		}
		if _, err := p.db.ExecContext(ctx, `INSERT INTO push_keys (id, public_key, private_key) VALUES (1, ?, ?)`, public, sealed.String(private)); err != nil {
			return err
		}
		p.Public, p.private = public, private
		return nil
	}
	if err != nil {
		return err
	}
	p.private = string(priv)
	return nil
}

// PushSubscription is what the browser's PushManager hands out.
type PushSubscription struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

// Subscribe keeps a device's subscription and starts watching the user's
// mail for it.
func (p *Push) Subscribe(ctx context.Context, userID int64, s PushSubscription, lang string) error {
	if !pushHostAllowed(s.Endpoint) || len(s.Endpoint) > 2000 {
		return ErrPushEndpoint
	}
	if s.Keys.P256dh == "" || s.Keys.Auth == "" || len(s.Keys.P256dh) > 200 || len(s.Keys.Auth) > 100 {
		return errors.New("push: the subscription has no keys")
	}
	if lang != "de" {
		lang = "en"
	}
	_, err := p.db.ExecContext(ctx, `INSERT INTO push_subscriptions (user_id, endpoint, p256dh, auth, lang, created_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (endpoint) DO UPDATE SET user_id = excluded.user_id, p256dh = excluded.p256dh, auth = excluded.auth, lang = excluded.lang`,
		userID, s.Endpoint, s.Keys.P256dh, s.Keys.Auth, lang, time.Now().UnixMilli())
	if err != nil {
		return err
	}
	p.watch(userID)
	return nil
}

// Unsubscribe forgets a device. With no device left, the watching stops.
func (p *Push) Unsubscribe(ctx context.Context, userID int64, endpoint string) error {
	if _, err := p.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE user_id = ? AND endpoint = ?`, userID, endpoint); err != nil {
		return err
	}
	p.stopIfNone(ctx, userID)
	return nil
}

func (p *Push) stopIfNone(ctx context.Context, userID int64) {
	var n int
	if err := p.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM push_subscriptions WHERE user_id = ?`, userID).Scan(&n); err != nil || n > 0 {
		return
	}
	// A device that comes later starts anew.
	_, _ = p.db.ExecContext(ctx, `DELETE FROM push_known WHERE user_id = ?`, userID)
	p.mu.Lock()
	defer p.mu.Unlock()
	if cancel, ok := p.users[userID]; ok {
		cancel()
		delete(p.users, userID)
	}
}

// Start loads the keys and watches the mail of every user with a
// subscribed device, as soon as no other process does.
func (p *Push) Start(ctx context.Context) error {
	if err := p.loadKeys(ctx); err != nil {
		return err
	}
	held, err := p.lead(ctx)
	if err != nil {
		return err
	}
	run, cancel := context.WithCancel(context.WithoutCancel(ctx))
	p.stop, p.stopped = cancel, make(chan struct{})
	go p.keepLeading(run, held)
	return nil
}

// lead starts watching if this process gets the lease.
func (p *Push) lead(ctx context.Context) (bool, error) {
	held, err := p.leases.Take(ctx, "push", pushLease)
	if err != nil || !held {
		return false, err
	}
	p.mu.Lock()
	p.leading = true
	p.mu.Unlock()
	return true, p.watchAll(ctx)
}

// keepLeading renews the lease, or waits for it, until the server stops.
func (p *Push) keepLeading(ctx context.Context, held bool) {
	defer close(p.stopped)
	renewed := time.Now()
	for {
		wait := time.Second
		if held {
			wait = pushLease / 3
		}
		if !sleep(ctx, wait) {
			return
		}
		if !held {
			var err error
			if held, err = p.lead(ctx); err != nil && ctx.Err() == nil {
				p.logger.Warn("push: taking over", "err", err)
			}
			renewed = time.Now()
			continue
		}
		ok, err := p.leases.Take(ctx, "push", pushLease)
		if ok {
			renewed = time.Now()
		} else if err == nil || time.Since(renewed) > pushLease {
			// Another process has it, after this one stood still.
			held = false
			p.unwatchAll()
		}
	}
}

func (p *Push) watchAll(ctx context.Context) error {
	rows, err := p.db.QueryContext(ctx, `SELECT DISTINCT user_id FROM push_subscriptions`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var users []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		users = append(users, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range users {
		p.watch(id)
	}
	return nil
}

// Stop ends all watching, on shutdown, and lets the next process begin.
func (p *Push) Stop(ctx context.Context) error {
	if p.stop != nil {
		p.stop()
		<-p.stopped
	}
	p.unwatchAll()
	p.leases.Drop(context.WithoutCancel(ctx), "push")
	return nil
}

func (p *Push) unwatchAll() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.leading = false
	for id, cancel := range p.users {
		cancel()
		delete(p.users, id)
	}
}

func (p *Push) watch(userID int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.users[userID]; ok || !p.leading {
		return // watched already, or by the process that leads
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.users[userID] = cancel
	go p.run(ctx, userID)
	go p.reminders(ctx, userID)
}

// resubscribe is how often the watching starts over: it picks up mailboxes
// added since, and connections that gave up.
const resubscribe = 20 * time.Minute

func (p *Push) run(ctx context.Context, userID int64) {
	var known map[string]bool
	// The last round stays subscribed until the next one is, so the
	// mail connections it holds aren't closed and opened again.
	prev := func() {}
	defer func() { prev() }()
	for ctx.Err() == nil {
		// A timer, not a deadline, ends the round: the round's context must
		// live until the next one has subscribed.
		round, cancel := context.WithCancel(ctx)
		next := time.After(resubscribe)
		changes, err := p.mail.Subscribe(round, userID)
		prev()
		prev = cancel
		if err != nil {
			p.logger.Warn("push: watching mail failed", "user", userID, "err", err)
			if !sleep(ctx, time.Minute) {
				return
			}
			continue
		}
		var debounce, held <-chan time.Time
		// Mail that came in focus time is told of at its end.
		look := func() {
			var until time.Time
			known, until = p.check(round, userID, known)
			held = nil
			if !until.IsZero() {
				held = time.After(time.Until(until) + time.Second)
			}
		}
		if known == nil {
			known = p.loadKnown(round, userID)
		}
		if known == nil {
			known = p.unread(round, userID) // what's there already isn't news
			p.saveKnown(round, userID, known)
		} else {
			look() // mail that came between rounds, or while no server ran
		}
	loop:
		for {
			select {
			case <-ctx.Done():
				return
			case <-next:
				break loop
			case _, ok := <-changes:
				if !ok {
					// The hub let go early: wait a little before the next round.
					if !sleep(ctx, 10*time.Second) {
						return
					}
					break loop
				}
				if debounce == nil {
					debounce = time.After(2 * time.Second)
				}
			case <-debounce:
				debounce = nil
				look()
			case <-held:
				look()
			}
		}
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// loadKnown is the list the last process left, or nil.
func (p *Push) loadKnown(ctx context.Context, userID int64) map[string]bool {
	var raw string
	var ids []string
	if p.db.QueryRowContext(ctx, `SELECT ids FROM push_known WHERE user_id = ?`, userID).Scan(&raw) != nil || json.Unmarshal([]byte(raw), &ids) != nil {
		return nil
	}
	known := map[string]bool{}
	for _, id := range ids {
		known[id] = true
	}
	return known
}

func (p *Push) saveKnown(ctx context.Context, userID int64, known map[string]bool) {
	if known == nil || ctx.Err() != nil {
		return
	}
	ids := slices.Sorted(maps.Keys(known))
	if ids == nil {
		ids = []string{}
	}
	raw, _ := json.Marshal(ids)
	_, _ = p.db.ExecContext(context.WithoutCancel(ctx), `INSERT INTO push_known (user_id, ids) VALUES (?, ?) ON CONFLICT (user_id) DO UPDATE SET ids = excluded.ids`, userID, string(raw))
}

// unread lists the newest unread messages in the user's inboxes.
func (p *Push) unread(ctx context.Context, userID int64) map[string]bool {
	known, _ := p.unreadList(ctx, userID)
	return known
}

func (p *Push) unreadList(ctx context.Context, userID int64) (map[string]bool, []SummaryView) {
	res, err := p.mail.Query(ctx, userID, ListQuery{Account: "all", Mailbox: "inbox", Unread: true, Limit: 30})
	if err != nil {
		return nil, nil
	}
	known := map[string]bool{}
	for _, m := range res.Messages {
		known[m.ID] = true
	}
	return known, res.Messages
}

// maxSingle is how many new messages get a notification each; more at once
// get one that counts them.
const maxSingle = 3

// check notifies of unread inbox messages that weren't there before, and
// returns the new list. In focus time it says nothing, and returns the old
// list with when to look again.
func (p *Push) check(ctx context.Context, userID int64, known map[string]bool) (map[string]bool, time.Time) {
	now, list := p.unreadList(ctx, userID)
	if now == nil {
		return known, time.Time{} // the server failed: compare with the old list next time
	}
	var fresh []SummaryView
	muted := p.mail.mutedSet(ctx, userID)
	for _, m := range list {
		// Old mail moved back into the inbox isn't news, nor a muted
		// conversation's.
		if !known[m.ID] && time.Since(m.Date) < 24*time.Hour && !muted[m.ThreadID] {
			fresh = append(fresh, m)
		}
	}
	if known == nil {
		fresh = nil // no list to compare with yet: this one is the start
	}
	if len(fresh) > 0 {
		fresh = onlyVIPs(fresh, p.mail.Prefs(ctx, userID))
	}
	return p.tell(ctx, userID, known, now, fresh, p.focusing)
}

// VIP is a person whose mail stands out.
type VIP struct {
	Email string `json:"email"`
	Name  string `json:"name,omitempty"`
}

// onlyVIPs leaves the VIPs' messages when the user wants to hear of no
// others. Without any VIPs that would be silence, so all are told of.
func onlyVIPs(fresh []SummaryView, prefs string) []SummaryView {
	var want struct {
		VIPs []VIP `json:"vips"`
		Only bool  `json:"vipOnly"`
	}
	if json.Unmarshal([]byte(prefs), &want) != nil || !want.Only || len(want.VIPs) == 0 {
		return fresh
	}
	var out []SummaryView
	for _, m := range fresh {
		if len(m.From) > 0 && slices.ContainsFunc(want.VIPs, func(v VIP) bool { return strings.EqualFold(v.Email, m.From[0].Email) }) {
			out = append(out, m)
		}
	}
	return out
}

func (p *Push) tell(ctx context.Context, userID int64, known, now map[string]bool, fresh []SummaryView, focusing func(context.Context, int64) time.Time) (map[string]bool, time.Time) {
	if len(fresh) > 0 {
		if until := focusing(ctx, userID); !until.IsZero() {
			return known, until
		}
	}
	if !maps.Equal(known, now) {
		// Kept first: rather no notification than the same one twice.
		p.saveKnown(ctx, userID, now)
	}
	if len(fresh) > 0 {
		p.notify(ctx, userID, fresh)
	}
	return now, time.Time{}
}

// PushMessage is a notification's content, which the service worker shows.
type PushMessage struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
	Tag   string `json:"tag"`
}

var pushWords = map[string]map[string]string{
	"en": {"new": "New mail", "many": "%d new messages", "noSubject": "(no subject)", "followUp": "No reply yet", "followUpBody": "%s\nTo %s"},
	"de": {"new": "Neue E-Mail", "many": "%d neue E-Mails", "noSubject": "(kein Betreff)", "followUp": "Noch keine Antwort", "followUpBody": "%s\nAn %s"},
}

func pushMessages(fresh []SummaryView, lang string) []PushMessage {
	w := pushWords[lang]
	if w == nil {
		w = pushWords["en"]
	}
	if len(fresh) > maxSingle {
		var names []string
		seen := map[string]bool{}
		for _, m := range fresh {
			if n := pushSender(m); !seen[n] && len(names) < 4 {
				seen[n] = true
				names = append(names, n)
			}
		}
		return []PushMessage{{Title: fmt.Sprintf(w["many"], len(fresh)), Body: strings.Join(names, ", "), URL: "/mail", Tag: "petrel-new-mail"}}
	}
	out := make([]PushMessage, 0, len(fresh))
	for _, m := range fresh {
		subject := m.Subject
		if subject == "" {
			subject = w["noSubject"]
		}
		body := subject
		if pv := strings.TrimSpace(m.Preview); pv != "" {
			body += "\n" + pv
		}
		if len(body) > 180 {
			body = strings.ToValidUTF8(body[:180], "") + "…"
		}
		out = append(out, PushMessage{Title: pushSender(m), Body: body, URL: "/mail?open=" + url.QueryEscape(m.ID), Tag: "petrel-" + m.ID})
	}
	return out
}

func pushSender(m SummaryView) string {
	if len(m.From) == 0 {
		return "?"
	}
	if m.From[0].Name != "" {
		return m.From[0].Name
	}
	return m.From[0].Email
}

type pushTarget struct {
	id   int64
	sub  webpush.Subscription
	lang string
}

func (p *Push) notify(ctx context.Context, userID int64, fresh []SummaryView) {
	p.deliver(ctx, userID, func(lang string) []PushMessage { return pushMessages(fresh, lang) })
}

// FollowUpDue tells the user's devices that nobody answered a message
// they asked to be reminded about.
func (p *Push) FollowUpDue(ctx context.Context, userID int64, f FollowUp) {
	p.deliver(ctx, userID, func(lang string) []PushMessage {
		w := pushWords[lang]
		if w == nil {
			w = pushWords["en"]
		}
		subject := f.Subject
		if subject == "" {
			subject = w["noSubject"]
		}
		link := "/mail?followups=1"
		if f.SentID != "" {
			link = "/mail?folder=sent&account=" + strconv.FormatInt(f.AccountID, 10) + "&open=" + url.QueryEscape(f.SentID)
		}
		return []PushMessage{{Title: w["followUp"], Body: fmt.Sprintf(w["followUpBody"], subject, f.Recipients), URL: link, Tag: "petrel-followup-" + strconv.FormatInt(f.ID, 10)}}
	})
}

// deliver sends each subscription the messages made for its language.
func (p *Push) deliver(ctx context.Context, userID int64, messages func(lang string) []PushMessage) {
	rows, err := p.db.QueryContext(ctx, `SELECT id, endpoint, p256dh, auth, lang FROM push_subscriptions WHERE user_id = ?`, userID)
	if err != nil {
		return
	}
	var targets []pushTarget
	for rows.Next() {
		var t pushTarget
		if rows.Scan(&t.id, &t.sub.Endpoint, &t.sub.Keys.P256dh, &t.sub.Keys.Auth, &t.lang) == nil {
			targets = append(targets, t)
		}
	}
	rows.Close()
	for _, t := range targets {
		if !pushHostAllowed(t.sub.Endpoint) {
			continue
		}
		for _, msg := range messages(t.lang) {
			body, _ := json.Marshal(msg)
			if gone := p.send(ctx, t, body); gone {
				_, _ = p.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE id = ?`, t.id)
				p.stopIfNone(ctx, userID)
				break
			}
		}
	}
}

// send delivers one notification. It reports whether the subscription is
// gone, so it can be forgotten.
func (p *Push) send(ctx context.Context, t pushTarget, body []byte) bool {
	res, err := webpush.SendNotificationWithContext(ctx, body, &t.sub, &webpush.Options{
		HTTPClient:      p.client,
		Subscriber:      p.subscriber,
		VAPIDPublicKey:  p.Public,
		VAPIDPrivateKey: p.private,
		TTL:             6 * 3600,
		Urgency:         webpush.UrgencyHigh,
	})
	if err != nil {
		p.logger.Warn("push: sending failed", "subscription", t.id, "err", err)
		return false
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		return true
	case res.StatusCode >= 400:
		p.logger.Warn("push: the push service refused", "subscription", t.id, "status", res.StatusCode)
	}
	return false
}
