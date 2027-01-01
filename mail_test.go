package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Unfield/Tern/kit/kittest"
	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/emersion/go-smtp"

	"petrel/internal/app"
	"petrel/internal/cal/caltest"
	"petrel/internal/mail"
)

// mailServer runs IMAP and SMTP in memory for ada@example.test.
func mailServer(t *testing.T) (imapPort, smtpPort int, u *imapmemserver.User) {
	t.Helper()
	mem := imapmemserver.New()
	u = imapmemserver.NewUser("ada@example.test", "secret")
	for _, box := range []string{"INBOX", "Drafts", "Sent", "Archive", "Trash"} {
		if err := u.Create(box, nil); err != nil {
			t.Fatal(err)
		}
	}
	mem.AddUser(u)
	srv := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return mem.NewSession(), nil, nil
		},
		Caps:         imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapIMAP4rev2: {}},
		InsecureAuth: true,
	})
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	go srv.Serve(ln)
	sln, _ := net.Listen("tcp", "127.0.0.1:0")
	ss := smtp.NewServer(inbox{u})
	ss.Domain = "localhost"
	go ss.Serve(sln)
	t.Cleanup(func() { srv.Close(); ss.Close() })
	return ln.Addr().(*net.TCPAddr).Port, sln.Addr().(*net.TCPAddr).Port, u
}

type inbox struct{ u *imapmemserver.User }

func (i inbox) NewSession(*smtp.Conn) (smtp.Session, error) { return &delivery{u: i.u}, nil }

type delivery struct{ u *imapmemserver.User }

func (d *delivery) Mail(string, *smtp.MailOptions) error { return nil }
func (d *delivery) Rcpt(string, *smtp.RcptOptions) error { return nil }
func (d *delivery) Reset()                               {}
func (d *delivery) Logout() error                        { return nil }
func (d *delivery) Data(r io.Reader) error {
	b, _ := io.ReadAll(r)
	_, err := d.u.Append("INBOX", lit{bytes.NewReader(b), int64(len(b))}, &imap.AppendOptions{Time: time.Now()})
	return err
}

type lit struct {
	*bytes.Reader
	n int64
}

func (l lit) Size() int64 { return l.n }

func api(t *testing.T, c *kittest.Client, method, path string, body any, out any) int {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.URL(path), r)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	page := c.Do(req)
	if out != nil && page.Status < 300 {
		if err := json.Unmarshal([]byte(page.Body), out); err != nil {
			t.Fatalf("%s %s: %v: %s", method, path, err, page.Body)
		}
	}
	if page.Status >= 300 {
		t.Logf("%s %s: %d %s", method, path, page.Status, page.Body)
	}
	return page.Status
}

type list struct {
	Messages []struct {
		ID, Subject, MailboxRole string
		HasAttachment            bool
		Keywords                 []string
	}
	Total int
}

