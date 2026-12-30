package mail

import (
	"bytes"
	"context"
	"io"
	"maps"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/emersion/go-smtp"
)

type lit struct {
	*bytes.Reader
	n int64
}

func (l lit) Size() int64 { return l.n }

// testServer runs IMAP and SMTP in memory, with SMTP delivering to INBOX.
func testServer(t *testing.T) (Settings, Credentials, *imapmemserver.User) {
	t.Helper()
	mem := imapmemserver.New()
	u := imapmemserver.NewUser("ada@example.test", "secret")
	for _, box := range []string{"INBOX", "Sent", "Archive", "Trash"} {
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
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })

	sln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ss := smtp.NewServer(deliverTo{u})
	ss.Domain, ss.AllowInsecureAuth = "localhost", true
	go ss.Serve(sln)
	t.Cleanup(func() { ss.Close() })

	port := func(l net.Listener) int { return l.Addr().(*net.TCPAddr).Port }
	s := Settings{Protocol: IMAP, Username: "ada@example.test",
		Incoming: Server{Host: "127.0.0.1", Port: port(ln), Security: Plain},
		SMTP:     Server{Host: "127.0.0.1", Port: port(sln), Security: Plain}}
	return s, Credentials{Username: "ada@example.test", Password: "secret"}, u
}

type deliverTo struct{ u *imapmemserver.User }

func (d deliverTo) NewSession(*smtp.Conn) (smtp.Session, error) { return &sess{u: d.u}, nil }

type sess struct{ u *imapmemserver.User }

func (s *sess) Mail(string, *smtp.MailOptions) error { return nil }
func (s *sess) Rcpt(string, *smtp.RcptOptions) error { return nil }
func (s *sess) Reset()                               {}
func (s *sess) Logout() error                        { return nil }
func (s *sess) Data(r io.Reader) error {
	b, _ := io.ReadAll(r)
	_, err := s.u.Append("INBOX", lit{bytes.NewReader(b), int64(len(b))}, &imap.AppendOptions{})
	return err
}

func appendRaw(t *testing.T, u *imapmemserver.User, box, raw string, flags ...imap.Flag) {
	t.Helper()
	b := []byte(strings.ReplaceAll(raw, "\n", "\r\n"))
	if _, err := u.Append(box, lit{bytes.NewReader(b), int64(len(b))}, &imap.AppendOptions{Flags: flags, Time: time.Now()}); err != nil {
		t.Fatal(err)
	}
}

