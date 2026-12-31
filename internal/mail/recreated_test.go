package mail

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
)

type rawLit struct{ *bytes.Reader }

// A folder deleted and made again numbers its messages from the start: an ID
// from before is no longer anyone's, and least of all the new message's.
func TestRecreatedFolder(t *testing.T) {
	ctx := context.Background()
	s, c, u := draftServer(t, true)
	put := func(subject string) {
		t.Helper()
		raw := []byte("From: ada@example.test\r\nSubject: " + subject + "\r\n\r\nHi\r\n")
		if _, err := u.Append("Drafts", rawLit{bytes.NewReader(raw)}, &imap.AppendOptions{Time: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	open := func() Provider {
		t.Helper()
		p, err := Open(s, c, Options{AllowPrivate: true})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { p.Close() })
		return p
	}
	list := func(p Provider) []Summary {
		t.Helper()
		boxes, err := p.Mailboxes(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range boxes {
			if b.Name == "Drafts" {
				got, err := p.Query(ctx, Query{MailboxID: b.ID, Limit: 10})
				if err != nil {
					t.Fatal(err)
				}
				return got.Messages
			}
		}
		t.Fatal("no Drafts")
		return nil
	}
	put("Old")
	p := open()
	old := list(p)[0].ID
	p.Close()
	if err := u.Delete("Drafts"); err != nil {
		t.Fatal(err)
	}
	if err := u.Create("Drafts", nil); err != nil {
		t.Fatal(err)
	}
	put("New")
	p = open()
	yes := true
	_ = p.SetFlags(ctx, []string{old}, &yes, &yes)
	if got := list(p); len(got) != 1 || got[0].ID == old || got[0].Seen || got[0].Flagged {
		t.Errorf("flags: %+v", got)
	}
	if _, err := p.SaveDraft(ctx, Outgoing{From: Address{Email: "ada@example.test"}, Subject: "Saved", Text: "x"}, old); err != nil {
		t.Fatal(err)
	}
	if got := list(p); len(got) != 2 {
		t.Errorf("saved over another message: %+v", got)
	}
	if err := u.Create("Elsewhere", nil); err != nil {
		t.Fatal(err)
	}
	boxes, _ := p.Mailboxes(ctx)
	for _, b := range boxes {
		if b.Name == "Elsewhere" {
			if _, err := p.Move(ctx, []string{old}, b.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	if got := list(p); len(got) != 2 {
		t.Errorf("another message moved: %+v", got)
	}
	_ = p.Destroy(ctx, []string{old})
	if got := list(p); len(got) != 2 {
		t.Errorf("another message deleted: %+v", got)
	}
}