func TestMailEndToEnd(t *testing.T) {
	t.Setenv("PETREL_ALLOW_PRIVATE_HOSTS", "true")
	ip, sp, _ := mailServer(t)
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})

	page := c.PostForm("/settings/mailboxes?/connect", url.Values{
		"email": {"ada@example.test"}, "name": {"Ada"}, "password": {"secret"}, "protocol": {"imap"},
		"host": {"127.0.0.1"}, "port": {strconv.Itoa(ip)}, "security": {"plain"},
		"smtpHost": {"127.0.0.1"}, "smtpPort": {strconv.Itoa(sp)}, "smtpSecurity": {"plain"},
	})
	if page.Status != 200 || !strings.Contains(page.Body, "connected") {
		t.Fatalf("connect: %d %s", page.Status, page.Body)
	}
	if page := c.PostForm("/settings/mailboxes?/connect", url.Values{
		"email": {"wrong@example.test"}, "password": {"nope"}, "protocol": {"imap"},
		"host": {"127.0.0.1"}, "port": {strconv.Itoa(ip)}, "security": {"plain"},
		"smtpHost": {"127.0.0.1"}, "smtpPort": {strconv.Itoa(sp)}, "smtpSecurity": {"plain"},
	}); page.Status != 400 || !strings.Contains(page.Body, "refused") {
		t.Errorf("a wrong password: %d %s", page.Status, page.Body)
	}

	var accounts []app.AccountView
	api(t, c, "GET", "/api/mail/accounts", nil, &accounts)
	if len(accounts) != 1 || len(accounts[0].Mailboxes) != 5 {
		t.Fatalf("accounts: %+v", accounts)
	}
	acc := accounts[0].ID

	// Upload a file and send it to ourselves.
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "plan.txt")
	fw.Write([]byte("the plan"))
	mw.Close()
	req, _ := http.NewRequest("POST", c.URL("/api/mail/upload"), &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Accept", "application/json")
	up := c.Do(req)
	var upload app.Upload
	if err := json.Unmarshal([]byte(up.Body), &upload); err != nil || upload.ID == "" {
		t.Fatalf("upload: %d %s", up.Status, up.Body)
	}
	// Its writer can look at it, larger ones than Tern's 1 MB go up too, and
	// so do messages with pictures in the text.
	if r := c.Get("/api/mail/upload?id=" + upload.ID); r.Status != 200 || r.Body != "the plan" {
		t.Errorf("looking at the upload: %d %q", r.Status, r.Body)
	}
	if r := c.Get("/api/mail/upload?id=none"); r.Status != 404 {
		t.Errorf("an unknown upload: %d", r.Status)
	}
	for _, x := range []struct{ size, status int }{{5 << 20, 200}, {25 << 20, 200}, {25<<20 + 1, 413}, {40 << 20, 413}} {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		fw, _ := mw.CreateFormFile("file", "photo.jpg")
		fw.Write(make([]byte, x.size))
		mw.Close()
		req, _ := http.NewRequest("POST", c.URL("/api/mail/upload"), &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Accept", "application/json")
		if r := c.Do(req); r.Status != x.status {
			t.Errorf("a file of %d bytes: %d %s, want %d", x.size, r.Status, r.Body, x.status)
		}
	}
	picture := `<img src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(make([]byte, 3<<20)) + `">`
	var large struct{ ID string }
	if s := api(t, c, "POST", "/api/mail/draft", map[string]any{"accountId": acc, "subject": "Pictures", "html": picture}, &large); s != 200 || large.ID == "" {
		t.Errorf("a draft with 3 MB of pictures: %d", s)
	} else if s := api(t, c, "POST", "/api/mail/actions", map[string]any{"action": "delete", "ids": []string{large.ID}}, nil); s != 200 {
		t.Errorf("deleting it: %d", s)
	}
	draft := map[string]any{"accountId": acc, "to": "Ada <ada@example.test>", "subject": "With a file", "html": "<p>See <b>attached</b></p>",
		"attachments": []map[string]string{{"upload": upload.ID, "name": "../Offer\n 2027.txt "}}}
	var saved struct{ ID string }
	if api(t, c, "POST", "/api/mail/draft", draft, &saved); saved.ID == "" {
		t.Fatal("no draft ID")
	}
	draft["draftId"] = saved.ID
	if s := api(t, c, "POST", "/api/mail/send", draft, nil); s != 200 {
		t.Fatalf("send: %d", s)
	}
	var in list
	api(t, c, "GET", "/api/mail/messages?mailbox=inbox", nil, &in)
	if in.Total != 1 || in.Messages[0].Subject != "With a file" || !in.Messages[0].HasAttachment {
		t.Fatalf("inbox: %+v", in)
	}
	var drafts list
	api(t, c, "GET", "/api/mail/messages?mailbox=drafts", nil, &drafts)
	if drafts.Total != 0 {
		t.Errorf("the draft stayed after sending: %+v", drafts)
	}
	var sent list
	api(t, c, "GET", "/api/mail/messages?mailbox=sent", nil, &sent)
	if sent.Total != 1 {
		t.Errorf("sent: %+v", sent)
	}
	var msg app.MessageView
	api(t, c, "GET", "/api/mail/message?id="+url.QueryEscape(in.Messages[0].ID), nil, &msg)
	if len(msg.Attachments) != 1 || msg.Attachments[0].Name != "_Offer 2027.txt" {
		t.Fatalf("message: %+v", msg.Attachments)
	}
	if file := c.Get(msg.Attachments[0].URL); file.Body != "the plan" || !strings.Contains(file.Header.Get("Content-Disposition"), "Offer") {
		t.Errorf("download: %q %v", file.Body, file.Header)
	}

	// Forwarding attaches the original's file again.
	fwd := map[string]any{"accountId": acc, "to": "ada@example.test", "subject": "Fwd", "text": "fyi",
		"attachments": []map[string]string{{"message": msg.ID, "part": msg.Attachments[0].ID}}}
	if s := api(t, c, "POST", "/api/mail/send", fwd, nil); s != 200 {
		t.Fatalf("forward: %d", s)
	}

	// Contacts learned from sending and reading.
	type person struct {
		Email   string
		Learned bool
	}
	var people []person
	api(t, c, "GET", "/api/mail/contacts?q=ad", nil, &people)
	if len(people) == 0 || people[0].Email != "ada@example.test" || !people[0].Learned {
		t.Errorf("contacts: %+v", people)
	}
	// A learned address can be forgotten, one in the address book can't.
	forget := func(email string) []person {
		var left []person
		api(t, c, "POST", "/api/mail/contacts/forget", map[string]string{"email": email}, nil)
		api(t, c, "GET", "/api/mail/contacts?q="+email, nil, &left)
		return left
	}
	api(t, c, "POST", "/api/mail/contacts", map[string]string{"email": "kept@example.test"}, nil)
	if left := forget("kept@example.test"); len(left) != 1 || left[0].Learned {
		t.Errorf("a saved contact was forgotten: %+v", left)
	}
	if left := forget("Ada@example.test"); len(left) != 0 {
		t.Errorf("still suggested: %+v", left)
	}
	// Nor after a message from them, only after writing to them.
	ctx, user := context.Background(), int64(0)
	if err := app.Current.DB.QueryRow(`SELECT user_id FROM contacts WHERE email = 'ada@example.test'`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	for _, weight := range []int{0, 1} {
		app.Current.Mail.Remember(ctx, user, []mail.Address{{Email: "ada@example.test"}}, weight)
		if left, _ := app.Current.Mail.Suggest(ctx, user, "ada@example.test", 8); len(left) != 0 {
			t.Errorf("suggested after weight %d: %+v", weight, left)
		}
	}
	app.Current.Mail.Remember(ctx, user, []mail.Address{{Email: "ada@example.test"}}, 3)
	if left, _ := app.Current.Mail.Suggest(ctx, user, "ada@example.test", 8); len(left) != 1 {
		t.Errorf("not suggested after writing: %+v", left)
	}

	// Labels.
	id := in.Messages[0].ID
	api(t, c, "POST", "/api/mail/actions", map[string]any{"ids": []string{id}, "action": "label", "label": "Project X"}, nil)
	var labelled list
	api(t, c, "GET", "/api/mail/messages?mailbox=label:project-x", nil, &labelled)
	if labelled.Total != 1 || labelled.Messages[0].Keywords[0] != "project-x" {
		t.Errorf("label: %+v", labelled)
	}
	// Servers take only ASCII; the native app names it as the user wrote it.
	api(t, c, "POST", "/api/mail/actions", map[string]any{"ids": []string{id}, "action": "label", "label": "büro"}, nil)
	labelled = list{}
	api(t, c, "GET", "/api/mail/messages?mailbox="+url.QueryEscape("label:büro"), nil, &labelled)
	if labelled.Total != 1 || !slices.Contains(labelled.Messages[0].Keywords, "buero") {
		t.Errorf("label with an umlaut: %+v", labelled)
	}
	api(t, c, "POST", "/api/mail/actions", map[string]any{"ids": []string{id}, "action": "unlabel", "label": "büro"}, nil)

	// Back in the inbox a message is no longer marked as fraud.
	var userID, accountID int64
	if err := app.Current.DB.QueryRow(`SELECT user_id, id FROM mail_accounts LIMIT 1`).Scan(&userID, &accountID); err != nil {
		t.Fatal(err)
	}
	p, _, err := app.Current.Mail.Provider(t.Context(), userID, accountID)
	if err != nil {
		t.Fatal(err)
	}
	_, pid, _ := app.SplitID(id)
	if err := p.SetKeywords(t.Context(), []string{pid}, []string{mail.PhishingKeyword}, nil); err != nil {
		t.Fatal(err)
	}
	inbox, err := app.Current.Mail.RoleBox(t.Context(), userID, accountID, mail.RoleInbox)
	if err != nil {
		t.Fatal(err)
	}
	marked := func() int {
		page, err := p.Query(t.Context(), mail.Query{MailboxID: inbox, Keyword: mail.PhishingKeyword, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		return len(page.Messages)
	}
	if n := marked(); n != 1 {
		t.Fatalf("marked: %d", n)
	}
	api(t, c, "POST", "/api/mail/actions", map[string]any{"ids": []string{id}, "action": "inbox"}, nil)
	if n := marked(); n != 0 {
		t.Errorf("still marked as fraud in the inbox: %d", n)
	}

	// Snooze, then wake it as the scheduler would.
	var snoozed struct{ Moved map[string]string }
	api(t, c, "POST", "/api/mail/actions", map[string]any{"ids": []string{id}, "action": "snooze", "until": time.Now().Add(time.Hour).UnixMilli()}, &snoozed)
	var waiting list
	api(t, c, "GET", "/api/mail/messages?mailbox=snoozed", nil, &waiting)
	if waiting.Total != 1 || waiting.Messages[0].MailboxRole != "snoozed" {
		t.Fatalf("snoozed: %+v", waiting)
	}
	if _, err := app.Current.DB.Exec(`UPDATE snoozes SET until = 0`); err != nil {
		t.Fatal(err)
	}
	if err := app.Current.Mail.Wake(t.Context()); err != nil {
		t.Fatal(err)
	}
	var woke list
	api(t, c, "GET", "/api/mail/messages?mailbox=inbox&unread=true", nil, &woke)
	back := false
	for _, m := range woke.Messages {
		back = back || m.Subject == "With a file"
	}
	if !back {
		t.Errorf("not back in the inbox, unread, after waking: %+v", woke)
	}

	// Preferences follow the user.
	api(t, c, "POST", "/api/mail/prefs", map[string]any{"mode": "dark", "notify": true, "lastAccount": 7, "lastCalendar": "7:work", "primary": 7, "favorites": []map[string]any{{"f": "sent", "a": 7}, {"f": "inbox", "a": "all"}}, "labels": []map[string]string{{"name": "Project X", "color": "#ff0000"}}}, nil)
	page = c.Get("/mail")
	if !strings.Contains(page.Body, `data-mode="dark"`) {
		t.Error("the saved preferences don't apply")
	}
	// The page's data carries the rest: notifications, and the mailbox and
	// calendar new messages and events start in.
	// The page's data carries the rest: notifications, and the mailbox and
	// calendar new messages and events start in.
	if !strings.Contains(page.Body, `"notify":true,"lastAccount":7,"lastCalendar":"7:work"`) {
		t.Error("the page drops notifications or the last mailbox and calendar")
	}
	if !strings.Contains(page.Body, `"primary":7,"favorites":[{"f":"sent","a":7},{"f":"inbox","a":"all"}]`) {
		t.Error("the page drops the main mailbox or the favorites")
	}
	// A change leaves the rest alone, also what this version doesn't know.
	api(t, c, "PATCH", "/api/mail/prefs", map[string]any{"fromTomorrow": map[string]int{"a": 1}}, nil)
	api(t, c, "PATCH", "/api/mail/prefs", map[string]any{"mode": "light", "notify": nil}, nil)
	var prefs map[string]any
	api(t, c, "GET", "/api/mail/prefs", nil, &prefs)
	if _, on := prefs["notify"]; on || prefs["mode"] != "light" || prefs["primary"] != 7.0 || prefs["fromTomorrow"] == nil {
		t.Errorf("after changing two: %v", prefs)
	}
	api(t, c, "PATCH", "/api/mail/prefs", map[string]any{"clock": "24", "weekStart": 0, "keysOff": true, "keys": map[string]string{"archive": "y", "reply": "too long"}, "previewLines": 0, "copyMe": "bcc", "readSize": "huge", "holidays": "de-by", "senderTabs": map[string]string{"a@b.test": "primary"}}, nil)
	if page = c.Get("/mail"); !strings.Contains(page.Body, `"senderTabs":{"a@b.test":"primary"}`) || !strings.Contains(page.Body, `"previewLines":0,"copyMe":"bcc","holidays":"de-by","clock":"24","weekStart":0,"keysOff":true,"keys":{"archive":"y"}`) {
		t.Error("the page drops the clock, the week's first day or the keys")
	}
	if !strings.Contains(page.Body, `"readSize":"huge"`) {
		t.Error("the page drops the size of messages")
	}
	api(t, c, "PATCH", "/api/mail/prefs", map[string]any{"clock": "25", "weekStart": 3, "holidays": "de-xx", "readSize": "giant"}, nil)
	if page = c.Get("/mail"); strings.Contains(page.Body, `"readSize":`) || strings.Contains(page.Body, `"clock":`) || strings.Contains(page.Body, `"weekStart":`) || strings.Contains(page.Body, `"holidays":`) {
		t.Error("a clock or a week that isn't one")
	}
}

func TestDirectSignIn(t *testing.T) {
	ip, sp, _ := mailServer(t)
	t.Setenv("PETREL_ALLOW_PRIVATE_HOSTS", "true")
	t.Setenv("PETREL_AUTH_MODE", "direct")
	t.Setenv("PETREL_DIRECT_SERVERS", `[{"domain":"example.test","protocol":"imap",
		"incoming":{"host":"127.0.0.1","port":`+strconv.Itoa(ip)+`,"security":"plain"},
		"smtp":{"host":"127.0.0.1","port":`+strconv.Itoa(sp)+`,"security":"plain"}}]`)
	c := newClient(t)
	if page := c.Get("/signup"); page.Status/100 != 3 {
		t.Errorf("sign-up is open in direct mode: %d", page.Status)
	}
	if page := c.Get("/"); page.Status/100 != 3 || page.Location() != "/login" {
		t.Errorf("home in direct mode: %d %s", page.Status, page.Location())
	}
	if page := c.PostForm("/login?/mailbox", url.Values{"email": {"ada@example.test"}, "password": {"wrong"}}); page.Status != 400 {
		t.Errorf("a wrong password: %d", page.Status)
	}
	// In German, from the browser's language.
	req, _ := http.NewRequest("POST", c.URL("/login?/mailbox"), strings.NewReader(url.Values{"email": {"ada@example.test"}, "password": {"wrong"}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", c.URL(""))
	req.Header.Set("Accept-Language", "de-DE,de;q=0.9")
	if page := c.Do(req); page.Status != 400 || !strings.Contains(page.Body, "Passwort stimmen nicht") {
		t.Errorf("a wrong password in German: %d %s", page.Status, page.Body)
	}
	if page := c.Get("/login"); !strings.Contains(page.Body, "Sign in to your mail") {
		t.Errorf("the login page in English: %s", page.Body)
	}
	if page := c.PostForm("/login?/mailbox", url.Values{"email": {"bob@elsewhere.test"}, "password": {"x"}}); page.Status != 400 {
		t.Errorf("another domain: %d", page.Status)
	}
	if page := c.PostForm("/login?/mailbox", url.Values{"email": {"ada@example.test"}, "password": {"secret"}}); page.Status != 303 {
		t.Fatalf("sign-in: %d %s", page.Status, page.Body)
	}
	if page := c.Get("/"); page.Status/100 != 3 || page.Location() != "/mail" {
		t.Errorf("home when signed in: %d %s", page.Status, page.Location())
	}
	var accounts []app.AccountView
	api(t, c, "GET", "/api/mail/accounts", nil, &accounts)
	if len(accounts) != 1 || accounts[0].Email != "ada@example.test" || accounts[0].Error != "" {
		t.Fatalf("accounts: %+v", accounts)
	}
	// No team was made at sign-in; settings make one rather than asking.
	for range 2 {
		if page := c.Get("/settings"); page.Status != 200 {
			t.Fatalf("settings without a team: %d %s", page.Status, page.Location())
		}
	}
	for path, want := range map[string]string{"/settings": "Konto löschen", "/settings/security": "Angemeldete Geräte", "/settings/mailboxes": "Postfächer"} {
		req, _ := http.NewRequest("GET", c.URL(path), nil)
		req.Header.Set("Accept-Language", "de")
		if page := c.Do(req); page.Status != 200 || !strings.Contains(page.Body, want) {
			t.Errorf("%s in German: %d, no %q", path, page.Status, want)
		}
	}
	// Teams are off unless PETREL_TEAMS=true.
	if page := c.Get("/settings/team"); page.Status != 404 {
		t.Errorf("team page with teams off: %d", page.Status)
	}
	if page := c.Get("/settings/security"); !strings.Contains(page.Body, "mailbox’s password") || strings.Contains(page.Body, "Passkeys") {
		t.Errorf("security page in direct mode")
	}
	// Signed in on a second device (or the native app): signing out on one
	// keeps the mailbox for the other, and the last one forgets it.
	other := c.Browser()
	if page := other.PostForm("/login?/mailbox", url.Values{"email": {"ada@example.test"}, "password": {"secret"}}); page.Status != 303 {
		t.Fatalf("second sign-in: %d", page.Status)
	}
	c.PostForm("/logout", url.Values{})
	if n, _ := app.Current.Mail.List(t.Context(), 1); len(n) != 1 {
		t.Errorf("signing out on one device dropped the mailbox for the other: %+v", n)
	}
	other.PostForm("/logout", url.Values{})
	if n, _ := app.Current.Mail.List(t.Context(), 1); len(n) != 0 {
		t.Errorf("the mailbox password stayed after signing out: %+v", n)
	}
}

// TestSignInLimit: Petrel mustn't be a way to guess mailbox passwords.
func TestSignInLimit(t *testing.T) {
	ip, sp, _ := mailServer(t)
	t.Setenv("PETREL_ALLOW_PRIVATE_HOSTS", "true")
	t.Setenv("PETREL_AUTH_MODE", "direct")
	t.Setenv("PETREL_DIRECT_SERVERS", `[{"domain":"example.test","protocol":"imap",
		"incoming":{"host":"127.0.0.1","port":`+strconv.Itoa(ip)+`,"security":"plain"},
		"smtp":{"host":"127.0.0.1","port":`+strconv.Itoa(sp)+`,"security":"plain"}}]`)
	c := newClient(t)
	guess := url.Values{"email": {"limit@example.test"}, "password": {"guess"}}
	for i := range 5 {
		if page := c.PostForm("/login?/mailbox", guess); page.Status != 400 || !strings.Contains(page.Body, "isn’t right") {
			t.Fatalf("guess %d: %d %s", i, page.Status, page.Body)
		}
	}
	if page := c.PostForm("/login?/mailbox", guess); page.Status != 400 || !strings.Contains(page.Body, "Too many") || page.Header.Get("Retry-After") == "" {
		t.Errorf("the sixth guess: %d %v %s", page.Status, page.Header, page.Body)
	}
}

// TestDeleteAccount: deleting the account deletes its mailboxes and their
// passwords, which Tern doesn't know about.
func TestDeleteAccount(t *testing.T) {
	t.Setenv("PETREL_ALLOW_PRIVATE_HOSTS", "true")
	t.Setenv("PETREL_TEAMS", "true")
	ip, sp, _ := mailServer(t)
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	if page := c.Get("/settings/team"); page.Status != 200 || !strings.Contains(page.Body, "Ada’s team") {
		t.Errorf("team page with teams on: %d", page.Status)
	}
	if page := c.PostForm("/settings/mailboxes?/connect", url.Values{
		"email": {"ada@example.test"}, "password": {"secret"}, "protocol": {"imap"},
		"host": {"127.0.0.1"}, "port": {strconv.Itoa(ip)}, "security": {"plain"},
		"smtpHost": {"127.0.0.1"}, "smtpPort": {strconv.Itoa(sp)}, "smtpSecurity": {"plain"},
	}); page.Status != 200 {
		t.Fatalf("connect: %d %s", page.Status, page.Body)
	}
	var n int
	app.Current.DB.QueryRow(`SELECT COUNT(*) FROM mail_accounts`).Scan(&n)
	if n != 1 {
		t.Fatalf("mailboxes before: %d", n)
	}
	if page := c.PostForm("/settings?/delete", url.Values{"form": {"delete"}}); page.Status/100 != 3 {
		t.Fatalf("delete: %d %s", page.Status, page.Body)
	}
	app.Current.DB.QueryRow(`SELECT COUNT(*) FROM mail_accounts`).Scan(&n)
	if n != 0 {
		t.Errorf("the mailbox and its password stayed after deleting the account")
	}
}

// TestIdentities: sending as another address of the mailbox, with its own
// name, Reply-To and signature.
func TestIdentities(t *testing.T) {
	t.Setenv("PETREL_ALLOW_PRIVATE_HOSTS", "true")
	ip, sp, _ := mailServer(t)
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	c.PostForm("/settings/mailboxes?/connect", url.Values{
		"email": {"ada@example.test"}, "name": {"Ada Lovelace"}, "password": {"secret"}, "protocol": {"imap"},
		"host": {"127.0.0.1"}, "port": {strconv.Itoa(ip)}, "security": {"plain"},
		"smtpHost": {"127.0.0.1"}, "smtpPort": {strconv.Itoa(sp)}, "smtpSecurity": {"plain"},
	})
	// No Sieve here, even while devmail, which has it, runs on this machine.
	if _, err := app.Current.DB.Exec(`UPDATE mail_accounts SET settings = json_set(settings, '$.sieve', json('{"host":"127.0.0.1","port":1,"security":"plain"}'))`); err != nil {
		t.Fatal(err)
	}
	var accounts []app.AccountView
	api(t, c, "GET", "/api/mail/accounts", nil, &accounts)
	if len(accounts) != 1 || len(accounts[0].Identities) != 1 || !accounts[0].Identities[0].Default || accounts[0].Identities[0].Name != "Ada Lovelace" {
		t.Fatalf("default identity: %+v", accounts)
	}
	acc := accounts[0].ID
	page := fmt.Sprintf("/settings/mailboxes/%d", acc)
	if p := c.Get(page); p.Status != 200 || !strings.Contains(p.Body, "ada@example.test") {
		t.Fatalf("mailbox page: %d", p.Status)
	}
	// The default keeps the mailbox's address whatever is posted.
	c.PostForm(page+"?/identity", url.Values{"id": {strconv.FormatInt(accounts[0].Identities[0].ID, 10)}, "name": {"Ada L."}, "email": {"other@example.test"}})
	if p := c.PostForm(page+"?/identity", url.Values{"name": {"Ada at work"}, "email": {"Ada.Work@Example.test"},
		"replyTo": {"team@example.test"}, "signature": {`<p><b>Ada</b> – Analytical Engines</p><script>x()</script>`}}); p.Status != 200 {
		t.Fatalf("add identity: %d %s", p.Status, p.Body)
	}
	if p := c.PostForm(page+"?/identity", url.Values{"email": {"not an address"}}); p.Status != 400 {
		t.Errorf("a bad address: %d", p.Status)
	}
	api(t, c, "GET", "/api/mail/accounts", nil, &accounts)
	ids := accounts[0].Identities
	if len(ids) != 2 || ids[0].Email != "ada@example.test" || ids[0].Name != "Ada L." || ids[1].Email != "ada.work@example.test" {
		t.Fatalf("identities: %+v", ids)
	}
	if strings.Contains(ids[1].Signature, "script") || !strings.Contains(ids[1].Signature, "<b>Ada</b>") {
		t.Errorf("signature not cleaned: %q", ids[1].Signature)
	}
	// Replies have a signature of their own; a form that doesn't know of it
	// leaves it alone.
	work := url.Values{"id": {strconv.FormatInt(ids[1].ID, 10)}, "name": {"Ada at work"}, "email": {"ada.work@example.test"},
		"replyTo": {"team@example.test"}, "signature": {ids[1].Signature}}
	own := url.Values{"replyUse": {"own"}, "replySignature": {`<b>A.</b><script>x()</script>`}}
	for k, v := range work {
		own[k] = v
	}
	if ids[1].ReplyUse != "same" {
		t.Errorf("replies at first: %q", ids[1].ReplyUse)
	}
	for _, form := range []url.Values{own, work} {
		c.PostForm(page+"?/identity", form)
		api(t, c, "GET", "/api/mail/accounts", nil, &accounts)
		ids = accounts[0].Identities
		if ids[1].ReplyUse != "own" || ids[1].ReplySignature != "<b>A.</b>" {
			t.Errorf("reply signature: %q %q", ids[1].ReplyUse, ids[1].ReplySignature)
		}
	}
	bad := url.Values{"replyUse": {"some"}}
	for k, v := range work {
		bad[k] = v
	}
	if p := c.PostForm(page+"?/identity", bad); p.Status != 400 {
		t.Errorf("an unknown use: %d", p.Status)
	}

	send := map[string]any{"accountId": acc, "identityId": ids[1].ID, "to": "ada@example.test", "subject": "From work", "html": "<p>Hi</p>" + ids[1].Signature, "text": "Hi"}
	if s := api(t, c, "POST", "/api/mail/send", send, nil); s != 200 {
		t.Fatalf("send: %d", s)
	}
	var in list
	api(t, c, "GET", "/api/mail/messages?mailbox=inbox&q=From+work", nil, &in)
	if len(in.Messages) != 1 {
		t.Fatalf("inbox: %+v", in)
	}
	for q, want := range map[string]int{
		`subject:"From work"`:                          2,
		`-in:sent subject:"From work"`:                 1,
		`subject:"From work" (in:sent OR in:archive)`:  1,
		`(in:sent subject:"From work") OR subject:zzz`: 1,
		`in:nowhere subject:"From work"`:               0,
		`in:anywhere from:me subject:"From work"`:      2,
	} {
		var found list
		api(t, c, "GET", "/api/mail/messages?mailbox=all&q="+url.QueryEscape(q), nil, &found)
		if len(found.Messages) != want {
			t.Errorf("%s: %d messages, want %d", q, len(found.Messages), want)
		}
	}
	var msg app.MessageView
	api(t, c, "GET", "/api/mail/message?id="+url.QueryEscape(in.Messages[0].ID), nil, &msg)
	if msg.From[0].Email != "ada.work@example.test" || msg.From[0].Name != "Ada at work" || len(msg.ReplyTo) != 1 || msg.ReplyTo[0].Email != "team@example.test" {
		t.Errorf("headers: from %+v, reply-to %+v", msg.From, msg.ReplyTo)
	}
	// Removing: not the default, but an alias.
	if p := c.PostForm(page+"?/remove", url.Values{"id": {strconv.FormatInt(ids[0].ID, 10)}}); p.Status != 400 {
		t.Errorf("removed the default: %d", p.Status)
	}
	if p := c.PostForm(page+"?/remove", url.Values{"id": {strconv.FormatInt(ids[1].ID, 10)}}); p.Status != 200 {
		t.Errorf("remove: %d", p.Status)
	}
	// The test server has no Sieve: the page says so, and filters are refused.
	if p := c.Get(page); !strings.Contains(p.Body, "doesn’t run filters") {
		t.Error("filters offered without Sieve")
	}
	rules := `[{"name":"News","enabled":true,"if":[{"field":"list","op":"contains","value":"news"}],"then":[{"type":"read"}]}]`
	if p := c.PostForm(page+"?/filters", url.Values{"rules": {rules}}); p.Status != 400 || !strings.Contains(p.Body, "no Sieve") {
		t.Errorf("filters without Sieve: %d %s", p.Status, p.Body)
	}
	if p := c.PostForm(page+"?/filters", url.Values{"rules": {`[{"name":"Bad","enabled":true,"if":[],"then":[]}]`}}); p.Status != 400 || !strings.Contains(p.Body, "Bad") {
		t.Errorf("an empty rule: %d", p.Status)
	}
	// The reminder above the list knows who's away without the server.
	away := func() (out []app.Away) {
		if s := api(t, c, "GET", "/api/mail/away", nil, &out); s != 200 {
			t.Errorf("away: %d", s)
		}
		return
	}
	if a := away(); len(a) != 0 {
		t.Errorf("away before a reply is on: %+v", a)
	}
	for user, want := range map[int]int{1: 1, 999: 0} {
		if _, err := app.Current.DB.Exec(`INSERT OR REPLACE INTO mail_rules (account_id, user_id, vacation, updated_at) VALUES (?, ?, '{"enabled":true,"until":"2027-01-08","text":"Away"}', 0)`, acc, user); err != nil {
			t.Fatal(err)
		}
		if a := away(); len(a) != want || want == 1 && a[0].Until != "2027-01-08" {
			t.Errorf("away with user %d's reply on: %+v", user, a)
		}
	}
	if _, err := app.Current.DB.Exec(`DELETE FROM mail_rules`); err != nil {
		t.Fatal(err)
	}
	// The apps' Create Rule: the same answer from the API.
	var rs struct {
		Rules     []any `json:"rules"`
		Supported bool  `json:"supported"`
	}
	if s := api(t, c, "GET", fmt.Sprintf("/api/mail/rules?account=%d", acc), nil, &rs); s != 200 || rs.Supported || rs.Rules == nil {
		t.Errorf("rules: %d %+v", s, rs)
	}
	rule := map[string]any{"account": acc, "rule": map[string]any{"name": "Ada", "if": []any{map[string]any{"field": "from", "op": "contains", "value": "ada@example.test"}}, "then": []any{map[string]any{"type": "read"}}}}
	if s := api(t, c, "POST", "/api/mail/rules", rule, nil); s != 400 {
		t.Errorf("a rule without Sieve: %d", s)
	}
	if s := api(t, c, "GET", "/api/mail/rules?account=999999", nil, nil); s == 200 {
		t.Error("another user's mailbox answered")
	}
	// Filters with labels as they were once kept: one that is off is put
	// right in place, one that is on waits until its server takes it.
	kept := func(on bool) string {
		if _, err := app.Current.DB.Exec(`INSERT OR REPLACE INTO mail_rules (account_id, user_id, rules, vacation, updated_at) SELECT id, user_id, json_array(json_object('id', 'x', 'name', 'B', 'enabled', json(?), 'if', json('[{"field":"from","op":"contains","value":"a"}]'), 'then', json('[{"type":"label","value":"Büro"}]'))), '{}', 0 FROM mail_accounts WHERE id = ?`, fmt.Sprint(on), acc); err != nil {
			t.Fatal(err)
		}
		if err := app.Current.Mail.FixLabelRules(context.Background()); err != nil {
			t.Fatal(err)
		}
		var raw string
		_ = app.Current.DB.QueryRow(`SELECT rules FROM mail_rules WHERE account_id = ?`, acc).Scan(&raw)
		return raw
	}
	if raw := kept(false); !strings.Contains(raw, `"buero"`) {
		t.Errorf("label of a filter: %s", raw)
	}
	if raw := kept(true); !strings.Contains(raw, "Büro") {
		t.Errorf("a filter its server doesn't have yet: %s", raw)
	}
	_, _ = app.Current.DB.Exec(`DELETE FROM mail_rules`)

	// Run now: no Sieve needed. The mail from Ada at work gets read and starred.
	run := map[string]any{"account": acc, "applyOnly": true, "rule": map[string]any{"name": "Ada", "if": []any{map[string]any{"field": "from", "op": "contains", "value": "ADA.WORK@"}}, "then": []any{map[string]any{"type": "read"}, map[string]any{"type": "star"}, map[string]any{"type": "forward", "value": "x@example.test"}}}}
	var ran struct {
		Applied int `json:"applied"`
	}
	if s := api(t, c, "POST", "/api/mail/rules", run, &ran); s != 200 || ran.Applied != 1 {
		t.Errorf("run now: %d, %d matched", s, ran.Applied)
	}
	api(t, c, "GET", "/api/mail/message?id="+url.QueryEscape(in.Messages[0].ID), nil, &msg)
	if !msg.Seen || !msg.Flagged {
		t.Errorf("run now left the message: seen %v, flagged %v", msg.Seen, msg.Flagged)
	}
	run["rule"] = map[string]any{"name": "Body", "if": []any{map[string]any{"field": "body", "op": "contains", "value": "x"}}, "then": []any{map[string]any{"type": "read"}}}
	if s := api(t, c, "POST", "/api/mail/rules", run, nil); s != 400 {
		t.Errorf("run now on the body: %d", s)
	}
}

// TestFolderTools: folders, emptying the trash, marking all as read, the
// original message and the print page.
func TestFolderTools(t *testing.T) {
	t.Setenv("PETREL_ALLOW_PRIVATE_HOSTS", "true")
	ip, sp, _ := mailServer(t)
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	c.PostForm("/settings/mailboxes?/connect", url.Values{
		"email": {"ada@example.test"}, "password": {"secret"}, "protocol": {"imap"},
		"host": {"127.0.0.1"}, "port": {strconv.Itoa(ip)}, "security": {"plain"},
		"smtpHost": {"127.0.0.1"}, "smtpPort": {strconv.Itoa(sp)}, "smtpSecurity": {"plain"},
	})
	var accounts []app.AccountView
	api(t, c, "GET", "/api/mail/accounts", nil, &accounts)
	acc := accounts[0].ID
	box := func(role string) string {
		api(t, c, "GET", "/api/mail/accounts", nil, &accounts)
		for _, b := range accounts[0].Mailboxes {
			if b.Role == role {
				return b.ID
			}
		}
		return ""
	}
	for i := range 3 {
		api(t, c, "POST", "/api/mail/send", map[string]any{"accountId": acc, "to": "ada@example.test", "subject": fmt.Sprintf("Tool %d", i), "html": "<p>x</p>", "text": "x"}, nil)
	}

	// Folders: make one, rename it, refuse the standard ones, delete it.
	var out struct {
		Folder  string
		Changed int
	}
	if s := api(t, c, "POST", "/api/mail/folders", map[string]any{"op": "create", "account": acc, "name": "Projects"}, &out); s != 200 || out.Folder == "" {
		t.Fatalf("create: %d %+v", s, out)
	}
	if s := api(t, c, "POST", "/api/mail/folders", map[string]any{"op": "create", "account": acc, "name": "Projects"}, nil); s != 400 {
		t.Errorf("a second Projects: %d", s)
	}
	if s := api(t, c, "POST", "/api/mail/folders", map[string]any{"op": "rename", "folder": out.Folder, "name": "Clients"}, &out); s != 200 {
		t.Fatalf("rename: %d", s)
	}
	names := func() string {
		api(t, c, "GET", "/api/mail/accounts", nil, &accounts)
		var n []string
		for _, b := range accounts[0].Mailboxes {
			n = append(n, b.Name)
		}
		return strings.Join(n, ",")
	}
	if n := names(); !strings.Contains(n, "Clients") || strings.Contains(n, "Projects") {
		t.Errorf("after renaming: %s", n)
	}
	if s := api(t, c, "POST", "/api/mail/folders", map[string]any{"op": "delete", "folder": box("inbox")}, nil); s != 400 {
		t.Errorf("deleted the inbox: %d", s)
	}
	if s := api(t, c, "POST", "/api/mail/folders", map[string]any{"op": "delete", "folder": out.Folder}, nil); s != 200 || strings.Contains(names(), "Clients") {
		t.Errorf("delete: %d %s", s, names())
	}

	// Folders in folders: the same name in another place, moved with what's
	// inside, not into themselves, and deleted as a whole.
	op := func(want int, args map[string]any) string {
		t.Helper()
		var out struct{ Folder string }
		if s := api(t, c, "POST", "/api/mail/folders", args, &out); s != want {
			t.Fatalf("%v: %d, want %d", args, s, want)
		}
		return out.Folder
	}
	tree := func() string {
		t.Helper()
		accounts = nil
		api(t, c, "GET", "/api/mail/accounts", nil, &accounts)
		name := map[string]string{"": ""}
		for _, b := range accounts[0].Mailboxes {
			name[b.ID] = b.Name
		}
		var n []string
		for _, b := range accounts[0].Mailboxes {
			if b.Role == "" {
				n = append(n, name[b.Parent]+">"+b.Name)
			}
		}
		slices.Sort(n)
		return strings.Join(n, " ")
	}
	work := op(200, map[string]any{"op": "create", "account": acc, "name": "Work"})
	year := op(200, map[string]any{"op": "create", "account": acc, "name": "2026", "parent": work})
	op(200, map[string]any{"op": "create", "account": acc, "name": "May", "parent": year})
	op(400, map[string]any{"op": "create", "account": acc, "name": "2026", "parent": work})
	op(200, map[string]any{"op": "create", "account": acc, "name": "2026"})
	home := op(200, map[string]any{"op": "create", "account": acc, "name": "Home"})
	if got := tree(); got != "2026>May >2026 >Home >Work Work>2026" {
		t.Fatalf("made: %s", got)
	}
	op(400, map[string]any{"op": "move", "folder": year, "parent": ""}) // there is one
	op(400, map[string]any{"op": "move", "folder": work, "parent": year})
	op(400, map[string]any{"op": "move", "folder": work, "parent": work})
	op(400, map[string]any{"op": "move", "folder": box("inbox"), "parent": work})
	// Filters go along, also those that use a folder inside it, and are
	// turned off when it is deleted. The other account's stay.
	var owner int64
	if err := app.Current.DB.QueryRow(`SELECT user_id FROM mail_accounts WHERE id = ?`, acc).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Current.DB.Exec(`INSERT OR REPLACE INTO mail_rules (account_id, user_id, rules, vacation, updated_at) VALUES (?, ?, ?, '{}', 0)`, acc, owner,
		`[{"id":"a","name":"A","if":[],"then":[{"type":"read"},{"type":"move","value":"Work/2026/May"}]},{"id":"b","name":"B","if":[],"then":[{"type":"label","value":"Work/2026"},{"type":"copy","value":"2026"}]}]`); err != nil {
		t.Fatal(err)
	}
	filters := func(want string) {
		t.Helper()
		var got string
		_ = app.Current.DB.QueryRow(`SELECT rules FROM mail_rules WHERE account_id = ?`, acc).Scan(&got)
		if !strings.Contains(got, want) || !strings.Contains(got, `{"type":"label","value":"Work/2026"},{"type":"copy","value":"2026"}`) {
			t.Fatalf("filters: %s, want %s", got, want)
		}
	}
	year = op(200, map[string]any{"op": "move", "folder": year, "parent": home})
	filters(`"value":"Home/2026/May"`)
	if got := tree(); got != "2026>May >2026 >Home >Work Home>2026" {
		t.Fatalf("moved: %s", got)
	}
	year = op(200, map[string]any{"op": "rename", "folder": year, "name": "2027"})
	filters(`"value":"Home/2027/May"`)
	year = op(200, map[string]any{"op": "move", "folder": year, "parent": ""})
	if got := tree(); got != "2027>May >2026 >2027 >Home >Work" {
		t.Fatalf("at the top: %s", got)
	}
	op(200, map[string]any{"op": "delete", "folder": year})
	if got := tree(); got != ">2026 >Home >Work" {
		t.Fatalf("deleted: %s", got)
	}

	// Mark all as read.
	if s := api(t, c, "POST", "/api/mail/folders", map[string]any{"op": "readAll", "folder": box("inbox")}, &out); s != 200 || out.Changed < 3 {
		t.Errorf("read all: %d %+v", s, out)
	}
	var unread list
	api(t, c, "GET", "/api/mail/messages?mailbox=inbox&unread=true", nil, &unread)
	if unread.Total != 0 {
		t.Errorf("unread after reading all: %d", unread.Total)
	}

	// The original, and the print page.
	var in list
	api(t, c, "GET", "/api/mail/messages?mailbox=inbox", nil, &in)
	id := in.Messages[0].ID
	if p := c.Get("/api/mail/raw?id=" + url.QueryEscape(id)); p.Status != 200 || !strings.Contains(p.Body, "Subject: Tool") || !strings.HasPrefix(p.Header.Get("Content-Type"), "text/plain") {
		t.Errorf("raw: %d %s", p.Status, p.Header.Get("Content-Type"))
	}
	if p := c.Get("/api/mail/raw?download=1&id=" + url.QueryEscape(id)); !strings.Contains(p.Header.Get("Content-Disposition"), "message.eml") {
		t.Errorf("download: %v", p.Header)
	}
	if p := c.Get("/mail/print?id=" + url.QueryEscape(id)); p.Status != 200 || !strings.Contains(p.Body, "Tool") {
		t.Errorf("print: %d", p.Status)
	}

	// Empty the trash, and only the trash.
	ids := []string{}
	for _, m := range in.Messages {
		ids = append(ids, m.ID)
	}
	api(t, c, "POST", "/api/mail/actions", map[string]any{"ids": ids, "action": "trash"}, nil)
	if s := api(t, c, "POST", "/api/mail/folders", map[string]any{"op": "empty", "folder": box("inbox")}, nil); s != 400 {
		t.Errorf("emptied the inbox: %d", s)
	}
	if s := api(t, c, "POST", "/api/mail/folders", map[string]any{"op": "empty", "folder": box("trash")}, &out); s != 200 || out.Changed != len(ids) {
		t.Errorf("empty: %d %+v", s, out)
	}
	var trash list
	api(t, c, "GET", "/api/mail/messages?mailbox=trash", nil, &trash)
	if trash.Total != 0 {
		t.Errorf("trash after emptying: %d", trash.Total)
	}
}

func saveContact(t *testing.T, c *kittest.Client, contact map[string]any) {
	t.Helper()
	api(t, c, "POST", "/api/contacts/list", contact, nil)
}

func importContacts(t *testing.T, c *kittest.Client, file string, want int) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "people")
	io.WriteString(fw, file)
	mw.Close()
	req, _ := http.NewRequest("POST", c.URL("/api/contacts/import"), &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Origin", c.URL(""))
	if p := c.Do(req); p.Status != want {
		t.Fatalf("import: %d %s", p.Status, p.Body)
	}
}

// TestSavedAtOnce: what is saved in the same moment waits its turn; none
// of it fails or gets lost.
func TestSavedAtOnce(t *testing.T) {
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	var wg sync.WaitGroup
	var failed atomic.Int32
	for g := range 8 {
		wg.Go(func() {
			for i := range 20 {
				if api(t, c, "POST", "/api/contacts/list", map[string]any{"name": "Someone", "email": fmt.Sprintf("p%d-%d@science.example", g, i)}, nil) >= 300 {
					failed.Add(1)
				}
			}
		})
	}
	wg.Wait()
	if n := failed.Load(); n > 0 {
		t.Errorf("%d of 160 were not saved", n)
	}
}

// TestContacts: the address book, with vCards in and out.
func TestContacts(t *testing.T) {
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	saveContact(t, c, map[string]any{"name": "Charles Babbage", "email": "Charles@Engine.example", "company": "Difference, Inc."})
	// Changing the address replaces the contact.
	saveContact(t, c, map[string]any{"was": "charles@engine.example", "name": "Charles Babbage", "email": "cb@engine.example", "phone": "+44 20 1234"})
	importContacts(t, c, "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Mary Somerville\r\nitem1.EMAIL;TYPE=INTERNET:mary@science.example\r\nNOTE:Line one\\nline two\r\nEND:VCARD\r\nBEGIN:VCARD\r\nVERSION:3.0\r\nFN:No Address\r\nEND:VCARD\r\n", 200)
	page := c.Get("/api/contacts/list")
	for _, want := range []string{"Charles Babbage", "cb@engine.example", "Mary Somerville"} {
		if !strings.Contains(page.Body, want) {
			t.Errorf("contacts page lacks %q", want)
		}
	}
	if strings.Contains(page.Body, "charles@engine.example") {
		t.Error("the old address stayed")
	}
	vcf := c.Get("/api/contacts/export")
	if !strings.Contains(vcf.Body, "FN:Mary Somerville") || !strings.Contains(vcf.Body, `NOTE:Line one\nline two`) || !strings.Contains(vcf.Body, "TEL:+44 20 1234") {
		t.Errorf("export: %s", vcf.Body)
	}
	api(t, c, "POST", "/api/contacts/change", map[string]any{"emails": []string{"mary@science.example"}, "remove": true}, nil)
	if strings.Contains(c.Get("/api/contacts/list").Body, "Mary Somerville") {
		t.Error("removed contact still there")
	}
	var people []map[string]string
	api(t, c, "GET", "/api/mail/contacts?q=babb", nil, &people)
	if len(people) != 1 || people[0]["email"] != "cb@engine.example" {
		t.Errorf("suggestions: %+v", people)
	}
}

// TestContactBirthdays: birthdays come in and out with files, and an app
// that doesn't know them doesn't lose them.
func TestContactBirthdays(t *testing.T) {
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	importContacts(t, c, "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Mary\r\nEMAIL:mary@science.example\r\nBDAY;X-APPLE-OMIT-YEAR=1604:1604-02-29\r\nEND:VCARD\r\n", 200)
	importContacts(t, c, "Name,Birthday,E-mail 1 - Value\nCharles,1791-12-26,cb@engine.example\n", 200)
	born := func() map[string]string {
		var out struct {
			Saved []struct{ Email, Birthday string }
		}
		api(t, c, "GET", "/api/contacts/list", nil, &out)
		m := map[string]string{}
		for _, x := range out.Saved {
			m[x.Email] = x.Birthday
		}
		return m
	}
	if b := born(); b["mary@science.example"] != "--02-29" || b["cb@engine.example"] != "1791-12-26" {
		t.Fatalf("imported: %v", b)
	}
	saveContact(t, c, map[string]any{"was": "cb@engine.example", "email": "charles@engine.example", "name": "Charles"})
	if b := born(); b["charles@engine.example"] != "1791-12-26" {
		t.Errorf("lost by an app that doesn't know it: %v", b)
	}
	vcf := c.Get("/api/contacts/export").Body
	if !strings.Contains(vcf, "BDAY:1791-12-26\r\n") || !strings.Contains(vcf, "BDAY;X-APPLE-OMIT-YEAR=1604:1604-02-29\r\n") {
		t.Errorf("export: %s", vcf)
	}
	saveContact(t, c, map[string]any{"email": "charles@engine.example", "name": "Charles", "birthday": ""})
	if b := born(); b["charles@engine.example"] != "" {
		t.Errorf("not cleared: %v", b)
	}
}

// TestContactAddresses: one person with several addresses, merged from two
// contacts and taken apart again.
func TestContactAddresses(t *testing.T) {
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	type person struct {
		Email, Name, Phone, Notes, Birthday string
		Groups, Others                      []string
		More                                app.Details
	}
	saved := func(q string) map[string]person {
		var out struct{ Saved []person }
		api(t, c, "GET", "/api/contacts/list?q="+q, nil, &out)
		m := map[string]person{}
		for _, p := range out.Saved {
			m[p.Email] = p
		}
		return m
	}
	saveContact(t, c, map[string]any{"name": "Grace Hopper", "email": "grace@navy.example", "phone": "1", "groups": []string{"Navy"}, "others": []string{"Grace@Home.example", "grace@navy.example"}})
	if p := saved(""); len(p) != 1 || strings.Join(p["grace@navy.example"].Others, " ") != "grace@home.example" {
		t.Fatalf("saved: %+v", p)
	}
	if p := saved("home"); len(p) != 1 {
		t.Errorf("not found by the other address: %+v", p)
	}
	var sugg []struct{ Name, Email string }
	api(t, c, "GET", "/api/mail/contacts?q=grace", nil, &sugg)
	if len(sugg) != 2 || sugg[0].Name != "Grace Hopper" || sugg[1].Name != "Grace Hopper" {
		t.Errorf("suggested: %+v", sugg)
	}
	// An app that doesn't know of them leaves them, also when the address changes.
	saveContact(t, c, map[string]any{"was": "grace@navy.example", "name": "Grace", "email": "g@navy.example", "phone": "1", "groups": []string{"Navy"}})
	if p := saved(""); len(p) != 1 || strings.Join(p["g@navy.example"].Others, " ") != "grace@home.example" {
		t.Errorf("after an older app: %+v", p)
	}
	// A file with one of them brings the person, not a second one.
	importContacts(t, c, "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Grace Hopper\r\nEMAIL:grace@home.example\r\nEMAIL:grace@yale.example\r\nEND:VCARD\r\n", 200)
	if p := saved(""); len(p) != 1 || strings.Join(p["g@navy.example"].Others, " ") != "grace@home.example grace@yale.example" || p["g@navy.example"].Phone != "1" {
		t.Errorf("after the import: %+v", p)
	}
	if vcf := c.Get("/api/contacts/export").Body; strings.Count(vcf, "EMAIL") != 3 || strings.Count(vcf, "BEGIN:VCARD") != 1 {
		t.Errorf("export: %s", vcf)
	}

	saveContact(t, c, map[string]any{"name": "Grace Murray", "email": "murray@vassar.example", "phone": "2", "birthday": "1906-12-09", "notes": "Maths", "groups": []string{"Teachers"}})
	taken := map[string]any{"name": "Grace", "email": "g@navy.example", "others": []string{"murray@vassar.example"}}
	if r := api(t, c, "POST", "/api/contacts/list", taken, nil); r != 400 {
		t.Errorf("someone else's address was taken: %d", r)
	}
	if r := api(t, c, "POST", "/api/contacts/list", map[string]any{"name": "Thief", "email": "grace@home.example"}, nil); r != 400 {
		t.Errorf("a further address became a contact of its own: %d", r)
	}
	// Someone new doesn't write over who has the address.
	if r := api(t, c, "POST", "/api/contacts/list", map[string]any{"name": "Thief", "email": "Murray@vassar.example", "isNew": true}, nil); r != 400 {
		t.Errorf("a new contact took the place of another: %d", r)
	}
	if p := saved("")["murray@vassar.example"]; p.Name != "Grace Murray" || p.Notes != "Maths" {
		t.Errorf("written over: %+v", p)
	}
	api(t, c, "POST", "/api/contacts/merge", map[string]any{"emails": []string{"g@navy.example", "murray@vassar.example"}}, nil)
	p := saved("")["g@navy.example"]
	if len(saved("")) != 1 || p.Name != "Grace Hopper" || p.Phone != "1" || p.Birthday != "1906-12-09" || strings.Join(p.Groups, " ") != "Navy Teachers" || len(p.Others) != 3 || p.Notes != "Grace Murray\nMaths" || strings.Join(p.More.Phones, " ") != "2" {
		t.Errorf("merged: %+v", p)
	}
	if r := api(t, c, "POST", "/api/contacts/merge", map[string]any{"emails": []string{"g@navy.example", "murray@vassar.example"}}, nil); r != 409 {
		t.Errorf("merged twice: %d", r)
	}
	saveContact(t, c, map[string]any{"name": "Grace", "email": "g@navy.example", "others": []string{}})
	if p := saved(""); len(p) != 1 || len(p["g@navy.example"].Others) != 0 {
		t.Errorf("taken apart: %+v", p)
	}
	saveContact(t, c, map[string]any{"name": "Grace Murray", "email": "murray@vassar.example"})
	saveContact(t, c, map[string]any{"name": "Grace", "email": "g@navy.example", "others": []string{"x@navy.example"}})
	api(t, c, "POST", "/api/contacts/change", map[string]any{"emails": []string{"g@navy.example"}, "remove": true}, nil)
	sugg = nil
	api(t, c, "GET", "/api/mail/contacts?q=navy", nil, &sugg)
	if p := saved(""); len(p) != 1 || len(sugg) != 0 {
		t.Errorf("removed with all addresses: %+v %+v", p, sugg)
	}
}

// TestContactDetails: further numbers, what they do, where and on the web,
// from files and back, and kept by apps that don't know of them.
func TestContactDetails(t *testing.T) {
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	saved := func(q string) map[string]app.Contact {
		var out struct{ Saved []app.Contact }
		api(t, c, "GET", "/api/contacts/list?q="+url.QueryEscape(q), nil, &out)
		m := map[string]app.Contact{}
		for _, p := range out.Saved {
			if p.More == nil {
				p.More = &app.Details{}
			}
			m[p.Email] = p
		}
		return m
	}
	importContacts(t, c, "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Grace\r\nEMAIL:grace@navy.example\r\nTEL;TYPE=CELL:+1 555 1\r\nTEL;TYPE=WORK:+1 555 2\r\nTEL:+1-555-1\r\nTITLE:Rear Admiral\r\nitem1.ADR;TYPE=WORK:;Room 5;1 Navy Way\\, North;Arlington;VA;22201;USA\r\nitem2.URL;type=pref:https\\://navy.example/grace\r\nEND:VCARD\r\n", 200)
	importContacts(t, c, "Name,E-mail 1 - Value,Phone 1 - Value,Phone 2 - Value,Organization Title,Address 1 - Formatted,Website 1 - Value\nMary,mary@science.example,+44 1 ::: +44 2,+44 3,Writer,\"1 High St\nLondon\",mary.example\n", 200)
	importContacts(t, c, "Vorname;Nachname;E-Mail-Adresse;Telefon geschäftlich;Mobiltelefon;Position;Straße geschäftlich;Ort geschäftlich;Postleitzahl geschäftlich;Land/Region geschäftlich;Webseite\nEmmy;Noether;emmy@math.example;0551 1;0171 2;Professorin;Weg 1;Göttingen;37073;Deutschland;\n", 200)
	want := map[string]app.Contact{
		"grace@navy.example":   {Phone: "+1 555 1", More: &app.Details{Phones: []string{"+1 555 2"}, Title: "Rear Admiral", Address: "1 Navy Way, North\nRoom 5\nArlington, VA 22201\nUSA", Website: "https://navy.example/grace"}},
		"mary@science.example": {Phone: "+44 1", More: &app.Details{Phones: []string{"+44 2", "+44 3"}, Title: "Writer", Address: "1 High St\nLondon", Website: "mary.example"}},
		"emmy@math.example":    {Phone: "0171 2", More: &app.Details{Phones: []string{"0551 1"}, Title: "Professorin", Address: "Weg 1\n37073 Göttingen\nDeutschland"}},
	}
	check := func(when string) {
		t.Helper()
		got := saved("")
		for e, w := range want {
			if g := got[e]; g.Phone != w.Phone || g.More == nil || strings.Join(g.More.Phones, "|") != strings.Join(w.More.Phones, "|") || g.More.Title != w.More.Title || g.More.Address != w.More.Address || g.More.Website != w.More.Website {
				t.Errorf("%s: %s: %+v %+v", when, e, g, g.More)
			}
		}
	}
	check("imported")
	for q, e := range map[string]string{"admiral": "grace@navy.example", "göttingen": "emmy@math.example", "+44 3": "mary@science.example"} {
		if p := saved(q); len(p) != 1 || p[e].Email != e {
			t.Errorf("search %q: %+v", q, p)
		}
	}
	// Out and in again, it is the same.
	vcf := c.Get("/api/contacts/export").Body
	api(t, c, "POST", "/api/contacts/change", map[string]any{"emails": []string{"grace@navy.example", "mary@science.example", "emmy@math.example"}, "remove": true}, nil)
	importContacts(t, c, vcf, 200)
	check("exported and back")
	// Whoever an address belongs to is found by each of theirs.
	saveContact(t, c, map[string]any{"email": "grace@navy.example", "name": "Grace", "phone": "+1 555 1", "others": []string{"g_h@home.example"}})
	ctx, user := context.Background(), int64(1)
	for _, a := range []string{"Grace@Navy.example", "g_h@home.example"} {
		if p, err := app.Current.Mail.SavedContact(ctx, user, a); err != nil || p == nil || p.Email != "grace@navy.example" || p.More == nil || p.More.Title != "Rear Admiral" {
			t.Errorf("by %s: %+v %v", a, p, err)
		}
	}
	for _, a := range []string{"", "gxh@home.example"} {
		if p, err := app.Current.Mail.SavedContact(ctx, user, a); err != nil || p != nil {
			t.Errorf("by %q: %+v %v", a, p, err)
		}
	}
	// An app that doesn't know of them, also when the address changes.
	saveContact(t, c, map[string]any{"was": "emmy@math.example", "email": "en@math.example", "name": "Emmy", "phone": "0551 1"})
	if p := saved("")["en@math.example"]; p.Phone != "0551 1" || p.More.Title != "Professorin" || len(p.More.Phones) != 0 {
		t.Errorf("after an older app: %+v %+v", p, p.More)
	}
	// A file with another number adds it.
	importContacts(t, c, "Name,E-mail 1 - Value,Phone 1 - Value\nMary,mary@science.example,+44 9\n", 200)
	if p := saved("")["mary@science.example"]; p.Phone != "+44 9" || strings.Join(p.More.Phones, "|") != "+44 2|+44 3|+44 1" || p.More.Title != "Writer" {
		t.Errorf("another number: %+v %+v", p, p.More)
	}
	saveContact(t, c, map[string]any{"email": "mary@science.example", "name": "Mary", "phone": "", "more": map[string]any{"phones": []string{" ", "+44 5"}}})
	if p := saved("")["mary@science.example"]; p.Phone != "+44 5" || len(p.More.Phones) != 0 || p.More.Title != "" || p.More.Address != "" {
		t.Errorf("cleared: %+v %+v", p, p.More)
	}
}

// TestContactGroups: groups on contacts, in suggestions, and as vCard CATEGORIES.
func TestContactGroups(t *testing.T) {
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	saveContact(t, c, map[string]any{"name": "Charles Babbage", "email": "cb@engine.example", "groups": []string{" Engine Team ", " family", "Engine team"}})
	importContacts(t, c, "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Mary Somerville\r\nEMAIL:mary@science.example\r\nCATEGORIES:engine team,R\\, D\r\nEND:VCARD\r\n", 200)
	// Letters outside ASCII, also where a long name is cut.
	if got := app.CleanGroups([]string{strings.Repeat("ü", 70)}); got[0] != strings.Repeat("ü", 60) {
		t.Errorf("long group: %q", got)
	}
	importContacts(t, c, "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Emmy Noether\r\nEMAIL:emmy@math.example\r\nCATEGORIES:Müller & Söhne,数学\r\nEND:VCARD\r\n", 200)
	if out := c.Get("/api/contacts/export"); !strings.Contains(out.Body, "CATEGORIES:Müller & Söhne,数学\r\n") {
		t.Errorf("groups with umlauts: %s", out.Body)
	}

	type sugg struct {
		Name    string
		Email   string
		Members []struct{ Name, Email string }
	}
	var out []sugg
	api(t, c, "GET", "/api/mail/contacts?q=engine", nil, &out)
	// The group first, both members in it, then the people whose address matches.
	if len(out) < 1 || out[0].Email != "" || len(out[0].Members) != 2 || out[0].Name != "Engine Team" {
		t.Fatalf("suggestions: %+v", out)
	}
	out = nil
	api(t, c, "GET", "/api/mail/contacts?q=r%20d", nil, &out)
	if len(out) != 1 || out[0].Name != "R D" || len(out[0].Members) != 1 || out[0].Members[0].Email != "mary@science.example" {
		t.Errorf("an imported group with a comma: %+v", out)
	}
	vcf := c.Get("/api/contacts/export")
	if !strings.Contains(vcf.Body, "CATEGORIES:Engine Team,family\r\n") {
		t.Errorf("export: %s", vcf.Body)
	}
	// Searching the address book finds people by group.
	if page := c.Get("/api/contacts/list?q=family"); !strings.Contains(page.Body, "Charles Babbage") || strings.Contains(page.Body, "mary@science.example\",\"name") {
		t.Errorf("search by group failed")
	}
	// Clearing the groups takes the contact out of them.
	saveContact(t, c, map[string]any{"was": "cb@engine.example", "name": "Charles Babbage", "email": "cb@engine.example", "groups": []string{}})
	out = nil
	api(t, c, "GET", "/api/mail/contacts?q=engine", nil, &out)
	if len(out) < 1 || len(out[0].Members) != 1 {
		t.Errorf("after clearing: %+v", out)
	}
}

// TestContactsCSV: the address books Gmail and Outlook export, added to what
// is known already.
func TestContactsCSV(t *testing.T) {
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	saveContact(t, c, map[string]any{"name": "Mary", "email": "mary@science.example", "notes": "Met in Rome", "groups": []string{"Friends"}})
	importContacts(t, c, "First Name,Middle Name,Last Name,Organization Name,Notes,Labels,E-mail 1 - Label,E-mail 1 - Value,Phone 1 - Value\r\nMary,,Somerville,Royal Society,,Science ::: * myContacts,Work,Mary@science.example,+44 1 ::: +44 2\r\nNo,,Address,,,,,,\r\n", 200)
	// Outlook in German, as Windows writes it.
	importContacts(t, c, "Vorname;Nachname;Firma;E-Mail-Adresse;Mobiltelefon;Kategorien\nJ\xf6rg;M\xfcller;\"Bau; Co\";joerg@bau.example;0171 1;Bau;Kunden\n", 200)
	importContacts(t, c, "just some text\nwithout people\n", 400)
	var book struct{ Saved []app.Contact }
	api(t, c, "GET", "/api/contacts/list", nil, &book)
	if len(book.Saved) != 2 {
		t.Fatalf("saved: %+v", book.Saved)
	}
	j, m := book.Saved[0], book.Saved[1]
	if m.Name != "Mary Somerville" || m.Company != "Royal Society" || m.Phone != "+44 1" || m.Notes != "Met in Rome" || strings.Join(m.Groups, "|") != "Friends|Science" {
		t.Errorf("from Gmail: %+v", m)
	}
	if j.Name != "Jörg Müller" || j.Company != "Bau; Co" || j.Phone != "0171 1" || strings.Join(j.Groups, "|") != "Bau" {
		t.Errorf("from Outlook: %+v", j)
	}

	// Several at once, and a group under another name.
	api(t, c, "POST", "/api/contacts/change", map[string]any{"emails": []string{"mary@science.example", "joerg@bau.example", "nobody@x.example"}, "add": "Crew"}, nil)
	api(t, c, "POST", "/api/contacts/change", map[string]any{"emails": []string{"mary@science.example"}, "drop": "friends"}, nil)
	api(t, c, "POST", "/api/contacts/group", map[string]any{"name": "crew", "to": "Bau"}, nil)
	api(t, c, "POST", "/api/contacts/group", map[string]any{"name": "Science", "to": ""}, nil)
	api(t, c, "GET", "/api/contacts/list", nil, &book)
	if len(book.Saved) != 2 || strings.Join(book.Saved[0].Groups, "|") != "Bau" || strings.Join(book.Saved[1].Groups, "|") != "Bau" {
		t.Errorf("groups: %+v", book.Saved)
	}
	// Someone else's address book stays out of reach.
	c2 := newClient(t)
	c2.PostForm("/signup", url.Values{"name": {"Eve"}, "email": {"eve@petrel.test"}, "password": {"a long enough password"}})
	if p := c2.Get("/api/contacts/list"); strings.Contains(p.Body, "mary@") {
		t.Error("someone else's contacts")
	}
}

// TestMute: a muted conversation's new messages leave the inbox for the
// archive; other mail stays.
func TestMute(t *testing.T) {
	t.Setenv("PETREL_ALLOW_PRIVATE_HOSTS", "true")
	ip, sp, u := mailServer(t)
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	c.PostForm("/settings/mailboxes?/connect", url.Values{
		"email": {"ada@example.test"}, "name": {"Ada"}, "password": {"secret"}, "protocol": {"imap"},
		"host": {"127.0.0.1"}, "port": {strconv.Itoa(ip)}, "security": {"plain"},
		"smtpHost": {"127.0.0.1"}, "smtpPort": {strconv.Itoa(sp)}, "smtpSecurity": {"plain"},
	})
	deliver := func(id, subject, refs string) {
		t.Helper()
		raw := "From: Bob <bob@other.test>\r\nTo: ada@example.test\r\nSubject: " + subject + "\r\nDate: " + time.Now().Format(time.RFC1123Z) + "\r\nMessage-ID: <" + id + ">\r\n"
		if refs != "" {
			raw += "In-Reply-To: <" + refs + ">\r\nReferences: <" + refs + ">\r\n"
		}
		raw += "\r\nHi\r\n"
		if _, err := u.Append("INBOX", lit{bytes.NewReader([]byte(raw)), int64(len(raw))}, &imap.AppendOptions{Time: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	deliver("a1@other.test", "Endless thread", "")
	deliver("b1@other.test", "Something else", "")
	var in struct {
		Messages []struct{ ID, ThreadID, Subject string }
	}
	api(t, c, "GET", "/api/mail/messages?mailbox=inbox", nil, &in)
	var thread string
	for _, m := range in.Messages {
		if m.Subject == "Endless thread" {
			thread = m.ThreadID
		}
	}
	if thread == "" {
		t.Fatalf("inbox: %+v", in)
	}
	if s := api(t, c, "POST", "/api/mail/mute", map[string]any{"threads": []string{thread}, "mute": true}, nil); s != 200 {
		t.Fatalf("mute: %d", s)
	}
	var muted []string
	api(t, c, "GET", "/api/mail/mute", nil, &muted)
	if len(muted) != 1 || muted[0] != thread {
		t.Fatalf("muted: %v", muted)
	}
	deliver("a2@other.test", "Re: Endless thread", "a1@other.test")
	if err := app.Current.Mail.SweepMuted(context.Background()); err != nil {
		t.Fatal(err)
	}
	in.Messages = nil
	api(t, c, "GET", "/api/mail/messages?mailbox=inbox", nil, &in)
	if len(in.Messages) != 1 || in.Messages[0].Subject != "Something else" {
		t.Errorf("inbox after the sweep: %+v", in.Messages)
	}
	var arch struct{ Total int }
	api(t, c, "GET", "/api/mail/messages?mailbox=archive", nil, &arch)
	if arch.Total != 2 {
		t.Errorf("archive: %d messages", arch.Total)
	}
	api(t, c, "POST", "/api/mail/mute", map[string]any{"threads": []string{thread}, "mute": false}, nil)
	muted = nil
	api(t, c, "GET", "/api/mail/mute", nil, &muted)
	if len(muted) != 0 {
		t.Errorf("after unmuting: %v", muted)
	}
}

// TestStandingSweep: of a sender's mail only the newest stays in the inbox,
// or what is young enough, each time the job runs.
func TestStandingSweep(t *testing.T) {
	t.Setenv("PETREL_ALLOW_PRIVATE_HOSTS", "true")
	ip, sp, u := mailServer(t)
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	c.PostForm("/settings/mailboxes?/connect", url.Values{
		"email": {"ada@example.test"}, "name": {"Ada"}, "password": {"secret"}, "protocol": {"imap"},
		"host": {"127.0.0.1"}, "port": {strconv.Itoa(ip)}, "security": {"plain"},
		"smtpHost": {"127.0.0.1"}, "smtpPort": {strconv.Itoa(sp)}, "smtpSecurity": {"plain"},
	})
	deliver := func(from, subject string, days int, flags ...imap.Flag) {
		t.Helper()
		at := time.Now().AddDate(0, 0, -days)
		raw := "From: Shop <" + from + ">\r\nTo: ada@example.test\r\nSubject: " + subject + "\r\nDate: " + at.Format(time.RFC1123Z) + "\r\nMessage-ID: <" + subject + "@x.test>\r\n\r\nHi\r\n"
		if _, err := u.Append("INBOX", lit{bytes.NewReader([]byte(raw)), int64(len(raw))}, &imap.AppendOptions{Time: at, Flags: flags}); err != nil {
			t.Fatal(err)
		}
	}
	deliver("shop@x.test", "old", 40)
	deliver("shop@x.test", "starred", 30, imap.FlagFlagged)
	deliver("shop@x.test", "middle", 12)
	deliver("shop@x.test", "new", 1)
	deliver("my-shop@x.test", "other", 50)
	in := func(box string) string {
		t.Helper()
		var got struct{ Messages []struct{ Subject string } }
		api(t, c, "GET", "/api/mail/messages?mailbox="+box, nil, &got)
		var out []string
		for _, m := range got.Messages {
			out = append(out, m.Subject)
		}
		sort.Strings(out)
		return strings.Join(out, " ")
	}
	var accounts []struct{ ID int64 }
	api(t, c, "GET", "/api/mail/accounts", nil, &accounts)
	run := func(sweep map[string]any) {
		t.Helper()
		sweep["accountId"], sweep["email"] = accounts[0].ID, "Shop@x.test"
		api(t, c, "POST", "/api/mail/sweeps", sweep, nil)
		if err := app.Current.Mail.RunSweeps(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	run(map[string]any{"keep": "old", "days": 20, "action": "archive"})
	if a, b := in("inbox"), in("archive"); a != "middle new other starred" || b != "old" {
		t.Errorf("after 20 days: inbox %q, archive %q", a, b)
	}
	run(map[string]any{"keep": "newest", "action": "archive"})
	if a, b := in("inbox"), in("archive"); a != "new other starred" || b != "middle old" {
		t.Errorf("only the newest: inbox %q, archive %q", a, b)
	}
	deliver("shop@x.test", "newer", 0)
	run(map[string]any{"keep": "newest", "action": "archive", "off": true})
	if a := in("inbox"); a != "new newer other starred" {
		t.Errorf("stopped: inbox %q", a)
	}
}

// TestSearchOperators: from:, subject:, before: and has:attachment reach
// the IMAP server as its own search keys.
func TestSearchOperators(t *testing.T) {
	t.Setenv("PETREL_ALLOW_PRIVATE_HOSTS", "true")
	ip, sp, u := mailServer(t)
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	c.PostForm("/settings/mailboxes?/connect", url.Values{
		"email": {"ada@example.test"}, "name": {"Ada"}, "password": {"secret"}, "protocol": {"imap"},
		"host": {"127.0.0.1"}, "port": {strconv.Itoa(ip)}, "security": {"plain"},
		"smtpHost": {"127.0.0.1"}, "smtpPort": {strconv.Itoa(sp)}, "smtpSecurity": {"plain"},
	})
	deliver := func(from, subject, body string, at time.Time) {
		t.Helper()
		raw := "From: " + from + "\r\nTo: ada@example.test\r\nSubject: " + subject + "\r\nDate: " + at.Format(time.RFC1123Z) + "\r\n\r\n" + body + "\r\n"
		if _, err := u.Append("INBOX", lit{bytes.NewReader([]byte(raw)), int64(len(raw))}, &imap.AppendOptions{Time: at}); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().AddDate(0, -2, 0)
	deliver("Bob <bob@other.test>", "Invoice March", "the invoice", old)
	deliver("Carol <carol@other.test>", "Invoice April", "another invoice", time.Now())
	deliver("Bob <bob@other.test>", "Lunch", "pizza?", time.Now())
	find := func(q string) []string {
		t.Helper()
		var res struct{ Messages []struct{ Subject string } }
		api(t, c, "GET", "/api/mail/messages?mailbox=inbox&q="+url.QueryEscape(q), nil, &res)
		var out []string
		for _, m := range res.Messages {
			out = append(out, m.Subject)
		}
		slices.Sort(out)
		return out
	}
	for q, want := range map[string][]string{
		"invoice":               {"Invoice April", "Invoice March"},
		"from:bob":              {"Invoice March", "Lunch"},
		"from:bob invoice":      {"Invoice March"},
		"subject:lunch":         {"Lunch"},
		"invoice newer_than:7d": {"Invoice April"},
		"before:" + time.Now().AddDate(0, -1, 0).Format("2006-01-02"): {"Invoice March"},
	} {
		if got := find(q); !slices.Equal(got, want) {
			t.Errorf("%q: %v, want %v", q, got, want)
		}
	}
}

// TestFollowUps: "remind me if there's no reply" finds a reply in the
// thread, and shows the unanswered message as due.
func TestFollowUps(t *testing.T) {
	t.Setenv("PETREL_ALLOW_PRIVATE_HOSTS", "true")
	ip, sp, u := mailServer(t)
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	c.PostForm("/settings/mailboxes?/connect", url.Values{
		"email": {"ada@example.test"}, "name": {"Ada"}, "password": {"secret"}, "protocol": {"imap"},
		"host": {"127.0.0.1"}, "port": {strconv.Itoa(ip)}, "security": {"plain"},
		"smtpHost": {"127.0.0.1"}, "smtpPort": {strconv.Itoa(sp)}, "smtpSecurity": {"plain"},
	})
	var accounts []app.AccountView
	api(t, c, "GET", "/api/mail/accounts", nil, &accounts)
	acc := accounts[0].ID
	send := func(subject, to string, days int) {
		t.Helper()
		if s := api(t, c, "POST", "/api/mail/send", map[string]any{"accountId": acc, "to": to, "subject": subject, "html": "<p>Hi</p>", "text": "Hi", "followUp": days}, nil); s != 200 {
			t.Fatalf("send %s: %d", subject, s)
		}
	}
	send("Angebot", "Bob <bob@other.test>", 3)
	send("Rechnung", "carol@other.test", 3)
	send("No reminder", "dan@other.test", 0)
	if s := api(t, c, "POST", "/api/mail/send", map[string]any{"accountId": acc, "to": "x@other.test", "subject": "x", "html": "x", "followUp": 31}, nil); s != 400 {
		t.Errorf("31 days: %d", s)
	}
	var list []app.FollowUp
	api(t, c, "GET", "/api/mail/followups", nil, &list)
	if len(list) != 2 || list[0].Due || list[0].Recipients == "" {
		t.Fatalf("follow-ups: %+v", list)
	}

	// Bob answers in the thread, under another subject.
	var sent struct {
		Messages []struct{ ID, Subject string }
	}
	api(t, c, "GET", "/api/mail/messages?mailbox=sent", nil, &sent)
	var msgID string
	for _, m := range sent.Messages {
		if m.Subject == "Angebot" {
			raw := c.Get("/api/mail/raw?id=" + url.QueryEscape(m.ID)).Body
			for _, l := range strings.Split(raw, "\n") {
				if strings.HasPrefix(strings.ToLower(l), "message-id:") {
					msgID = strings.TrimSpace(l[len("message-id:"):])
				}
			}
		}
	}
	if msgID == "" {
		t.Fatal("no Message-ID on the sent copy")
	}
	reply := "From: Bob <bob@other.test>\r\nTo: ada@example.test\r\nSubject: Kurze Frage\r\nDate: " + time.Now().Format(time.RFC1123Z) +
		"\r\nMessage-ID: <reply-1@other.test>\r\nIn-Reply-To: " + msgID + "\r\nReferences: " + msgID + "\r\n\r\nPasst!\r\n"
	if _, err := u.Append("INBOX", lit{bytes.NewReader([]byte(reply)), int64(len(reply))}, &imap.AppendOptions{Time: time.Now()}); err != nil {
		t.Fatal(err)
	}
	// Ada's own message to herself doesn't count as Carol's answer.
	send("Re: Rechnung", "ada@example.test", 0)

	var told []app.FollowUp
	app.Current.Mail.OnFollowUpDue = func(_ context.Context, _ int64, f app.FollowUp) { told = append(told, f) }
	if err := app.Current.Mail.CheckFollowUpsAt(context.Background(), time.Now().Add(4*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if len(told) != 1 || told[0].Subject != "Rechnung" || told[0].Recipients != "carol@other.test" || told[0].SentID == "" {
		t.Errorf("notified: %+v", told)
	}
	list = nil
	api(t, c, "GET", "/api/mail/followups?recheck=1", nil, &list)
	if len(list) != 1 || list[0].Subject != "Rechnung" || !list[0].Due || list[0].SentID == "" {
		t.Fatalf("after checking: %+v", list)
	}
	if s := api(t, c, "POST", "/api/mail/followups", map[string]any{"id": list[0].ID}, nil); s != 200 {
		t.Errorf("dismiss: %d", s)
	}
	list = nil
	api(t, c, "GET", "/api/mail/followups", nil, &list)
	if len(list) != 0 {
		t.Errorf("after dismissing: %+v", list)
	}

	// A scheduled message's follow-up goes when it's cancelled.
	var sched struct{ ID int64 }
	api(t, c, "POST", "/api/mail/schedule", map[string]any{"accountId": acc, "to": "eve@other.test", "subject": "Later", "html": "x", "sendAt": time.Now().Add(time.Hour), "followUp": 2}, &sched)
	list = nil
	api(t, c, "GET", "/api/mail/followups", nil, &list)
	if len(list) != 1 || list[0].Subject != "Later" {
		t.Fatalf("scheduled follow-up: %+v", list)
	}
	due := list[0].DueAt
	api(t, c, "POST", "/api/mail/scheduled", map[string]any{"id": sched.ID, "action": "move", "sendAt": time.Now().Add(25 * time.Hour)}, nil)
	list = nil
	api(t, c, "GET", "/api/mail/followups", nil, &list)
	if by := list[0].DueAt.Sub(due); by < 23*time.Hour || by > 25*time.Hour {
		t.Errorf("the follow-up moved by %v", by)
	}
	api(t, c, "POST", "/api/mail/scheduled", map[string]any{"id": sched.ID, "action": "cancel"}, nil)
	list = nil
	api(t, c, "GET", "/api/mail/followups", nil, &list)
	if len(list) != 0 {
		t.Errorf("after cancelling the scheduled message: %+v", list)
	}
}

// TestPGP: making a key, sending encrypted and signed mail, and reading it.
func TestPGP(t *testing.T) {
	t.Setenv("PETREL_ALLOW_PRIVATE_HOSTS", "true")
	ip, sp, u := mailServer(t)
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	c.PostForm("/settings/mailboxes?/connect", url.Values{
		"email": {"ada@example.test"}, "name": {"Ada"}, "password": {"secret"}, "protocol": {"imap"},
		"host": {"127.0.0.1"}, "port": {strconv.Itoa(ip)}, "security": {"plain"},
		"smtpHost": {"127.0.0.1"}, "smtpPort": {strconv.Itoa(sp)}, "smtpSecurity": {"plain"},
	})
	var accounts []app.AccountView
	api(t, c, "GET", "/api/mail/accounts", nil, &accounts)
	acc := accounts[0].ID

	if p := c.PostForm("/settings/encryption?/generate", url.Values{"email": {"someone@else.test"}, "passphrase": {"correct horse"}, "again": {"correct horse"}}); p.Status != 400 {
		t.Errorf("a key for someone else's address: %d", p.Status)
	}
	if p := c.PostForm("/settings/encryption?/generate", url.Values{"email": {"ada@example.test"}, "name": {"Ada"}, "passphrase": {"correct horse"}, "again": {"correct horse"}}); p.Status != 200 {
		t.Fatalf("generate: %d %s", p.Status, p.Body)
	}
	var status struct {
		Keys     []string
		Unlocked bool
	}
	api(t, c, "GET", "/api/pgp/status", nil, &status)
	if len(status.Keys) != 1 || status.Unlocked {
		t.Fatalf("status: %+v", status)
	}
	if s := api(t, c, "POST", "/api/pgp/unlock", map[string]string{"passphrase": "wrong"}, nil); s != 400 {
		t.Errorf("a wrong passphrase: %d", s)
	}

	// No key for a stranger: refused rather than sent in the clear.
	if s := api(t, c, "POST", "/api/mail/send", map[string]any{"accountId": acc, "to": "stranger@nowhere.test", "subject": "x", "html": "x", "encrypt": true}, nil); s != 400 {
		t.Errorf("encrypting to a stranger: %d", s)
	}
	// Signing needs the key unlocked.
	if s := api(t, c, "POST", "/api/mail/send", map[string]any{"accountId": acc, "to": "ada@example.test", "subject": "x", "html": "x", "sign": true}, nil); s != 403 {
		t.Errorf("signing while locked: %d", s)
	}
	if s := api(t, c, "POST", "/api/pgp/unlock", map[string]string{"passphrase": "correct horse"}, nil); s != 200 {
		t.Fatal("unlock")
	}
	send := map[string]any{"accountId": acc, "to": "ada@example.test", "subject": "Secret plan", "html": "<p>The <b>plan</b> is on.</p>", "text": "The plan is on.", "encrypt": true, "sign": true}
	if s := api(t, c, "POST", "/api/mail/send", send, nil); s != 200 {
		t.Fatalf("send encrypted: %d", s)
	}
	api(t, c, "POST", "/api/mail/send", map[string]any{"accountId": acc, "to": "ada@example.test", "subject": "Signed note", "html": "<p>Signed.</p>", "text": "Signed.", "sign": true}, nil)

	var in list
	api(t, c, "GET", "/api/mail/messages?mailbox=inbox", nil, &in)
	ids := map[string]string{}
	for _, m := range in.Messages {
		ids[m.Subject] = m.ID
	}
	raw := c.Get("/api/mail/raw?id=" + url.QueryEscape(ids["Secret plan"]))
	if !strings.Contains(raw.Body, "multipart/encrypted") || strings.Contains(raw.Body, "plan</b> is on") || !strings.Contains(raw.Body, "Autocrypt: addr=ada@example.test") {
		t.Errorf("not encrypted on the wire: %.600s", raw.Body)
	}
	type view struct {
		Body struct{ HTML string }
		PGP  *app.PGPView
	}
	var v view
	api(t, c, "GET", "/api/mail/message?id="+url.QueryEscape(ids["Secret plan"]), nil, &v)
	if v.PGP == nil || !v.PGP.Decrypted || !strings.Contains(v.Body.HTML, "<b>plan</b>") || v.PGP.Signature == nil || v.PGP.Signature.Status != "good" {
		t.Errorf("decrypted: %+v %q", v.PGP, v.Body.HTML)
	}
	// Kept to send later: sealed when scheduled, so it goes out encrypted
	// though the key is locked by then.
	later := map[string]any{"accountId": acc, "to": "ada@example.test", "subject": "Later plan", "html": "<p>The <b>later</b> plan.</p>", "text": "The later plan.", "encrypt": true, "sign": true, "sendAt": time.Now().Add(time.Hour)}
	var sched struct{ ID int64 }
	if s := api(t, c, "POST", "/api/mail/schedule", later, &sched); s != 200 {
		t.Fatalf("schedule encrypted: %d", s)
	}
	api(t, c, "POST", "/api/pgp/lock", map[string]any{}, nil)
	v = view{}
	api(t, c, "GET", "/api/mail/message?id="+url.QueryEscape(ids["Secret plan"]), nil, &v)
	if v.PGP == nil || !v.PGP.Locked || strings.Contains(v.Body.HTML, "plan") {
		t.Errorf("locked: %+v %q", v.PGP, v.Body.HTML)
	}
	v = view{}
	api(t, c, "GET", "/api/mail/message?id="+url.QueryEscape(ids["Signed note"]), nil, &v)
	if v.PGP == nil || v.PGP.Signature == nil || v.PGP.Signature.Status != "good" || !strings.Contains(v.Body.HTML, "Signed.") {
		t.Errorf("signed: %+v", v.PGP)
	}
	if s := api(t, c, "POST", "/api/mail/scheduled", map[string]any{"id": sched.ID, "action": "now"}, nil); s != 200 {
		t.Fatalf("send the scheduled one: %d", s)
	}
	api(t, c, "GET", "/api/mail/messages?mailbox=inbox&q=Later", nil, &in)
	if len(in.Messages) != 1 {
		t.Fatalf("scheduled encrypted message: %+v", in)
	}
	raw = c.Get("/api/mail/raw?id=" + url.QueryEscape(in.Messages[0].ID))
	if !strings.Contains(raw.Body, "multipart/encrypted") || strings.Contains(raw.Body, "later</b> plan") {
		t.Errorf("scheduled message not encrypted: %.600s", raw.Body)
	}
	t.Run("forged", func(t *testing.T) { pgpForged(t, c, u) })
}

// TestInvitation: an invitation shows in the message, and answering it
// mails the organizer an iTIP reply.
func TestInvitation(t *testing.T) {
	t.Setenv("PETREL_ALLOW_PRIVATE_HOSTS", "true")
	ip, sp, u := mailServer(t)
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	c.PostForm("/settings/mailboxes?/connect", url.Values{
		"email": {"ada@example.test"}, "name": {"Ada"}, "password": {"secret"}, "protocol": {"imap"},
		"host": {"127.0.0.1"}, "port": {strconv.Itoa(ip)}, "security": {"plain"},
		"smtpHost": {"127.0.0.1"}, "smtpPort": {strconv.Itoa(sp)}, "smtpSecurity": {"plain"},
	})
	ics := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\nMETHOD:REQUEST\r\nBEGIN:VEVENT\r\nUID:review-1@example.com\r\nDTSTAMP:20261117T100000Z\r\nDTSTART:20261120T140000Z\r\nDTEND:20261120T150000Z\r\nSUMMARY:Design review\r\nORGANIZER;CN=Lena:mailto:lena@example.com\r\nATTENDEE;PARTSTAT=NEEDS-ACTION;RSVP=TRUE:mailto:ada@example.test\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	raw := "From: Lena <lena@example.com>\r\nTo: ada@example.test\r\nSubject: Invitation: Design review\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nContent-Type: text/plain\r\n\r\nYou're invited.\r\n--b\r\nContent-Type: text/calendar; method=REQUEST; charset=utf-8\r\nContent-Disposition: attachment; filename=invite.ics\r\n\r\n" + ics + "--b--\r\n"
	if _, err := u.Append("INBOX", lit{bytes.NewReader([]byte(raw)), int64(len(raw))}, &imap.AppendOptions{Time: time.Now()}); err != nil {
		t.Fatal(err)
	}
	var in list
	api(t, c, "GET", "/api/mail/messages?mailbox=inbox", nil, &in)
	id := in.Messages[0].ID
	var v struct {
		Invite *app.InviteView
	}
	api(t, c, "GET", "/api/mail/message?id="+url.QueryEscape(id), nil, &v)
	if v.Invite == nil || v.Invite.Method != "REQUEST" || v.Invite.Event.Title != "Design review" || v.Invite.Status != "NEEDS-ACTION" {
		t.Fatalf("invite: %+v", v.Invite)
	}
	if s := api(t, c, "POST", "/api/cal/respond", map[string]string{"id": id, "part": v.Invite.Part, "status": "accepted"}, nil); s != 200 {
		t.Fatalf("respond: %d", s)
	}
	// The test server delivers everything to Ada: the reply is there.
	api(t, c, "GET", "/api/mail/messages?mailbox=inbox", nil, &in)
	var reply string
	for _, m := range in.Messages {
		if strings.HasPrefix(m.Subject, "Accepted: Design review") {
			reply = m.ID
		}
	}
	if reply == "" {
		t.Fatalf("no reply: %+v", in.Messages)
	}
	r := c.Get("/api/mail/raw?id=" + url.QueryEscape(reply))
	for _, want := range []string{`To: "Lena" <lena@example.com>`, "text/calendar", "method=REPLY", "METHOD:REPLY", "PARTSTAT=ACCEPTED", "review-1@example.com"} {
		if !strings.Contains(r.Body, want) {
			t.Errorf("reply lacks %q", want)
		}
	}
	// Another time instead: the organizer gets a proposal.
	at := time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC)
	other := map[string]any{"start": at, "end": at.Add(time.Hour), "note": "Friday is full.", "when": "Saturday at 10"}
	if s := api(t, c, "POST", "/api/cal/respond", map[string]any{"id": id, "part": v.Invite.Part, "status": "tentative", "other": map[string]any{"start": at, "end": at}}, nil); s != 400 {
		t.Errorf("a proposal without a length: %d", s)
	}
	if s := api(t, c, "POST", "/api/cal/respond", map[string]any{"id": id, "part": v.Invite.Part, "status": "tentative", "other": other}, nil); s != 200 {
		t.Fatalf("propose: %d", s)
	}
	api(t, c, "GET", "/api/mail/messages?mailbox=inbox", nil, &in)
	reply = ""
	for _, m := range in.Messages {
		if strings.HasPrefix(m.Subject, "New time proposed: Design review") {
			reply = m.ID
		}
	}
	if reply == "" {
		t.Fatalf("no proposal: %+v", in.Messages)
	}
	r = c.Get("/api/mail/raw?id=" + url.QueryEscape(reply))
	for _, want := range []string{"method=COUNTER", "METHOD:COUNTER", "DTSTART:20261121T090000Z", "COMMENT:Friday is full.", "Saturday at 10"} {
		if !strings.Contains(strings.ReplaceAll(r.Body, "=\r\n", ""), want) {
			t.Errorf("proposal lacks %q", want)
		}
	}
	// It is for Lena, whose meeting it is, not for me to take.
	api(t, c, "GET", "/api/mail/message?id="+url.QueryEscape(reply), nil, &v)
	if v.Invite == nil || v.Invite.Method != "COUNTER" {
		t.Fatalf("proposal: %+v", v.Invite)
	}
	if s := api(t, c, "POST", "/api/cal/proposal", map[string]string{"id": reply, "part": v.Invite.Part}, nil); s != 400 {
		t.Errorf("took a proposal for someone else's meeting: %d", s)
	}
}

// TestOneAnswer: where the calendar's server tells the organizer about a
// changed answer, Petrel doesn't as well.
func TestOneAnswer(t *testing.T) {
	t.Setenv("PETREL_ALLOW_PRIVATE_HOSTS", "true")
	dav := &caltest.Server{Password: "secret", Calendars: []string{"Personal", "shared-team"}, Schedules: true}
	asked := func() {}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked()
		dav.ServeHTTP(w, r)
	}))
	defer srv.Close()
	ip, sp, u := mailServer(t)
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	c.PostForm("/settings/mailboxes?/connect", url.Values{
		"email": {"ada@example.test"}, "name": {"Ada"}, "password": {"secret"}, "protocol": {"imap"},
		"host": {"127.0.0.1"}, "port": {strconv.Itoa(ip)}, "security": {"plain"}, "caldav": {srv.URL + "/dav/"},
		"smtpHost": {"127.0.0.1"}, "smtpPort": {strconv.Itoa(sp)}, "smtpSecurity": {"plain"},
	})
	// The page is reloaded while its calendars are looked for: that isn't
	// kept as there being none.
	gone, leave := context.WithCancel(context.Background())
	asked = leave
	_, _ = app.Current.Mail.Calendars(gone, 1)
	asked = func() {}
	if gone.Err() == nil {
		t.Fatal("the calendars were known already")
	}
	var cals []app.CalendarView
	if api(t, c, "GET", "/api/cal/calendars", nil, &cals); len(cals) != 2 {
		t.Fatalf("calendars after a reload: %+v", cals)
	}
	day := time.Now().UTC().AddDate(0, 0, 3).Format("20060102")
	put := func(subject, extra string) {
		t.Helper()
		raw := "From: Lena <lena@example.com>\r\nTo: ada@example.test\r\nSubject: " + subject + "\r\nMIME-Version: 1.0\r\nContent-Type: text/calendar; method=REQUEST; charset=utf-8; name=invite.ics\r\nContent-Disposition: attachment; filename=invite.ics\r\n\r\n" +
			"BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\nMETHOD:REQUEST\r\nBEGIN:VEVENT\r\nUID:one-1@example.com\r\nDTSTAMP:20261117T100000Z\r\nDTSTART:" + day + "T140000Z\r\nDTEND:" + day + "T150000Z\r\nSUMMARY:Review\r\nORGANIZER;CN=Lena:mailto:lena@example.com\r\nATTENDEE;PARTSTAT=NEEDS-ACTION;RSVP=TRUE:mailto:ada@example.test\r\n" + extra + "END:VEVENT\r\nEND:VCALENDAR\r\n"
		if _, err := u.Append("INBOX", lit{bytes.NewReader([]byte(raw)), int64(len(raw))}, &imap.AppendOptions{Time: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	find := func(subject string) string {
		t.Helper()
		var in list
		api(t, c, "GET", "/api/mail/messages?mailbox=inbox", nil, &in)
		for _, m := range in.Messages {
			if m.Subject == subject {
				return m.ID
			}
		}
		t.Fatalf("no message %s: %+v", subject, in.Messages)
		return ""
	}
	// Answers mailed by Petrel land here, those of the server in Replied.
	mailed := func() int {
		t.Helper()
		var in list
		api(t, c, "GET", "/api/mail/messages?mailbox=inbox", nil, &in)
		n := 0
		for _, m := range in.Messages {
			if strings.HasSuffix(m.Subject, "Review") {
				n++
			}
		}
		return n
	}
	expect := func(what string, mails int, server ...string) {
		t.Helper()
		if n := mailed(); n != mails || !slices.Equal(dav.Replied, server) {
			t.Fatalf("%s: %d mails, server %v; want %d, %v", what, n, dav.Replied, mails, server)
		}
	}
	respond := func(id string, body map[string]any) {
		t.Helper()
		var v struct{ Invite *app.InviteView }
		api(t, c, "GET", "/api/mail/message?id="+url.QueryEscape(id), nil, &v)
		if v.Invite == nil {
			t.Fatal("no invitation")
		}
		body["id"], body["part"] = id, v.Invite.Part
		if s := api(t, c, "POST", "/api/cal/respond", body, nil); s != 200 {
			t.Fatalf("respond: %d", s)
		}
	}
	put("Invite", "")
	id := find("Invite")
	respond(id, map[string]any{"status": "accepted"})
	expect("a first answer", 1)
	respond(id, map[string]any{"status": "tentative"})
	expect("changed", 1, "TENTATIVE")
	respond(id, map[string]any{"status": "tentative"})
	expect("the same again", 2, "TENTATIVE")
	// Declined in the message, then accepted in the calendar.
	respond(id, map[string]any{"status": "declined"})
	expect("declined", 2, "TENTATIVE", "DECLINED")
	var events []app.EventView
	from := time.Now().UTC()
	api(t, c, "GET", "/api/cal/events?from="+url.QueryEscape(from.Format(time.RFC3339))+"&to="+url.QueryEscape(from.AddDate(0, 0, 7).Format(time.RFC3339)), nil, &events)
	if len(events) != 1 || events[0].Attendees[0].Status != "DECLINED" {
		t.Fatalf("events: %+v", events)
	}
	if s := api(t, c, "POST", "/api/cal/answer", map[string]any{"id": events[0].ID, "status": "accepted"}, nil); s != 200 {
		t.Fatalf("answer: %d", s)
	}
	expect("answered in the calendar", 2, "TENTATIVE", "DECLINED", "ACCEPTED")
	// The server says nothing about a single date.
	put("One date", "RECURRENCE-ID:"+day+"T140000Z\r\n")
	respond(find("One date"), map[string]any{"status": "declined"})
	expect("a single date", 3, "TENTATIVE", "DECLINED", "ACCEPTED")
	// A proposal is the one mail, though it makes my answer a maybe.
	at := time.Now().UTC().AddDate(0, 0, 4)
	respond(id, map[string]any{"status": "tentative", "other": map[string]any{"start": at, "end": at.Add(time.Hour), "when": "later"}})
	expect("a proposal", 4, "TENTATIVE", "DECLINED", "ACCEPTED")
	// In a calendar shared with me the server tells nobody.
	req, _ := http.NewRequest("PUT", srv.URL+"/dav/me/calendars/shared-team/team.ics", strings.NewReader(
		"BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\nBEGIN:VEVENT\r\nUID:team\r\nDTSTAMP:20261117T100000Z\r\nDTSTART:"+day+"T160000Z\r\nDTEND:"+day+"T170000Z\r\nSUMMARY:Team Review\r\nORGANIZER:mailto:lena@example.com\r\nATTENDEE;PARTSTAT=NEEDS-ACTION:mailto:ada@example.test\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"))
	req.SetBasicAuth("ada@example.test", "secret")
	req.Header.Set("Content-Type", "text/calendar")
	res, err := http.DefaultClient.Do(req)
	if err != nil || res.StatusCode >= 300 {
		t.Fatalf("put: %v %v", res, err)
	}
	res.Body.Close()
	events = nil
	api(t, c, "GET", "/api/cal/events?from="+url.QueryEscape(from.Format(time.RFC3339))+"&to="+url.QueryEscape(from.AddDate(0, 0, 7).Format(time.RFC3339)), nil, &events)
	i := slices.IndexFunc(events, func(e app.EventView) bool { return e.UID == "team" })
	if i < 0 {
		t.Fatalf("events: %+v", events)
	}
	if s := api(t, c, "POST", "/api/cal/answer", map[string]any{"id": events[i].ID, "status": "accepted"}, nil); s != 200 {
		t.Fatalf("answer: %d", s)
	}
	expect("answered in a shared calendar", 5, "TENTATIVE", "DECLINED", "ACCEPTED")
	// A note goes by mail, once: the server couldn't pass it on.
	noted := func(note string) (n int) {
		t.Helper()
		var in list
		api(t, c, "GET", "/api/mail/messages?mailbox=inbox", nil, &in)
		for _, m := range in.Messages {
			if raw := strings.ReplaceAll(c.Get("/api/mail/raw?id="+url.QueryEscape(m.ID)).Body, "=\r\n", ""); strings.Contains(raw, "\n"+note) && strings.Contains(raw, "COMMENT:"+note) {
				n++
			}
		}
		return n
	}
	respond(id, map[string]any{"status": "declined", "note": " On holiday that week. "})
	expect("declined with a note", 6, "TENTATIVE", "DECLINED", "ACCEPTED")
	if n := noted("On holiday that week."); n != 1 {
		t.Errorf("%d answers with the note", n)
	}
	i = slices.IndexFunc(events, func(e app.EventView) bool { return e.UID == "one-1@example.com" })
	if s := api(t, c, "POST", "/api/cal/answer", map[string]any{"id": events[i].ID, "status": "accepted", "note": "I can come after all."}, nil); s != 200 {
		t.Fatalf("answer with a note: %d", s)
	}
	expect("accepted in the calendar with a note", 7, "TENTATIVE", "DECLINED", "ACCEPTED")
	if n := noted("I can come after all."); n != 1 {
		t.Errorf("%d answers with the note", n)
	}
	// One of spaces is none.
	respond(id, map[string]any{"status": "tentative", "note": "  "})
	expect("an empty note", 7, "TENTATIVE", "DECLINED", "ACCEPTED", "TENTATIVE")
}

// TestSendLater: a message kept to send at a time, listed, cancelled back
// into Drafts, or sent on time by the minute job.
func TestSendLater(t *testing.T) {
	t.Setenv("PETREL_ALLOW_PRIVATE_HOSTS", "true")
	ip, sp, _ := mailServer(t)
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	c.PostForm("/settings/mailboxes?/connect", url.Values{
		"email": {"ada@example.test"}, "name": {"Ada"}, "password": {"secret"}, "protocol": {"imap"},
		"host": {"127.0.0.1"}, "port": {strconv.Itoa(ip)}, "security": {"plain"},
		"smtpHost": {"127.0.0.1"}, "smtpPort": {strconv.Itoa(sp)}, "smtpSecurity": {"plain"},
	})
	var accounts []app.AccountView
	api(t, c, "GET", "/api/mail/accounts", nil, &accounts)
	acc := accounts[0].ID
	later := time.Now().Add(2 * time.Hour)
	msg := func(subject string, at time.Time) map[string]any {
		return map[string]any{"accountId": acc, "to": "Ada <ada@example.test>", "subject": subject, "html": "<p>Later</p>", "text": "Later", "sendAt": at}
	}

	if s := api(t, c, "POST", "/api/mail/schedule", msg("Too early", time.Now().Add(-time.Hour)), nil); s != 400 {
		t.Errorf("a time in the past: %d", s)
	}
	if s := api(t, c, "POST", "/api/mail/schedule", map[string]any{"accountId": acc, "subject": "Nobody", "html": "x", "sendAt": later}, nil); s != 400 {
		t.Errorf("no recipient: %d", s)
	}
	var one, two struct{ ID int64 }
	api(t, c, "POST", "/api/mail/schedule", msg("Second", later.Add(time.Hour)), &two)
	if s := api(t, c, "POST", "/api/mail/schedule", msg("First", later), &one); s != 200 || one.ID == 0 {
		t.Fatalf("schedule: %d", s)
	}
	var waiting []app.Scheduled
	api(t, c, "GET", "/api/mail/scheduled", nil, &waiting)
	if len(waiting) != 2 || waiting[0].Subject != "First" || waiting[0].Recipients != "Ada" || !waiting[0].SendAt.Equal(later.Truncate(time.Millisecond)) {
		t.Fatalf("waiting: %+v", waiting)
	}
	// Nothing goes before its time.
	if err := app.Current.Mail.SendDue(context.Background()); err != nil {
		t.Fatal(err)
	}
	var in list
	api(t, c, "GET", "/api/mail/messages?mailbox=inbox", nil, &in)
	if in.Total != 0 {
		t.Fatalf("sent too early: %+v", in)
	}

	// Another time, not one that is past.
	for at, want := range map[time.Time]int{later.Add(3 * time.Hour): 200, time.Now().Add(-time.Hour): 400} {
		if s := api(t, c, "POST", "/api/mail/scheduled", map[string]any{"id": one.ID, "action": "move", "sendAt": at}, nil); s != want {
			t.Errorf("moved to %v: %d", at, s)
		}
	}
	waiting = nil
	api(t, c, "GET", "/api/mail/scheduled", nil, &waiting)
	if len(waiting) != 2 || waiting[1].Subject != "First" || !waiting[1].SendAt.Equal(later.Add(3*time.Hour).Truncate(time.Millisecond)) {
		t.Fatalf("after moving: %+v", waiting)
	}

	// Cancelled: back in Drafts, and no longer waiting.
	var cancelled struct{ DraftID string }
	if s := api(t, c, "POST", "/api/mail/scheduled", map[string]any{"id": two.ID, "action": "cancel"}, &cancelled); s != 200 || cancelled.DraftID == "" {
		t.Fatalf("cancel: %d %+v", s, cancelled)
	}
	var drafts list
	api(t, c, "GET", "/api/mail/messages?mailbox=drafts", nil, &drafts)
	if drafts.Total != 1 || drafts.Messages[0].Subject != "Second" {
		t.Fatalf("drafts: %+v", drafts)
	}
	if s := api(t, c, "POST", "/api/mail/scheduled", map[string]any{"id": two.ID, "action": "cancel"}, nil); s != 404 {
		t.Errorf("cancelling twice: %d", s)
	}

	// Sent now, then gone from the list; someone else's can't be touched.
	other := c.Browser()
	other.PostForm("/signup", url.Values{"name": {"Eve"}, "email": {"eve@petrel.test"}, "password": {"a long enough password"}})
	if s := api(t, other, "POST", "/api/mail/scheduled", map[string]any{"id": one.ID, "action": "now"}, nil); s != 404 {
		t.Errorf("another user sent it: %d", s)
	}
	if s := api(t, other, "POST", "/api/mail/scheduled", map[string]any{"id": one.ID, "action": "move", "sendAt": later}, nil); s != 404 {
		t.Errorf("another user moved it: %d", s)
	}
	if s := api(t, c, "POST", "/api/mail/scheduled", map[string]any{"id": one.ID, "action": "now"}, nil); s != 200 {
		t.Fatalf("send now: %d", s)
	}
	api(t, c, "GET", "/api/mail/messages?mailbox=inbox", nil, &in)
	if in.Total != 1 || in.Messages[0].Subject != "First" {
		t.Fatalf("inbox after sending: %+v", in)
	}
	api(t, c, "GET", "/api/mail/scheduled", nil, &waiting)
	if len(waiting) != 0 {
		t.Errorf("still waiting: %+v", waiting)
	}

	// Asked for several times at once, and with the job running: sent once.
	api(t, c, "POST", "/api/mail/schedule", msg("Once", later), &one)
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() { _ = app.Current.Mail.SendScheduledNow(context.Background(), 1, one.ID) })
	}
	wg.Wait()
	api(t, c, "GET", "/api/mail/messages?mailbox=inbox", nil, &in)
	if in.Total != 2 {
		t.Fatalf("sent %d times", in.Total-1)
	}

	// While it's being sent it can't be taken back, or it would be both.
	api(t, c, "POST", "/api/mail/schedule", msg("Going", later), &one)
	if _, err := app.Current.DB.Exec(`UPDATE scheduled_sends SET claimed_at = ? WHERE id = ?`, time.Now().UnixMilli(), one.ID); err != nil {
		t.Fatal(err)
	}
	if s := api(t, c, "POST", "/api/mail/scheduled", map[string]any{"id": one.ID, "action": "cancel"}, nil); s != 404 {
		t.Errorf("taken back while it's sent: %d", s)
	}
	if s := api(t, c, "POST", "/api/mail/scheduled", map[string]any{"id": one.ID, "action": "move", "sendAt": later}, nil); s != 404 {
		t.Errorf("moved while it's sent: %d", s)
	}
}

// TestSignatures: kept, changed, cleaned, each user's own, deleted.
func TestSignatures(t *testing.T) {
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	const at = "/api/mail/signatures"
	var got app.Signature
	if s := api(t, c, "POST", at, map[string]any{"name": " Short ", "html": `<b>Ada</b><script>x()</script>`}, &got); s != 200 || got.ID == 0 || got.Name != "Short" || got.HTML != "<b>Ada</b>" {
		t.Fatalf("save: %d %+v", s, got)
	}
	if s := api(t, c, "POST", at, map[string]any{"name": " ", "html": "x"}, nil); s != 400 {
		t.Errorf("no name: %d", s)
	}
	other := c.Browser()
	other.PostForm("/signup", url.Values{"name": {"Eve"}, "email": {"eve@petrel.test"}, "password": {"a long enough password"}})
	if s := api(t, other, "POST", at, map[string]any{"id": got.ID, "name": "Stolen", "html": "x"}, nil); s != 404 {
		t.Errorf("another user's changed: %d", s)
	}
	api(t, other, "POST", at, map[string]any{"id": got.ID, "delete": true}, nil)
	var list []app.Signature
	api(t, other, "GET", at, nil, &list)
	if len(list) != 0 {
		t.Errorf("another user sees them: %+v", list)
	}
	api(t, c, "POST", at, map[string]any{"id": got.ID, "name": "Brief", "html": "A."}, nil)
	api(t, c, "GET", at, nil, &list)
	if len(list) != 1 || list[0].Name != "Brief" || list[0].HTML != "A." {
		t.Fatalf("changed: %+v", list)
	}
	api(t, c, "POST", at, map[string]any{"id": got.ID, "delete": true}, nil)
	api(t, c, "GET", at, nil, &list)
	if len(list) != 0 {
		t.Errorf("deleted: %+v", list)
	}
}

// TestTemplates: kept, replaced by name, cleaned, each user's own, deleted.
func TestTemplates(t *testing.T) {
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	var got app.Template
	if s := api(t, c, "POST", "/api/mail/templates", map[string]any{"name": " Thanks ", "subject": "Thank you", "html": `<p>Thanks <b>a lot</b></p><script>x()</script>`}, &got); s != 200 || got.ID == 0 || got.Name != "Thanks" {
		t.Fatalf("save: %d %+v", s, got)
	}
	if strings.Contains(got.HTML, "script") || !strings.Contains(got.HTML, "<b>a lot</b>") {
		t.Errorf("not cleaned: %q", got.HTML)
	}
	if s := api(t, c, "POST", "/api/mail/templates", map[string]any{"name": " ", "html": "x"}, nil); s != 400 {
		t.Errorf("no name: %d", s)
	}
	var again app.Template
	api(t, c, "POST", "/api/mail/templates", map[string]any{"name": "Thanks", "html": "<p>Many thanks</p>"}, &again)
	api(t, c, "POST", "/api/mail/templates", map[string]any{"name": "Address", "html": "<p>Main St 1</p>"}, nil)
	var list []app.Template
	api(t, c, "GET", "/api/mail/templates", nil, &list)
	if len(list) != 2 || list[0].Name != "Address" || list[1].ID != got.ID || list[1].HTML != "<p>Many thanks</p>" {
		t.Fatalf("list: %+v", list)
	}
	other := c.Browser()
	other.PostForm("/signup", url.Values{"name": {"Eve"}, "email": {"eve@petrel.test"}, "password": {"a long enough password"}})
	api(t, other, "POST", "/api/mail/templates", map[string]any{"id": got.ID, "delete": true}, nil)
	var theirs []app.Template
	api(t, other, "GET", "/api/mail/templates", nil, &theirs)
	if len(theirs) != 0 {
		t.Errorf("another user sees them: %+v", theirs)
	}
	api(t, c, "GET", "/api/mail/templates", nil, &list)
	if len(list) != 2 {
		t.Fatalf("another user deleted one: %+v", list)
	}
	// Saved with its ID, a template is renamed, not copied; another user's
	// ID changes nothing of Ada's.
	api(t, other, "POST", "/api/mail/templates", map[string]any{"id": got.ID, "name": "Stolen", "html": "x"}, nil)
	var renamed app.Template
	api(t, c, "POST", "/api/mail/templates", map[string]any{"id": got.ID, "name": "Thank you note", "html": "<p>Many thanks</p>"}, &renamed)
	api(t, c, "GET", "/api/mail/templates", nil, &list)
	if renamed.ID != got.ID || len(list) != 2 || list[1].Name != "Thank you note" || list[1].ID != got.ID {
		t.Fatalf("rename: %+v %+v", renamed, list)
	}
	api(t, c, "POST", "/api/mail/templates", map[string]any{"id": got.ID, "delete": true}, nil)
	api(t, c, "GET", "/api/mail/templates", nil, &list)
	if len(list) != 2-1 {
		t.Errorf("after delete: %+v", list)
	}
}

// TestPin: a pinned message comes first page of the inbox in Pinned, as
// Outlook's Pin; searches and later pages leave it out; unpinning ends it.
func TestPin(t *testing.T) {
	t.Setenv("PETREL_ALLOW_PRIVATE_HOSTS", "true")
	ip, sp, u := mailServer(t)
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	c.PostForm("/settings/mailboxes?/connect", url.Values{
		"email": {"ada@example.test"}, "name": {"Ada"}, "password": {"secret"}, "protocol": {"imap"},
		"host": {"127.0.0.1"}, "port": {strconv.Itoa(ip)}, "security": {"plain"},
		"smtpHost": {"127.0.0.1"}, "smtpPort": {strconv.Itoa(sp)}, "smtpSecurity": {"plain"},
	})
	for i, subject := range []string{"Old but important", "Newer", "Newest"} {
		raw := "From: Bob <bob@other.test>\r\nTo: ada@example.test\r\nSubject: " + subject + "\r\nDate: " + time.Now().Add(time.Duration(i)*time.Minute).Format(time.RFC1123Z) + "\r\nMessage-ID: <p" + strconv.Itoa(i) + "@other.test>\r\n\r\nHi\r\n"
		if _, err := u.Append("INBOX", lit{bytes.NewReader([]byte(raw)), int64(len(raw))}, &imap.AppendOptions{Time: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	type res struct {
		Messages []struct{ ID, Subject string }
		Pinned   []struct {
			ID, Subject string
			Pinned      bool
		}
	}
	var in res
	api(t, c, "GET", "/api/mail/messages?mailbox=inbox", nil, &in)
	if len(in.Messages) != 3 || len(in.Pinned) != 0 {
		t.Fatalf("inbox: %+v", in)
	}
	old := in.Messages[2]
	if old.Subject != "Old but important" {
		t.Fatalf("order: %+v", in.Messages)
	}
	if s := api(t, c, "POST", "/api/mail/actions", map[string]any{"ids": []string{old.ID}, "action": "pin"}, nil); s != 200 {
		t.Fatalf("pin: %d", s)
	}
	in = res{}
	api(t, c, "GET", "/api/mail/messages?mailbox=inbox", nil, &in)
	if len(in.Pinned) != 1 || in.Pinned[0].ID != old.ID || !in.Pinned[0].Pinned {
		t.Errorf("pinned: %+v", in.Pinned)
	}
	for _, q := range []string{"mailbox=inbox&offset=1", "mailbox=inbox&q=Old", "mailbox=archive", "mailbox=inbox&unread=true"} {
		in = res{}
		api(t, c, "GET", "/api/mail/messages?"+q, nil, &in)
		if len(in.Pinned) != 0 {
			t.Errorf("%s: pinned shown: %+v", q, in.Pinned)
		}
	}
	api(t, c, "POST", "/api/mail/actions", map[string]any{"ids": []string{old.ID}, "action": "unpin"}, nil)
	in = res{}
	api(t, c, "GET", "/api/mail/messages?mailbox=inbox", nil, &in)
	if len(in.Pinned) != 0 {
		t.Errorf("still pinned: %+v", in.Pinned)
	}
}

// TestHandOffMessage: the app hands a whole message to the browser, to
// save in the file picker as an .eml named after its subject.
func TestHandOffMessage(t *testing.T) {
	t.Setenv("PETREL_ALLOW_PRIVATE_HOSTS", "true")
	t.Setenv("PETREL_FILES", "keel Office=https://office.example/picker")
	ip, sp, u := mailServer(t)
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	c.PostForm("/settings/mailboxes?/connect", url.Values{
		"email": {"ada@example.test"}, "name": {"Ada"}, "password": {"secret"}, "protocol": {"imap"},
		"host": {"127.0.0.1"}, "port": {strconv.Itoa(ip)}, "security": {"plain"},
		"smtpHost": {"127.0.0.1"}, "smtpPort": {strconv.Itoa(sp)}, "smtpSecurity": {"plain"},
	})
	raw := "From: Bob <bob@other.test>\r\nTo: ada@example.test\r\nSubject: Q1: plan/budget\r\nDate: " + time.Now().Format(time.RFC1123Z) + "\r\nMessage-ID: <h1@other.test>\r\n\r\nThe numbers\r\n"
	if _, err := u.Append("INBOX", lit{bytes.NewReader([]byte(raw)), int64(len(raw))}, &imap.AppendOptions{Time: time.Now()}); err != nil {
		t.Fatal(err)
	}
	var in struct {
		Messages []struct {
			ID   string
			Seen bool
		}
	}
	api(t, c, "GET", "/api/mail/messages?mailbox=inbox", nil, &in)
	var out struct{ Path string }
	if s := api(t, c, "POST", "/api/native/handoff", map[string]string{"id": in.Messages[0].ID, "part": "raw", "mode": "save", "subject": "Q1: plan/budget"}, &out); s != 200 {
		t.Fatalf("handoff: %d", s)
	}
	tok := strings.TrimPrefix(out.Path, "native/files?t=")
	file := c.Get("/api/native/file?t=" + tok)
	if file.Status != 200 || !strings.Contains(file.Body, "The numbers") || !strings.Contains(file.Header.Get("Content-Disposition"), `"Q1 plan budget.eml"`) {
		t.Fatalf("file: %d %q %q", file.Status, file.Header.Get("Content-Disposition"), file.Body)
	}
	api(t, c, "GET", "/api/mail/messages?mailbox=inbox", nil, &in)
	if in.Messages[0].Seen {
		t.Errorf("handing off marked it read")
	}
	if s := api(t, c, "POST", "/api/native/handoff", map[string]string{"id": in.Messages[0].ID, "part": "raw", "mode": "edit"}, nil); s != 400 {
		t.Errorf("edit of a message: %d", s)
	}
}

// TestHandOffInvoice: the app files a PDF as an invoice through the
// browser, only when the operator turned invoices on, and never a Word
// file or the whole message.
func TestHandOffInvoice(t *testing.T) {
	t.Setenv("PETREL_ALLOW_PRIVATE_HOSTS", "true")
	t.Setenv("PETREL_FILES", "keel Office=https://office.example/picker")
	t.Setenv("PETREL_FILES_INVOICES", "true")
	ip, sp, u := mailServer(t)
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	c.PostForm("/settings/mailboxes?/connect", url.Values{
		"email": {"ada@example.test"}, "name": {"Ada"}, "password": {"secret"}, "protocol": {"imap"},
		"host": {"127.0.0.1"}, "port": {strconv.Itoa(ip)}, "security": {"plain"},
		"smtpHost": {"127.0.0.1"}, "smtpPort": {strconv.Itoa(sp)}, "smtpSecurity": {"plain"},
	})
	raw := "From: Billing <billing@other.test>\r\nTo: ada@example.test\r\nSubject: Invoice 42\r\nDate: " + time.Now().Format(time.RFC1123Z) + "\r\nMessage-ID: <inv42@other.test>\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n" +
		"--b\r\nContent-Type: text/plain\r\n\r\nAttached.\r\n" +
		"--b\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment; filename=\"R42.pdf\"\r\n\r\n%PDF-1.4 fake\r\n" +
		"--b\r\nContent-Type: application/vnd.openxmlformats-officedocument.wordprocessingml.document\r\nContent-Disposition: attachment; filename=\"Note.docx\"\r\n\r\nPK fake\r\n--b--\r\n"
	if _, err := u.Append("INBOX", lit{bytes.NewReader([]byte(raw)), int64(len(raw))}, &imap.AppendOptions{Time: time.Now()}); err != nil {
		t.Fatal(err)
	}
	var in struct{ Messages []struct{ ID string } }
	api(t, c, "GET", "/api/mail/messages?mailbox=inbox", nil, &in)
	var msg app.MessageView
	api(t, c, "GET", "/api/mail/message?id="+url.QueryEscape(in.Messages[0].ID), nil, &msg)
	part := map[string]string{}
	for _, a := range msg.Attachments {
		part[a.Name] = a.ID
	}
	var picker struct {
		Name     string
		Invoices bool
	}
	if api(t, c, "GET", "/api/native/handoff", nil, &picker); !picker.Invoices {
		t.Fatalf("picker: %+v", picker)
	}
	var out struct{ Path string }
	if s := api(t, c, "POST", "/api/native/handoff", map[string]string{"id": msg.ID, "part": part["R42.pdf"], "mode": "invoice"}, &out); s != 200 {
		t.Fatalf("invoice: %d", s)
	}
	if file := c.Get("/api/native/file?t=" + strings.TrimPrefix(out.Path, "native/files?t=")); file.Status != 200 || !strings.Contains(file.Body, "%PDF") {
		t.Fatalf("file: %d %q", file.Status, file.Body)
	}
	if page := c.Get("/" + out.Path); page.Status != 200 {
		t.Fatalf("page: %d", page.Status)
	}
	if s := api(t, c, "POST", "/api/native/handoff", map[string]string{"id": msg.ID, "part": part["Note.docx"], "mode": "invoice"}, nil); s != 400 {
		t.Errorf("docx as invoice: %d", s)
	}
	if s := api(t, c, "POST", "/api/native/handoff", map[string]string{"id": msg.ID, "part": "raw", "mode": "invoice"}, nil); s != 400 {
		t.Errorf("message as invoice: %d", s)
	}
	// Off by default: no invoices.
	t.Setenv("PETREL_FILES_INVOICES", "")
	c2 := newClient(t)
	c2.PostForm("/signup", url.Values{"name": {"Bo"}, "email": {"bo@petrel.test"}, "password": {"a long enough password"}})
	if api(t, c2, "GET", "/api/native/handoff", nil, &picker); picker.Invoices || picker.Name == "" {
		t.Errorf("picker while off: %+v", picker)
	}
	if s := api(t, c2, "POST", "/api/native/handoff", map[string]string{"id": msg.ID, "part": part["R42.pdf"], "mode": "invoice"}, nil); s != 404 {
		t.Errorf("invoice while off: %d", s)
	}
}

// Fetching a message ahead of its reader leaves no trace; opening it does.
func TestPeek(t *testing.T) {
	t.Setenv("PETREL_ALLOW_PRIVATE_HOSTS", "true")
	ip, sp, u := mailServer(t)
	raw := "From: New Person <new@stranger.test>\r\nTo: ada@example.test\r\nSubject: Hello\r\nMessage-ID: <1@stranger.test>\r\n\r\nHi\r\n"
	if _, err := u.Append("INBOX", strings.NewReader(raw), &imap.AppendOptions{Time: time.Now()}); err != nil {
		t.Fatal(err)
	}
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	c.PostForm("/settings/mailboxes?/connect", url.Values{
		"email": {"ada@example.test"}, "name": {"Ada"}, "password": {"secret"}, "protocol": {"imap"},
		"host": {"127.0.0.1"}, "port": {strconv.Itoa(ip)}, "security": {"plain"},
		"smtpHost": {"127.0.0.1"}, "smtpPort": {strconv.Itoa(sp)}, "smtpSecurity": {"plain"},
	})
	var list app.ListResult
	if s := api(t, c, "GET", "/api/mail/messages?mailbox=inbox&account=all", nil, &list); s != 200 || len(list.Messages) != 1 {
		t.Fatalf("list: %d %+v", s, list)
	}
	id := list.Messages[0].ID
	uses := func() (n int) {
		_ = app.Current.DB.QueryRow(`SELECT COALESCE(SUM(uses), 0) FROM contacts WHERE email = 'new@stranger.test'`).Scan(&n)
		return
	}
	for range 4 { // more often than it takes to be known
		var m app.MessageView
		if s := api(t, c, "GET", "/api/mail/message?peek=true&id="+url.QueryEscape(id), nil, &m); s != 200 || m.Caution == nil || m.Caution.Kind != "first" || m.Seen {
			t.Fatalf("peek: %d %+v seen %v", s, m.Caution, m.Seen)
		}
	}
	if n := uses(); n != 0 {
		t.Errorf("peeking made the sender known: %d", n)
	}
	if s := api(t, c, "POST", "/api/mail/opened", map[string]any{"id": id}, nil); s != 200 {
		t.Errorf("opened: %d", s)
	}
	if n := uses(); n != 1 {
		t.Errorf("after opening: %d uses", n)
	}
	if s := api(t, c, "POST", "/api/mail/opened", map[string]any{"id": "999~x"}, nil); s == 200 {
		t.Error("opened a message of nobody's")
	}
}

// A browser that lost the answer asks again: the message goes once.
func TestSendOnce(t *testing.T) {
	t.Setenv("PETREL_ALLOW_PRIVATE_HOSTS", "true")
	ip, sp, _ := mailServer(t)
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	c.PostForm("/settings/mailboxes?/connect", url.Values{
		"email": {"ada@example.test"}, "name": {"Ada"}, "password": {"secret"}, "protocol": {"imap"},
		"host": {"127.0.0.1"}, "port": {strconv.Itoa(ip)}, "security": {"plain"},
		"smtpHost": {"127.0.0.1"}, "smtpPort": {strconv.Itoa(sp)}, "smtpSecurity": {"plain"},
	})
	var accounts []app.AccountView
	api(t, c, "GET", "/api/mail/accounts", nil, &accounts)
	send := func(key, to string) int {
		return api(t, c, "POST", "/api/mail/send", map[string]any{"accountId": accounts[0].ID, "to": to, "subject": "Once", "html": "<p>Hi</p>", "text": "Hi", "key": key}, nil)
	}
	arrived := func() int {
		var list app.ListResult
		api(t, c, "GET", "/api/mail/messages?mailbox=inbox&account=all", nil, &list)
		return list.Total
	}
	for range 3 {
		if s := send("k1", "ada@example.test"); s != 200 {
			t.Fatalf("send: %d", s)
		}
	}
	if n := arrived(); n != 1 {
		t.Errorf("sent three times with one key: %d arrived", n)
	}
	// One that failed may be tried again under its key.
	if s := send("k2", ""); s != 400 {
		t.Errorf("without a recipient: %d", s)
	}
	if s := send("k2", "ada@example.test"); s != 200 {
		t.Errorf("after a failure: %d", s)
	}
	// Still being sent: not now. Left behind by a server that stopped: yes.
	for age, want := range map[time.Duration]int{time.Second: 409, time.Hour: 200} {
		if _, err := app.Current.DB.Exec(`INSERT INTO sent_keys (user_id, key, at) VALUES (1, ?, ?)`, age.String(), time.Now().Add(-age).UnixMilli()); err != nil {
			t.Fatal(err)
		}
		if s := send(age.String(), "ada@example.test"); s != want {
			t.Errorf("begun %s ago: %d, want %d", age, s, want)
		}
	}
	if n := arrived(); n != 3 {
		t.Errorf("%d arrived, want 3", n)
	}
	// Without a key, as the apps send, each is its own.
	send("", "ada@example.test")
	send("", "ada@example.test")
	if n := arrived(); n != 5 {
		t.Errorf("without keys: %d arrived, want 5", n)
	}
}
