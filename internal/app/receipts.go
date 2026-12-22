package app

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/mail"
)

// ReceiptView is a read receipt the sender asked for and nobody has
// answered yet: Petrel asks the reader once, as Outlook does.
type ReceiptView struct {
	To string `json:"to"`
}

// receiptPending says whether to ask about a message's read receipt: it
// asks for one, isn't the user's own, and wasn't answered or ignored.
func (m *MailAccounts) receiptPending(ctx context.Context, userID, account int64, msg *mail.Message, me []string, role string) *ReceiptView {
	if msg.ReceiptTo == "" || role == "sent" || role == "drafts" || role == "junk" || role == "trash" {
		return nil
	}
	for _, a := range append(append([]mail.Address{}, msg.From...), mail.Address{Email: msg.ReceiptTo}) {
		for _, e := range me {
			if strings.EqualFold(a.Email, e) {
				return nil
			}
		}
	}
	var n int
	_ = m.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM read_receipts WHERE user_id = ? AND account_id = ? AND message_id = ?`, userID, account, receiptKey(msg)).Scan(&n)
	if n > 0 {
		return nil
	}
	return &ReceiptView{To: msg.ReceiptTo}
}

// AnswerReceipt sends the read receipt a message asks for, or ignores it;
// either way Petrel doesn't ask again.
func (m *MailAccounts) AnswerReceipt(ctx *kit.Ctx, userID int64, message string, send bool) error {
	account, id, ok := SplitID(message)
	if !ok {
		return kit.NotFound()
	}
	p, acc, err := m.Provider(ctx, userID, account)
	if err != nil {
		return MailError(ctx, err)
	}
	msg, err := p.Get(ctx, id)
	if err != nil {
		return MailError(ctx, err)
	}
	if msg.ReceiptTo == "" {
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.noReceipt"))
	}
	if send {
		// From whichever of my addresses it was sent to.
		me, name := acc.Email, acc.DisplayName
		if ids, err := m.Identities(ctx, userID); err == nil {
			for _, to := range append(append([]mail.Address{}, msg.To...), msg.Cc...) {
				for _, i := range ids {
					if i.AccountID == account && strings.EqualFold(i.Email, to.Email) {
						me, name = i.Email, i.Name
					}
				}
			}
		}
		read := time.Now().Format("02.01.2006 15:04")
		out := mail.Outgoing{
			From:      mail.Address{Name: name, Email: me},
			To:        []mail.Address{{Email: msg.ReceiptTo}},
			Subject:   tr(ctx, "rcpt.subject", map[string]any{"subject": msg.Subject}),
			Text:      tr(ctx, "rcpt.text", map[string]any{"subject": msg.Subject, "sent": msg.Date.Format("02.01.2006 15:04"), "read": read}),
			InReplyTo: msg.MessageID,
			Displayed: msg.MessageID,
			Headers:   map[string]string{"Auto-Submitted": "auto-replied"},
		}
		if err := p.Send(ctx, out); err != nil {
			return MailError(ctx, err)
		}
	}
	sent := 0
	if send {
		sent = 1
	}
	_, err = m.db.ExecContext(ctx, `INSERT OR REPLACE INTO read_receipts (user_id, account_id, message_id, sent, created_at) VALUES (?, ?, ?, ?, ?)`,
		userID, account, receiptKey(msg), sent, time.Now().UnixMilli())
	return err
}

// receiptKey is what Petrel remembers an answered receipt by: the
// Message-ID, or the message's own ID when it has none.
func receiptKey(msg *mail.Message) string {
	if msg.MessageID != "" {
		return msg.MessageID
	}
	return "id:" + msg.ID
}

// ReceiptHeaders asks for a read receipt to the sender's address.
func ReceiptHeaders(from string) map[string]string {
	return map[string]string{"Disposition-Notification-To": "<" + from + ">"}
}
