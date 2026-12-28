package mail

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
)

// A folder's own order is when mail came into it; the list goes by date.
func TestIMAPSort(t *testing.T) {
	s, c, u := testServer(t)
	base := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	add := func(day int, from, subject string, size int, attach bool) {
		at := base.AddDate(0, 0, day)
		typ, body := "text/plain", strings.Repeat("x", size)
		if attach {
			typ = "multipart/mixed; boundary=b"
			body = "--b\r\nContent-Type: text/plain\r\n\r\nHi\r\n--b\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment; filename=a.pdf\r\n\r\nx\r\n--b--\r\n"
		}
		raw := fmt.Sprintf("From: %s\r\nTo: ada@example.test\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <%d@t>\r\nMIME-Version: 1.0\r\nContent-Type: %s\r\n\r\n%s", from, subject, at.Format(time.RFC1123Z), day, typ, body)
		if _, err := u.Append("Archive", lit{bytes.NewReader([]byte(raw)), int64(len(raw))}, &imap.AppendOptions{Time: at}); err != nil {
			t.Fatal(err)
		}
	}
	add(5, "Zoe <a@x.test>", "Re: Alpha", 10, false)
	add(1, "anna <z@x.test>", "Delta", 9000, false)
	add(9, "Ben <m@x.test>", "Beta", 500, false)
	add(3, "Carl <c@x.test>", "Fwd: Gamma", 50, false)
	p := newIMAP(s, c, Options{AllowPrivate: true})
	ctx := context.Background()
	list := func(q Query) (subjects string, page Page) {
		t.Helper()
		q.MailboxID = encBox("Archive")
		if q.Limit == 0 {
			q.Limit = 50
		}
		page, err := p.Query(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, m := range page.Messages {
			out = append(out, m.Subject)
		}
		return strings.Join(out, ","), page
	}
	for order, want := range map[string]string{
		SortNewest:  "Beta,Re: Alpha,Fwd: Gamma,Delta",
		SortOldest:  "Delta,Fwd: Gamma,Re: Alpha,Beta",
		SortFrom:    "Delta,Beta,Fwd: Gamma,Re: Alpha",
		SortSubject: "Re: Alpha,Beta,Delta,Fwd: Gamma",
		SortSize:    "Delta,Beta,Fwd: Gamma,Re: Alpha",
	} {
		got, page := list(Query{Sort: order})
		if got != want {
			t.Errorf("%q: got %s, want %s", order, got, want)
		}
		back := slices.Clone(page.Messages)
		slices.Reverse(back)
		SortSummaries(back, order)
		if back[0].Subject != page.Messages[0].Subject {
			t.Errorf("%q: merging mailboxes gives another order", order)
		}
	}
	if got, page := list(Query{Offset: 1, Limit: 2}); got != "Re: Alpha,Fwd: Gamma" || page.Next != 3 || page.Total != 4 {
		t.Errorf("second page: %s next %d total %d", got, page.Next, page.Total)
	}
	// One that came later finds its place.
	add(4, "Dora <d@x.test>", "Late", 10, false)
	if got, _ := list(Query{}); got != "Beta,Re: Alpha,Late,Fwd: Gamma,Delta" {
		t.Errorf("after a new one: %s", got)
	}
	// Pages of mail with attachments are full, and go on where they stopped.
	for i := 20; i < 50; i++ {
		add(i, "Eve <e@x.test>", fmt.Sprintf("n%d", i), 10, i%10 == 0)
	}
	got, page := list(Query{HasAttachment: true, Limit: 2})
	if got != "n40,n30" || page.Next != 20 {
		t.Errorf("attachments: %s, next %d", got, page.Next)
	}
	if got, _ = list(Query{HasAttachment: true, Limit: 2, Offset: page.Next}); got != "n20" {
		t.Errorf("attachments, page 2: %s", got)
	}
}