func TestIMAP(t *testing.T) {
	ctx := context.Background()
	s, c, u := testServer(t)
	appendRaw(t, u, "INBOX", "From: Bob <bob@example.test>\nTo: ada@example.test\nSubject: Hello\nMessage-ID: <1@example.test>\nDate: Mon, 16 Nov 2026 10:00:00 +0000\n\nHi Ada, see https://example.com.\n")
	appendRaw(t, u, "INBOX", "From: Bob <bob@example.test>\nTo: ada@example.test\nSubject: Re: Hello\nMessage-ID: <2@example.test>\nIn-Reply-To: <1@example.test>\nReferences: <1@example.test>\nDate: Mon, 16 Nov 2026 11:00:00 +0000\nContent-Type: multipart/mixed; boundary=b\n\n--b\nContent-Type: text/html\n\n<p>Again <img src=\"https://tracker.example/x.gif\"><script>x()</script></p>\n--b\nContent-Type: application/pdf\nContent-Disposition: attachment; filename=a.pdf\n\n%PDF\n--b--\n", imap.FlagSeen)

	p, err := Open(s, c, Options{AllowPrivate: true})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	boxes, err := p.Mailboxes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	roles := map[string]string{}
	for _, b := range boxes {
		roles[b.Role] = b.ID
	}
	if roles[RoleInbox] == "" || roles[RoleSent] == "" || roles[RoleArchive] == "" || roles[RoleTrash] == "" {
		t.Fatalf("roles: %+v", boxes)
	}
	if boxes[0].Role != RoleInbox || boxes[0].Total != 2 || boxes[0].Unread != 1 {
		t.Errorf("inbox: %+v", boxes[0])
	}

	page, err := p.Query(ctx, Query{MailboxID: roles[RoleInbox], Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 || len(page.Messages) != 2 {
		t.Fatalf("query: %+v", page)
	}
	newest, oldest := page.Messages[0], page.Messages[1]
	if newest.Subject != "Re: Hello" || !newest.Seen || !newest.HasAttachment || newest.ThreadID != oldest.ThreadID {
		t.Errorf("newest: %+v", newest)
	}
	if oldest.Preview != "Hi Ada, see https://example.com." || oldest.From[0].Name != "Bob" {
		t.Errorf("oldest: %+v", oldest)
	}

	m, err := p.Get(ctx, newest.ID)
	if err != nil {
		t.Fatal(err)
	}
	body := Clean(m)
	if strings.Contains(body.HTML, "script") || !body.HasRemote || len(m.Attachments) != 1 || m.Attachments[0].Name != "a.pdf" {
		t.Errorf("message: %+v %+v", body, m.Attachments)
	}
	_, r, err := p.Attachment(ctx, newest.ID, m.Attachments[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := io.ReadAll(r); !strings.HasPrefix(string(b), "%PDF") {
		t.Errorf("attachment: %q", b)
	}

	// What a minus leaves out, and is:read.
	for search, want := range map[string]string{"hello -again": "Hello", "-from:bob": "", "-subject:re": "Hello", "is:read": "Re: Hello", "-from:nobody -is:read": "Hello"} {
		q := Query{MailboxID: roles[RoleInbox]}
		ParseSearch(search, time.Now()).Apply(&q)
		found, err := p.Query(ctx, q)
		got := []string{}
		for _, s := range found.Messages {
			got = append(got, s.Subject)
		}
		if err != nil || strings.Join(got, "|") != want {
			t.Errorf("%s: %q %v, want %q", search, got, err, want)
		}
	}

	yes := true
	if err := p.SetFlags(ctx, []string{oldest.ID}, &yes, &yes); err != nil {
		t.Fatal(err)
	}
	if page, _ := p.Query(ctx, Query{MailboxID: roles[RoleInbox], Unread: true}); page.Total != 0 {
		t.Errorf("unread after marking read: %d", page.Total)
	}
	if page, _ := p.Query(ctx, Query{Flagged: true}); page.Total != 1 {
		t.Errorf("starred: %d", page.Total)
	}

	moved, err := p.Move(ctx, []string{oldest.ID}, roles[RoleArchive])
	if err != nil {
		t.Fatal(err)
	}
	archived, _ := p.Query(ctx, Query{MailboxID: roles[RoleArchive]})
	if archived.Total != 1 || moved[oldest.ID] != archived.Messages[0].ID {
		t.Errorf("archive after move: %+v, new IDs %v", archived, moved)
	}
	// Moving back by the new ID (undo) works.
	if _, err := p.Move(ctx, []string{moved[oldest.ID]}, roles[RoleInbox]); err != nil {
		t.Fatal(err)
	}
	if page, _ := p.Query(ctx, Query{MailboxID: roles[RoleInbox]}); page.Total != 2 {
		t.Errorf("inbox after moving back: %d", page.Total)
	}
	again, _ := p.Query(ctx, Query{MailboxID: roles[RoleInbox], Search: "hello"})
	if _, err := p.Move(ctx, []string{again.Messages[len(again.Messages)-1].ID}, roles[RoleArchive]); err != nil {
		t.Fatal(err)
	}
	if page, _ := p.Query(ctx, Query{MailboxID: roles[RoleInbox], Search: "again"}); page.Total != 1 {
		t.Errorf("search: %d", page.Total)
	}

	err = p.Send(ctx, Outgoing{From: Address{Name: "Ada", Email: "ada@example.test"}, To: []Address{{Email: "ada@example.test"}},
		Subject: "Note to self", HTML: "<p>Hello <b>me</b></p>", InReplyTo: "<1@example.test>"})
	if err != nil {
		t.Fatal(err)
	}
	if page, _ := p.Query(ctx, Query{MailboxID: roles[RoleSent]}); page.Total != 1 || page.Messages[0].Subject != "Note to self" {
		t.Errorf("sent copy: %+v", page)
	}
	// The conversation, from the inbox, Archive and Sent; one copy of each.
	conv, err := p.(Threader).Thread(ctx, newest.ID)
	if err != nil {
		t.Fatal(err)
	}
	subjects := []string{}
	for _, s := range conv {
		subjects = append(subjects, s.Subject)
	}
	if strings.Join(subjects, "|") != "Hello|Re: Hello|Note to self" {
		t.Errorf("thread: %q", subjects)
	}
	inbox, _ := p.Query(ctx, Query{MailboxID: roles[RoleInbox], Search: "self"})
	if inbox.Total != 1 || inbox.Messages[0].Preview != "Hello me" {
		t.Fatalf("delivered: %+v", inbox)
	}
	if err := p.Destroy(ctx, []string{inbox.Messages[0].ID}); err != nil {
		t.Fatal(err)
	}
	if page, _ := p.Query(ctx, Query{MailboxID: roles[RoleInbox]}); page.Total != 1 {
		t.Errorf("after destroy: %d", page.Total)
	}

	// IDLE reports new mail.
	wctx, cancel := context.WithCancel(ctx)
	defer cancel()
	got := make(chan struct{}, 1)
	go p.(Watcher).Watch(wctx, func() { got <- struct{}{} })
	time.Sleep(300 * time.Millisecond)
	appendRaw(t, u, "INBOX", "From: carol@example.test\nSubject: New\n\nhi\n")
	select {
	case <-got:
	case <-time.After(5 * time.Second):
		t.Error("IDLE didn't report the new message")
	}
}

// A list reads only the start of each message. Some need more of it.
func TestListReadsLongStarts(t *testing.T) {
	s, c, u := testServer(t)
	to := strings.Repeat("\"A Participant With a Long Name\" <participant@a-long-domain.example.test>,\n ", 150) + "ada@example.test"
	appendRaw(t, u, "INBOX", "From: Bob <bob@example.test>\nTo: "+to+"\nSubject: Re: Many\nMessage-ID: <m2@example.test>\nReferences: <m1@example.test>\nList-Unsubscribe: <https://example.test/u>\nDate: Mon, 16 Nov 2026 11:00:00 +0000\n\nHello everyone.\n")
	appendRaw(t, u, "INBOX", "From: Shop <shop@example.test>\nTo: ada@example.test\nSubject: Styles\nMessage-ID: <s@example.test>\nDate: Mon, 16 Nov 2026 10:00:00 +0000\nContent-Type: text/html\n\n<html><head><style>"+strings.Repeat(".a{color:red}\n", 1500)+"</style></head><body><p>Our winter offers</p></body></html>\n")
	p, err := Open(s, c, Options{AllowPrivate: true})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	page, err := p.Query(context.Background(), Query{MailboxID: encBox("INBOX"), Limit: 10})
	if err != nil || len(page.Messages) != 2 {
		t.Fatalf("query: %+v %v", page, err)
	}
	many, styles := page.Messages[0], page.Messages[1]
	if many.Preview != "Hello everyone." || many.ThreadID != threadOf("<m2@example.test>", "", []string{"<m1@example.test>"}) || many.Category != "newsletters" {
		t.Errorf("many recipients: %q thread %q category %q", many.Preview, many.ThreadID, many.Category)
	}
	if styles.Preview != "Our winter offers" {
		t.Errorf("styles: %q", styles.Preview)
	}
}

func TestPreviewOfHTML(t *testing.T) {
	for in, want := range map[string]string{
		`<head><title>T</title><style>p{color:red}</style></head><p>Hi</p>`:                     "Hi",
		`<!--[if mso]><xml><o:PixelsPerInch>96</o:PixelsPerInch></xml><![endif]--><p>Offer</p>`: "Offer",
		`<style>a{}</style><header class="x">Top</header><p>Text</p><style>b{`:                  "Top Text",
		`<p>Text</p><img src="https://x.test/a`:                                                 "Text",
		`<p>Text</p><!-- cut`:                                                                   "Text",
		`<head><meta charset="utf-8"><p>No end of the head</p>`:                                 "No end of the head",
		`<p>I &lt;3 you &amp; all</p>`:                                                          "I <3 you & all",
	} {
		if got := preview("", in, 200); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}

func TestPrivateAddressesBlocked(t *testing.T) {
	s, c, _ := testServer(t)
	p, _ := Open(s, c, Options{})
	if _, err := p.Mailboxes(context.Background()); err == nil {
		t.Fatal("connected to a loopback address without AllowPrivate")
	}
}

// What came before it listened, or while it was cut off, is told too:
// otherwise an open page would never hear of it.
func TestWatchTellsWhatItMissed(t *testing.T) {
	s, c, u := testServer(t)
	p, err := Open(s, c, Options{AllowPrivate: true})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	told := make(chan struct{}, 10)
	go func() { _ = p.(Watcher).Watch(ctx, func() { told <- struct{}{} }) }()
	wait := func(what string) {
		t.Helper()
		select {
		case <-told:
		case <-time.After(5 * time.Second):
			t.Fatalf("not told of %s", what)
		}
	}
	wait("what came before it listened")
	// The test server says it is idling a moment before it listens, and drops
	// what comes in between (go-imap, handleIdle).
	time.Sleep(300 * time.Millisecond)
	appendRaw(t, u, "INBOX", "From: Bob <bob@example.test>\nSubject: New\nMessage-ID: <9@example.test>\n\nHi\n")
	wait("a new message")
}

// Every message is in one tab, and just one, also those of senders the user
// put elsewhere.
func TestTabsHoldEverything(t *testing.T) {
	s, cred, u := testServer(t)
	for _, m := range []string{
		"From: Mia <mia@a.test>\nSubject: person",
		"From: shop@a.test\nList-Unsubscribe: <https://a.test/u>\nSubject: list",
		"From: Weather Alerts <info@w.test>\nSubject: name",
		"From: Pay <info@notify.pay.test>\nSubject: domain",
		"From: noreply@bank.test\nSubject: bank",
		"From: =?utf-8?q?B=C3=BCro?= <news@b.test>\nList-Unsubscribe: <https://b.test/u>\nSubject: news",
		"From: more.news@b.test\nSubject: longer",
	} {
		appendRaw(t, u, "INBOX", m+"\nTo: ada@example.test\nDate: Mon, 02 Nov 2026 10:00:00 +0000\n\nHi")
	}
	p, err := Open(s, cred, Options{AllowPrivate: true})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	boxes, err := p.Mailboxes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	inbox := boxes[slices.IndexFunc(boxes, func(b Mailbox) bool { return b.Role == RoleInbox })].ID
	tabs := func(by SenderTabs) map[string]string {
		out := map[string]string{}
		for _, c := range []string{CategoryPrimary, CategoryNewsletters, CategoryNotifications} {
			page, err := p.Query(context.Background(), Query{MailboxID: inbox, Category: c, Tabs: by, Limit: 50})
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range page.Messages {
				if out[m.Subject] != "" {
					t.Errorf("%s is in %s and %s", m.Subject, out[m.Subject], c)
				}
				out[m.Subject] = c
			}
		}
		return out
	}
	P, L, N := CategoryPrimary, CategoryNewsletters, CategoryNotifications
	want := map[string]string{"person": P, "list": L, "name": N, "domain": N, "bank": N, "news": L, "longer": P}
	if got := tabs(nil); !maps.Equal(got, want) {
		t.Errorf("by headers: %v", got)
	}
	want = map[string]string{"person": N, "list": P, "name": N, "domain": N, "bank": P, "news": P, "longer": L}
	if got := tabs(SenderTabs{"mia@a.test": N, "shop@a.test": P, "noreply@bank.test": P, "news@b.test": P, "more.news@b.test": L}); !maps.Equal(got, want) {
		t.Errorf("sorted by hand: %v", got)
	}
}
