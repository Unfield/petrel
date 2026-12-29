package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/mail"
)

// Profile cards (keel design-office.md §23.6): for a keel mailbox, keel
// knows the other members of the mailbox's workspace, with job title,
// department, office, phones and manager (GET /v1/mail/people).

// PeopleInput asks for the card of address, seen from an account.
type PeopleInput struct {
	Account int64  `json:"account" validate:"required"`
	Address string `json:"address" validate:"required,email,max=320"`
}

// Person is a member on a card.
type Person struct {
	UserID string `json:"user_id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
}

// Card is a profile card. Found is false when keel has no card for the
// address (not a member, not a keel account): the client then shows only
// what the message says.
type Card struct {
	Found bool `json:"found"`
	// Saved: the address is in the user's address book.
	Saved bool `json:"saved"`
	// Contact is what the user wrote down about them.
	Contact       *Contact `json:"contact,omitempty"`
	Name          string   `json:"name,omitempty"`
	Email         string   `json:"email,omitempty"`
	Company       string   `json:"company,omitempty"`
	JobTitle      string   `json:"job_title,omitempty"`
	Department    string   `json:"department,omitempty"`
	Office        string   `json:"office,omitempty"`
	Phone         string   `json:"phone,omitempty"`
	Mobile        string   `json:"mobile,omitempty"`
	Manager       *Person  `json:"manager,omitempty"`
	DirectReports int      `json:"direct_reports,omitempty"`
}

// People returns the card of in.Address as seen from one of the user's
// keel accounts.
func (m *MailAccounts) People(ctx context.Context, userID int64, in PeopleInput) (Card, error) {
	s, err := m.get(ctx, userID, in.Account)
	if err != nil {
		return Card{}, err
	}
	if m.keel == nil || !isKeel(s.creds) {
		return Card{}, nil
	}
	creds := s.creds
	if err := m.keelCreds(ctx, s.owner, &creds); err != nil {
		return Card{}, err
	}
	opts := m.opts
	opts.Refresh = m.keelRefresher(s.owner)
	tok, err := mail.AccessToken(ctx, &creds, opts)
	if err != nil {
		return Card{}, err
	}
	q := url.Values{"mailbox": {s.Email}, "address": {strings.ToLower(strings.TrimSpace(in.Address))}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.keel.issuer+"/v1/mail/people?"+q.Encode(), nil)
	if err != nil {
		return Card{}, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	res, err := mail.HTTPClient(m.opts, 10*time.Second).Do(req)
	if err != nil {
		return Card{}, kit.Error(http.StatusBadGateway, tr(ctx, "e.people"))
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusForbidden:
		return Card{}, nil
	case res.StatusCode >= 300:
		return Card{}, kit.Error(http.StatusBadGateway, tr(ctx, "e.people"))
	}
	var c Card
	if err := json.Unmarshal(b, &c); err != nil {
		return Card{}, kit.Error(http.StatusBadGateway, tr(ctx, "e.people"))
	}
	c.Found = true
	return c, nil
}
