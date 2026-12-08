package mail

import (
	"context"
	"net"
	"testing"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

// noAppendUID is a server without UIDPLUS: APPEND doesn't say where the
// message went.
type noAppendUID struct{ imapserver.Session }

func (s noAppendUID) Append(mailbox string, r imap.LiteralReader, opts *imap.AppendOptions) (*imap.AppendData, error) {
	_, err := s.Session.Append(mailbox, r, opts)
	return nil, err
}

func draftServer(t *testing.T, uidplus bool) (Settings, Credentials, *imapmemserver.User) {
	t.Helper()
	mem := imapmemserver.New()
	u := imapmemserver.NewUser("ada@example.test", "secret")
	if err := u.Create("Drafts", nil); err != nil {
		t.Fatal(err)
	}
	mem.AddUser(u)
	caps := imap.CapSet{imap.CapIMAP4rev1: {}}
	if uidplus {
		caps[imap.CapIMAP4rev2] = struct{}{}
	}
	srv := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			if uidplus {
				return mem.NewSession(), nil, nil
			}
			return noAppendUID{mem.NewSession()}, nil, nil
		},
		Caps:         caps,
		InsecureAuth: true,
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	s := Settings{Protocol: IMAP, Username: "ada@example.test",
		Incoming: Server{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Security: Plain}}
	return s, Credentials{Username: "ada@example.test", Password: "secret"}, u
}

// Saving a draft again replaces it, so Drafts holds one copy, also where
// the server doesn't report the new message's UID.
func TestSaveDraftReplaces(t *testing.T) {
	for _, uidplus := range []bool{true, false} {
		ctx := context.Background()
		s, c, u := draftServer(t, uidplus)
		p, err := Open(s, c, Options{AllowPrivate: true})
		if err != nil {
			t.Fatal(err)
		}
		m := Outgoing{From: Address{Email: "ada@example.test"}, Subject: "Plan", Text: "one"}
		id := ""
		for _, text := range []string{"one", "two", "three"} {
			m.Text = text
			if id, err = p.SaveDraft(ctx, m, id); err != nil {
				t.Fatal(err)
			}
			if id == "" {
				t.Fatalf("uidplus=%v: no ID for the saved draft, so the next save can't replace it", uidplus)
			}
		}
		p.Close()
		st, err := u.Status("Drafts", &imap.StatusOptions{NumMessages: true})
		if err != nil {
			t.Fatal(err)
		}
		if *st.NumMessages != 1 {
			t.Fatalf("uidplus=%v: Drafts holds %d messages, want 1", uidplus, *st.NumMessages)
		}
	}
}
