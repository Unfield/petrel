package app

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strconv"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/mail"
)

// maxExport is how many messages one folder export holds.
const maxExport = 50000

// ExportBox writes a mailbox's messages to w as an mbox file, newest first,
// and returns how many it wrote. The mailbox's name comes first, for the
// file's name.
func (m *MailAccounts) ExportBox(ctx context.Context, userID, account int64, mailboxID string, w func(name string) io.Writer) (int, error) {
	mailboxID = localBox(account, mailboxID)
	p, _, err := m.Provider(ctx, userID, account)
	if err != nil {
		return 0, MailError(ctx, err)
	}
	rp, ok := p.(mail.RawProvider)
	if !ok {
		return 0, kit.Error(http.StatusBadRequest, tr(ctx, "e.unsupported"))
	}
	boxes, err := p.Mailboxes(ctx)
	if err != nil {
		return 0, MailError(ctx, err)
	}
	name := ""
	for _, b := range boxes {
		if b.ID == mailboxID {
			name = b.Name
		}
	}
	if name == "" {
		return 0, kit.NotFound()
	}
	out := w(name)
	n := 0
	for offset := 0; offset < maxExport; offset += 200 {
		page, err := p.Query(ctx, mail.Query{MailboxID: mailboxID, Offset: offset, Limit: 200})
		if err != nil {
			return n, err
		}
		for _, s := range page.Messages {
			r, err := rp.Raw(ctx, s.ID)
			if err != nil {
				continue // gone meanwhile
			}
			raw, err := io.ReadAll(io.LimitReader(r, mail.MaxImportMessage))
			r.Close()
			if err != nil {
				continue
			}
			if err := mail.WriteMbox(out, raw); err != nil {
				return n, err // the download was cancelled
			}
			n++
		}
		if len(page.Messages) < 200 {
			break
		}
	}
	return n, nil
}

// ImportResult is how an import went.
type ImportResult struct {
	Imported int `json:"imported"`
	Failed   int `json:"failed"`
}

// ImportBox puts the messages of an mbox or .eml file into a mailbox, as
// read unless Gmail's export says they weren't.
func (m *MailAccounts) ImportBox(ctx context.Context, userID, account int64, mailboxID string, r io.Reader, res *ImportResult) error {
	mailboxID = localBox(account, mailboxID)
	p, _, err := m.Provider(ctx, userID, account)
	if err != nil {
		return MailError(ctx, err)
	}
	im, ok := p.(mail.Importer)
	if !ok {
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.unsupported"))
	}
	defer func() {
		m.forgetBoxes(account)
		_ = m.Hub.Publish("user:"+strconv.FormatInt(userID, 10), Change{AccountID: account})
	}()
	return mail.SplitMbox(r, func(raw []byte) error {
		if raw == nil {
			res.Failed++
			return nil
		}
		head, _, _ := bytes.Cut(raw, []byte("\r\n\r\n"))
		seen := !bytes.Contains(gmailLabels(head), []byte("Unread"))
		if err := im.Import(ctx, mailboxID, raw, seen, mail.DateOf(raw)); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			res.Failed++
			return nil
		}
		res.Imported++
		return nil
	})
}

// gmailLabels is the X-Gmail-Labels header of a Takeout message.
func gmailLabels(head []byte) []byte {
	i := bytes.Index(head, []byte("\r\nX-Gmail-Labels:"))
	if i < 0 {
		return nil
	}
	v := head[i+len("\r\nX-Gmail-Labels:"):]
	if j := bytes.Index(v, []byte("\r\n")); j >= 0 {
		v = v[:j]
	}
	return v
}

// localBox is a mailbox's ID in its account, from the global one the web
// uses ("3~SU5CT1g") or the local one.
func localBox(account int64, id string) string {
	if a, local, ok := SplitID(id); ok && a == account {
		return local
	}
	return id
}
