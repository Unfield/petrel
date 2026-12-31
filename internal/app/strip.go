package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/mail"
)

// Stripped is a message without some of its attachments: the copy that took
// its place, and where the original is now, in the trash.
type Stripped struct {
	ID       string `json:"id"`
	Original string `json:"original"`
}

// StripAttachments takes files out of a message, as Outlook's "Remove
// attachment". A stored message can't be changed: a copy without them takes
// its place, and the original goes to the trash.
func (m *MailAccounts) StripAttachments(ctx context.Context, userID int64, message string, files []string) (*Stripped, error) {
	account, id, ok := SplitID(message)
	if !ok {
		return nil, kit.NotFound()
	}
	p, _, err := m.Provider(ctx, userID, account)
	if err != nil {
		return nil, MailError(ctx, err)
	}
	rp, readable := p.(mail.RawProvider)
	cp, copies := p.(mail.Copier)
	if !readable || !copies {
		return nil, MailError(ctx, mail.ErrUnsupported)
	}
	trash, err := m.RoleBox(ctx, userID, account, mail.RoleTrash)
	if err != nil {
		return nil, MailError(ctx, err)
	}
	msg, err := p.Get(ctx, id)
	if err != nil {
		return nil, MailError(ctx, err)
	}
	if msg.MailboxID == trash {
		return nil, MailError(ctx, mail.ErrUnsupported) // the original has nowhere to go
	}
	want := slices.DeleteFunc(slices.Clone(msg.Attachments), func(a mail.Attachment) bool { return !slices.Contains(files, a.ID) })
	if len(want) == 0 || len(want) != len(files) {
		return nil, kit.Error(http.StatusBadRequest, tr(ctx, "e.cantStrip"))
	}
	r, err := rp.Raw(ctx, id)
	if err != nil {
		return nil, MailError(ctx, err)
	}
	defer r.Close()
	raw, err := io.ReadAll(io.LimitReader(r, mail.MaxImportMessage+1))
	if err != nil {
		return nil, MailError(ctx, err)
	}
	if len(raw) > mail.MaxImportMessage || msg.PGP {
		return nil, kit.Error(http.StatusBadRequest, tr(ctx, "e.cantStrip"))
	}
	less, err := mail.Strip(raw, msg.Attachments, want)
	if errors.Is(err, mail.ErrCantStrip) {
		return nil, kit.Error(http.StatusBadRequest, tr(ctx, "e.cantStrip"))
	}
	if err != nil {
		return nil, MailError(ctx, err)
	}
	// From here on it is finished, also if the page is closed meanwhile.
	ctx = context.WithoutCancel(ctx)
	now, err := cp.CopyAs(ctx, id, less)
	if err != nil {
		return nil, MailError(ctx, err)
	}
	moved, err := p.Move(ctx, []string{id}, trash)
	if err != nil {
		_ = p.Destroy(ctx, []string{now}) // not twice
		return nil, MailError(ctx, err)
	}
	m.changed(userID, account)
	old := id
	if moved[id] != "" {
		old = moved[id]
	}
	return &Stripped{ID: GlobalID(account, now), Original: GlobalID(account, old)}, nil
}
