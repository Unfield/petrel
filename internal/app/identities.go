package app

import (
	"context"
	"database/sql"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/Unfield/Tern/kit"

	pmail "petrel/internal/mail"
)

// Identity is a name and address a mailbox sends as, with its signature.
// Whether the mail server accepts sending as an address is up to it: most
// allow their aliases and refuse the rest.
type Identity struct {
	ID        int64  `json:"id"`
	AccountID int64  `json:"accountId"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	ReplyTo   string `json:"replyTo"`
	Signature string `json:"signature"` // sanitized HTML
	// ReplyUse is what replies and forwards end with: "same" as a new
	// message, "none", or "own", which is ReplySignature.
	ReplyUse       string `json:"replyUse"`
	ReplySignature string `json:"replySignature"`
	Default        bool   `json:"default"`
}

const maxSignature = 256 << 10 // room for an embedded logo

// Identities returns the user's identities, defaults first, making the
// default of each mailbox that has none yet.
func (m *MailAccounts) Identities(ctx context.Context, userID int64) ([]Identity, error) {
	// Their own mailboxes, and those shared with them to send from.
	sendable := `SELECT a.id FROM mail_accounts a WHERE a.user_id = ? OR EXISTS (SELECT 1 FROM mailbox_shares s
		WHERE s.account_id = a.id AND s.send <> 'none' AND s.email = (SELECT email FROM tern_users WHERE id = ?))`
	if _, err := m.db.ExecContext(ctx, `INSERT INTO identities (user_id, account_id, name, email, is_default, created_at)
		SELECT ?, a.id, a.display_name, a.email, 1, ? FROM mail_accounts a
		WHERE a.id IN (`+sendable+`) AND NOT EXISTS (SELECT 1 FROM identities i WHERE i.account_id = a.id AND i.user_id = ? AND i.is_default = 1)`,
		userID, time.Now().UnixMilli(), userID, userID, userID); err != nil {
		return nil, err
	}
	rows, err := m.db.QueryContext(ctx, `SELECT id, account_id, name, email, reply_to, signature, reply_use, reply_signature, is_default FROM identities
		WHERE user_id = ? AND account_id IN (`+sendable+`)
		ORDER BY account_id, is_default DESC, id`, userID, userID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Identity{}
	for rows.Next() {
		var i Identity
		if err := rows.Scan(&i.ID, &i.AccountID, &i.Name, &i.Email, &i.ReplyTo, &i.Signature, &i.ReplyUse, &i.ReplySignature, &i.Default); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// Identity returns one of the user's identities.
func (m *MailAccounts) Identity(ctx context.Context, userID, id int64) (*Identity, error) {
	var i Identity
	err := m.db.QueryRowContext(ctx, `SELECT id, account_id, name, email, reply_to, signature, reply_use, reply_signature, is_default FROM identities WHERE id = ? AND user_id = ?`, id, userID).
		Scan(&i.ID, &i.AccountID, &i.Name, &i.Email, &i.ReplyTo, &i.Signature, &i.ReplyUse, &i.ReplySignature, &i.Default)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, kit.NotFound()
	}
	return &i, err
}

// SaveIdentity adds an identity to one of the user's mailboxes (ID 0) or
// changes one, checking its addresses and cleaning its signature.
func (m *MailAccounts) SaveIdentity(ctx context.Context, userID int64, in Identity) (*Identity, error) {
	if _, err := m.get(ctx, userID, in.AccountID); err != nil {
		return nil, err
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.ReplyTo = strings.TrimSpace(in.ReplyTo)
	if a, err := mail.ParseAddress(in.Email); err != nil || a.Address != in.Email {
		return nil, kit.FieldError("email", tr(ctx, "e.identityEmail"))
	}
	if in.ReplyTo != "" {
		if _, err := mail.ParseAddressList(in.ReplyTo); err != nil {
			return nil, kit.FieldError("replyTo", tr(ctx, "e.addresses", map[string]any{"field": "Reply-To"}))
		}
	}
	// Measured once cleaned: HTML pasted from a browser carries much that
	// the cleaning drops.
	in.Signature = pmail.CleanFragment(in.Signature)
	if len(in.Signature) > maxSignature {
		return nil, kit.FieldError("signature", tr(ctx, "e.signatureLong"))
	}
	in.ReplySignature = pmail.CleanFragment(in.ReplySignature)
	if len(in.ReplySignature) > maxSignature {
		return nil, kit.FieldError("replySignature", tr(ctx, "e.signatureLong"))
	}
	if in.ID == 0 {
		if in.ReplyUse == "" {
			in.ReplyUse = "same"
		}
		res, err := m.db.ExecContext(ctx, `INSERT INTO identities (user_id, account_id, name, email, reply_to, signature, reply_use, reply_signature, is_default, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, ?)`,
			userID, in.AccountID, in.Name, in.Email, in.ReplyTo, in.Signature, in.ReplyUse, in.ReplySignature, time.Now().UnixMilli())
		if err != nil {
			return nil, err
		}
		in.ID, _ = res.LastInsertId()
		return &in, nil
	}
	// A page of the version before says nothing of replies: they stay.
	res, err := m.db.ExecContext(ctx, `UPDATE identities SET name = ?, email = CASE WHEN is_default = 1 THEN email ELSE ? END, reply_to = ?, signature = ?,
		reply_signature = CASE WHEN ? = '' THEN reply_signature ELSE ? END, reply_use = CASE WHEN ? = '' THEN reply_use ELSE ? END WHERE id = ? AND user_id = ? AND account_id = ?`,
		in.Name, in.Email, in.ReplyTo, in.Signature, in.ReplyUse, in.ReplySignature, in.ReplyUse, in.ReplyUse, in.ID, userID, in.AccountID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, kit.NotFound()
	}
	return &in, nil
}

// DeleteIdentity removes an identity that isn't a mailbox's default.
func (m *MailAccounts) DeleteIdentity(ctx context.Context, userID, id int64) error {
	res, err := m.db.ExecContext(ctx, `DELETE FROM identities WHERE id = ? AND user_id = ? AND is_default = 0`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return kit.FormError(tr(ctx, "e.identityDefault"))
	}
	return nil
}

// Account returns one of the user's mailboxes.
func (m *MailAccounts) Account(ctx context.Context, userID, id int64) (*MailAccount, error) {
	list, err := m.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, a := range list {
		if a.ID == id {
			return &a, nil
		}
	}
	return nil, kit.NotFound()
}
