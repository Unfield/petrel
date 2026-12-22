package main

import (
	"io"
	"log/slog"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Unfield/Tern/kit/kittest"

	"petrel/internal/app"
)

// TestSharedMailbox: Ada shares her mailbox with Bob, as Outlook's shared
// mailboxes. Bob reads it; he may send from it only once she lets him, then
// on her behalf; filters stay hers; he can leave it.
func TestSharedMailbox(t *testing.T) {
	t.Setenv("PETREL_ALLOW_PRIVATE_HOSTS", "true")
	t.Setenv("DATABASE_PATH", filepath.Join(t.TempDir(), "test.db"))
	server, err := newServer(slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	ip, sp, _ := mailServer(t)
	ada, bob := kittest.NewClient(t, server), kittest.NewClient(t, server)
	ada.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	bob.PostForm("/signup", url.Values{"name": {"Bob Builder"}, "email": {"bob@petrel.test"}, "password": {"a long enough password"}})
	ada.PostForm("/settings/mailboxes?/connect", url.Values{
		"email": {"ada@example.test"}, "name": {"Ada Lovelace"}, "password": {"secret"}, "protocol": {"imap"},
		"host": {"127.0.0.1"}, "port": {strconv.Itoa(ip)}, "security": {"plain"},
		"smtpHost": {"127.0.0.1"}, "smtpPort": {strconv.Itoa(sp)}, "smtpSecurity": {"plain"},
	})
	var accounts []app.AccountView
	api(t, ada, "GET", "/api/mail/accounts", nil, &accounts)
	if len(accounts) != 1 {
		t.Fatalf("ada's mailboxes: %+v", accounts)
	}
	acc := accounts[0].ID
	send := func(c *kittest.Client, subject string) int {
		return api(t, c, "POST", "/api/mail/send", map[string]any{"accountId": acc, "to": "ada@example.test", "subject": subject, "html": "<p>Hi</p>", "text": "Hi"}, nil)
	}
	if s := send(ada, "Before sharing"); s != 200 {
		t.Fatalf("ada sends: %d", s)
	}
	api(t, bob, "GET", "/api/mail/accounts", nil, &accounts)
	if len(accounts) != 0 {
		t.Fatalf("not shared yet, bob sees %+v", accounts)
	}
	if s := api(t, bob, "GET", "/api/mail/messages?account="+strconv.FormatInt(acc, 10)+"&mailbox=inbox", nil, nil); s == 200 {
		var l list
		api(t, bob, "GET", "/api/mail/messages?mailbox=inbox&q=Before", nil, &l)
		if len(l.Messages) != 0 {
			t.Fatalf("bob reads ada's mail unshared: %+v", l)
		}
	}

	var out struct{ Shares []app.Share }
	if s := api(t, ada, "POST", "/api/mail/shares", map[string]any{"account": acc, "email": "Bob <Bob@Petrel.test>", "send": "none"}, &out); s != 200 ||
		len(out.Shares) != 1 || out.Shares[0].Email != "bob@petrel.test" || out.Shares[0].Name != "Bob Builder" {
		t.Fatalf("share: %d %+v", s, out)
	}
	if s := api(t, ada, "POST", "/api/mail/shares", map[string]any{"account": acc, "email": "ada@petrel.test"}, nil); s != 400 {
		t.Errorf("sharing with herself: %d", s)
	}

	api(t, bob, "GET", "/api/mail/accounts", nil, &accounts)
	if len(accounts) != 1 || accounts[0].Shared == nil || accounts[0].Shared.Owner != "Ada" || accounts[0].Shared.Send != "none" || len(accounts[0].Identities) != 0 {
		t.Fatalf("bob's shared mailbox: %+v", accounts)
	}
	var l list
	api(t, bob, "GET", "/api/mail/messages?mailbox=inbox&q=Before", nil, &l)
	if len(l.Messages) != 1 {
		t.Fatalf("bob reads the shared inbox: %+v", l)
	}
	if s := send(bob, "No rights"); s != 403 {
		t.Errorf("bob sends without the right: %d", s)
	}
	for _, path := range []string{"/api/mail/rules?account=", "/api/mail/vacation?account=", "/api/mail/shares?account="} {
		if s := api(t, bob, "GET", path+strconv.FormatInt(acc, 10), nil, nil); s != 403 {
			t.Errorf("bob %s: %d", path, s)
		}
	}
	if s := api(t, bob, "POST", "/api/mail/shares", map[string]any{"account": acc, "email": "eve@petrel.test", "send": "as"}, nil); s != 403 {
		t.Errorf("bob shares it on: %d", s)
	}

	// On her behalf: From is the mailbox, Sender is Bob.
	api(t, ada, "POST", "/api/mail/shares", map[string]any{"account": acc, "email": "bob@petrel.test", "send": "behalf"}, nil)
	api(t, bob, "GET", "/api/mail/accounts", nil, &accounts)
	if len(accounts) != 1 || len(accounts[0].Identities) != 1 || accounts[0].Identities[0].Email != "ada@example.test" {
		t.Fatalf("bob's identity for the shared mailbox: %+v", accounts)
	}
	if s := send(bob, "On behalf"); s != 200 {
		t.Fatalf("bob sends on behalf: %d", s)
	}
	api(t, ada, "GET", "/api/mail/messages?mailbox=inbox&q=behalf", nil, &l)
	if len(l.Messages) != 1 {
		t.Fatalf("the message on behalf: %+v", l)
	}
	raw := ada.Get("/api/mail/raw?id=" + url.QueryEscape(l.Messages[0].ID))
	if !strings.Contains(raw.Body, "From: \"Ada Lovelace\" <ada@example.test>") || !strings.Contains(raw.Body, "Sender: \"Bob Builder\" <bob@petrel.test>") {
		t.Errorf("headers on behalf:\n%s", raw.Body[:min(len(raw.Body), 600)])
	}
	// Ada's own mail carries no Sender.
	api(t, ada, "GET", "/api/mail/messages?mailbox=inbox&q=Before", nil, &l)
	if raw := ada.Get("/api/mail/raw?id=" + url.QueryEscape(l.Messages[0].ID)); strings.Contains(raw.Body, "Sender:") {
		t.Errorf("ada's own mail has a Sender")
	}

	// Bob leaves; the mailbox is gone for him and from Ada's list.
	if s := api(t, bob, "POST", "/api/mail/shares", map[string]any{"account": acc, "remove": true}, nil); s != 200 {
		t.Fatalf("leave: %d", s)
	}
	api(t, bob, "GET", "/api/mail/accounts", nil, &accounts)
	api(t, ada, "GET", "/api/mail/shares?account="+strconv.FormatInt(acc, 10), nil, &out.Shares)
	if len(accounts) != 0 || len(out.Shares) != 0 {
		t.Fatalf("after leaving: bob %+v, shares %+v", accounts, out.Shares)
	}
}
