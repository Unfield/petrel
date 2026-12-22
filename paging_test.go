package main

import (
	"bytes"
	"fmt"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
)

// TestDeepPages: pages of one folder fetch only themselves and still
// line up, newest first, none twice and none missing.
func TestDeepPages(t *testing.T) {
	t.Setenv("PETREL_ALLOW_PRIVATE_HOSTS", "true")
	ip, sp, u := mailServer(t)
	start := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	const n = 130
	for i := range n {
		d := start.Add(time.Duration(i) * time.Hour)
		raw := fmt.Sprintf("From: a@example.test\r\nTo: ada@example.test\r\nSubject: Message %03d\r\nDate: %s\r\nMessage-ID: <m%d@example.test>\r\n\r\nHello %d\r\n", i, d.Format(time.RFC1123Z), i, i)
		if _, err := u.Append("INBOX", lit{bytes.NewReader([]byte(raw)), int64(len(raw))}, &imap.AppendOptions{Time: d}); err != nil {
			t.Fatal(err)
		}
	}
	c := newClient(t)
	c.PostForm("/signup", url.Values{"name": {"Ada"}, "email": {"ada@petrel.test"}, "password": {"a long enough password"}})
	c.PostForm("/settings/mailboxes?/connect", url.Values{
		"email": {"ada@example.test"}, "name": {"Ada"}, "password": {"secret"}, "protocol": {"imap"},
		"host": {"127.0.0.1"}, "port": {strconv.Itoa(ip)}, "security": {"plain"},
		"smtpHost": {"127.0.0.1"}, "smtpPort": {strconv.Itoa(sp)}, "smtpSecurity": {"plain"},
	})
	seen := map[string]bool{}
	want := n - 1
	for offset := 0; offset < n+50; offset += 50 {
		var l list
		api(t, c, "GET", fmt.Sprintf("/api/mail/messages?mailbox=inbox&limit=50&offset=%d", offset), nil, &l)
		if l.Total != n {
			t.Fatalf("offset %d: total %d", offset, l.Total)
		}
		if exp := max(0, min(50, n-offset)); len(l.Messages) != exp {
			t.Fatalf("offset %d: %d messages, want %d", offset, len(l.Messages), exp)
		}
		for _, m := range l.Messages {
			if s := fmt.Sprintf("Message %03d", want); m.Subject != s {
				t.Fatalf("offset %d: got %q, want %q", offset, m.Subject, s)
			}
			if seen[m.Subject] {
				t.Fatalf("%q twice", m.Subject)
			}
			seen[m.Subject] = true
			want--
		}
	}
	if len(seen) != n {
		t.Fatalf("saw %d of %d", len(seen), n)
	}
}
