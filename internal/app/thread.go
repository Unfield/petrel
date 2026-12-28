package app

import (
	"context"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/mail"
)

// Thread lists a message's whole conversation, whatever folder its messages
// are in: the list shows one folder, the reader also what was answered.
func (m *MailAccounts) Thread(ctx context.Context, userID int64, message string) ([]SummaryView, error) {
	account, id, ok := SplitID(message)
	if !ok {
		return nil, kit.NotFound()
	}
	p, _, err := m.Provider(ctx, userID, account)
	if err != nil {
		return nil, MailError(ctx, err)
	}
	out := []SummaryView{}
	th, ok := p.(mail.Threader)
	if !ok {
		return out, nil // POP3 has one folder
	}
	list, err := th.Thread(ctx, id)
	if err != nil {
		return nil, MailError(ctx, err)
	}
	boxes, err := m.Boxes(ctx, userID, account, false)
	if err != nil {
		return nil, MailError(ctx, err)
	}
	for _, s := range list {
		v := View(account, s, boxes)
		if v.MailboxRole == mail.RoleTrash || v.MailboxRole == mail.RoleJunk || v.MailboxRole == mail.RoleDrafts {
			continue
		}
		out = append(out, v)
	}
	return out, nil
}
