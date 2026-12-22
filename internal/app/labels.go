package app

import (
	"context"

	"petrel/internal/mail"
)

// RenameLabel moves a label's keyword to another on every message that has
// it, in all the user's mailboxes, so a renamed label keeps its messages.
// It gives how many changed; a mailbox that fails is skipped, and its error
// is given once the rest are done.
func (m *MailAccounts) RenameLabel(ctx context.Context, userID int64, from, to string) (int, error) {
	accounts, err := m.List(ctx, userID)
	if err != nil {
		return 0, err
	}
	changed := 0
	var first error
	for _, a := range accounts {
		n, err := m.renameLabelIn(ctx, userID, a.ID, from, to)
		changed += n
		if err != nil && first == nil {
			first = err
		}
	}
	return changed, first
}

func (m *MailAccounts) renameLabelIn(ctx context.Context, userID, account int64, from, to string) (int, error) {
	p, _, err := m.Provider(ctx, userID, account)
	if err != nil {
		return 0, err
	}
	boxes, err := m.Boxes(ctx, userID, account, false)
	if err != nil {
		return 0, err
	}
	const page = 200
	var ids []string
	for _, b := range boxes {
		for off := 0; ; off += page {
			res, err := p.Query(ctx, mail.Query{MailboxID: b.ID, Keyword: from, Offset: off, Limit: page})
			if err != nil {
				return 0, err
			}
			for _, s := range res.Messages {
				ids = append(ids, s.ID)
			}
			if len(res.Messages) < page || off+page >= res.Total {
				break
			}
		}
	}
	if len(ids) == 0 {
		return 0, nil
	}
	for i := 0; i < len(ids); i += page {
		if err := p.SetKeywords(ctx, ids[i:min(i+page, len(ids))], []string{to}, []string{from}); err != nil {
			return 0, err
		}
	}
	return len(ids), nil
}
