package app

import (
	"context"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/Unfield/Tern/kit"
)

// Shared mailboxes and delegates, as in Outlook: the owner of a mailbox
// shares it with other people on this Petrel by address. They see it under
// their own mailboxes and read and sort its mail through the owner's
// connection; with send rights they also send from it, as the mailbox or
// on the owner's behalf. Filters, the vacation reply and the mailbox's
// settings stay with the owner.

// Share is one person a mailbox is shared with.
type Share struct {
	Email string `json:"email"`
	Name  string `json:"name"` // once they have signed in
	Send  string `json:"send"` // none, as or behalf
}

// owns reports whether the mailbox is the user's own, not shared with them.
func (m *MailAccounts) owns(ctx context.Context, userID, id int64) error {
	s, err := m.get(ctx, userID, id)
	if err != nil {
		return err
	}
	if s.Shared != nil {
		return kit.Error(http.StatusForbidden, tr(ctx, "e.shareOwner"))
	}
	return nil
}

// Shares lists whom the user's mailbox is shared with.
func (m *MailAccounts) Shares(ctx context.Context, userID, id int64) ([]Share, error) {
	if err := m.owns(ctx, userID, id); err != nil {
		return nil, err
	}
	rows, err := m.db.QueryContext(ctx, `SELECT s.email, COALESCE(u.name, ''), s.send FROM mailbox_shares s
		LEFT JOIN tern_users u ON u.email = s.email WHERE s.account_id = ? ORDER BY s.created_at`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Share{}
	for rows.Next() {
		var sh Share
		if err := rows.Scan(&sh.Email, &sh.Name, &sh.Send); err != nil {
			return nil, err
		}
		out = append(out, sh)
	}
	return out, rows.Err()
}

// SaveShare shares the user's mailbox with an address, or changes what
// they may do.
func (m *MailAccounts) SaveShare(ctx context.Context, userID, id int64, email, send string) error {
	if err := m.owns(ctx, userID, id); err != nil {
		return err
	}
	a, err := mail.ParseAddress(strings.TrimSpace(email))
	if err != nil {
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.shareEmail"))
	}
	email = strings.ToLower(a.Address)
	var mine string
	_ = m.db.QueryRowContext(ctx, `SELECT email FROM tern_users WHERE id = ?`, userID).Scan(&mine)
	if strings.EqualFold(email, mine) {
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.shareSelf"))
	}
	switch send {
	case "none", "as", "behalf":
	default:
		return kit.Error(http.StatusBadRequest, "send must be none, as or behalf")
	}
	if _, err := m.db.ExecContext(ctx, `INSERT INTO mailbox_shares (account_id, email, send, created_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (account_id, email) DO UPDATE SET send = excluded.send`, id, email, send, time.Now().UnixMilli()); err != nil {
		return err
	}
	m.publishShare(ctx, id, email)
	return nil
}

// DropShare stops sharing the user's mailbox with an address. Someone it
// is shared with may also drop it from their own list.
func (m *MailAccounts) DropShare(ctx context.Context, userID, id int64, email string) error {
	s, err := m.get(ctx, userID, id)
	if err != nil {
		return err
	}
	if s.Shared != nil {
		// Leaving: only their own share.
		if err := m.db.QueryRowContext(ctx, `SELECT email FROM tern_users WHERE id = ?`, userID).Scan(&email); err != nil {
			return err
		}
		_, _ = m.db.ExecContext(ctx, `DELETE FROM identities WHERE account_id = ? AND user_id = ?`, id, userID)
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if _, err := m.db.ExecContext(ctx, `DELETE FROM mailbox_shares WHERE account_id = ? AND email = ?`, id, email); err != nil {
		return err
	}
	m.publishShare(ctx, id, email)
	return nil
}

// publishShare tells the person's open tabs their mailboxes changed.
func (m *MailAccounts) publishShare(ctx context.Context, id int64, email string) {
	var user int64
	if m.db.QueryRowContext(ctx, `SELECT id FROM tern_users WHERE email = ?`, email).Scan(&user) == nil {
		_ = m.Hub.Publish(userTopic(user), Change{AccountID: id})
	}
}

// usersOf returns the users who see a mailbox: its owner and those it is
// shared with, at least the one given.
func (m *MailAccounts) usersOf(ctx context.Context, id, fallback int64) []int64 {
	rows, err := m.db.QueryContext(ctx, `SELECT user_id FROM mail_accounts WHERE id = ?
		UNION SELECT u.id FROM mailbox_shares s JOIN tern_users u ON u.email = s.email WHERE s.account_id = ?`, id, id)
	if err != nil {
		return []int64{fallback}
	}
	defer rows.Close()
	out := []int64{}
	seen := false
	for rows.Next() {
		var u int64
		if rows.Scan(&u) == nil {
			out = append(out, u)
			seen = seen || u == fallback
		}
	}
	if !seen {
		out = append(out, fallback)
	}
	return out
}

func userTopic(user int64) string { return "user:" + strconv.FormatInt(user, 10) }
