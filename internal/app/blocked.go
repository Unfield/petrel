package app

import (
	"context"
	"net/http"
	"strings"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/mail"
)

// BlockedSender is an address whose mail goes to the trash: a filter
// that Block wrote, or one like it (one From condition, then delete).
type BlockedSender struct {
	AccountID int64  `json:"accountId"`
	Account   string `json:"account"`
	Email     string `json:"email"`
}

func isBlock(r mail.Rule) (string, bool) {
	if !r.Enabled || len(r.If) != 1 || r.If[0].Field != "from" || r.If[0].Op != "contains" {
		return "", false
	}
	for _, a := range r.Then {
		if a.Type == "delete" {
			return strings.ToLower(strings.TrimSpace(r.If[0].Value)), true
		}
	}
	return "", false
}

// Blocked lists the senders blocked in each of the user's mailboxes that
// run filters; one that can't be reached is left out.
func (m *MailAccounts) Blocked(ctx context.Context, userID int64) ([]BlockedSender, error) {
	accounts, err := m.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := []BlockedSender{}
	for _, a := range accounts {
		f, err := m.Filters(ctx, userID, a.ID)
		if err != nil || !f.Supported {
			continue
		}
		for _, r := range f.Rules {
			if email, ok := isBlock(r); ok && email != "" {
				out = append(out, BlockedSender{AccountID: a.ID, Account: a.Email, Email: email})
			}
		}
	}
	return out, nil
}

// Unblock removes the block filters for an address in one mailbox; other
// filters stay as they are.
func (m *MailAccounts) Unblock(ctx context.Context, userID, accountID int64, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	f, err := m.Filters(ctx, userID, accountID)
	if err != nil {
		return err
	}
	kept := make([]mail.Rule, 0, len(f.Rules))
	for _, r := range f.Rules {
		if e, ok := isBlock(r); ok && e == email {
			continue
		}
		kept = append(kept, r)
	}
	if len(kept) == len(f.Rules) {
		return kit.NotFound()
	}
	if err := m.SaveFilters(ctx, userID, accountID, kept, f.Vacation); err != nil {
		return kit.Error(http.StatusBadGateway, err.Error())
	}
	return nil
}
