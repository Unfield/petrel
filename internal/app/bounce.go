package app

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/mail"
)

// Original finds the user's sent message a delivery report is about. Only
// what really is in Sent counts: anyone can write a report.
func (m *MailAccounts) Original(ctx context.Context, userID int64, message string) (string, error) {
	account, id, ok := SplitID(message)
	if !ok {
		return "", kit.NotFound()
	}
	p, _, err := m.Provider(ctx, userID, account)
	if err != nil {
		return "", MailError(ctx, err)
	}
	msg, err := p.Get(ctx, id)
	if err != nil {
		return "", MailError(ctx, err)
	}
	gone := kit.Error(http.StatusNotFound, tr(ctx, "e.noOriginal"))
	if msg.Bounce == nil {
		return "", gone
	}
	want := msg.Bounce.Original
	if want == "" {
		want = strings.Trim(msg.InReplyTo, "<> ")
	}
	if want == "" {
		return "", gone
	}
	box, err := m.RoleBox(ctx, userID, account, mail.RoleSent)
	if err != nil {
		return "", err
	}
	// Servers give up after five days or so.
	page, err := p.Query(ctx, mail.Query{MailboxID: box, Since: msg.Date.Add(-10 * 24 * time.Hour), Limit: 1000})
	if err != nil {
		return "", MailError(ctx, err)
	}
	for _, s := range page.Messages {
		if strings.EqualFold(strings.Trim(s.MessageID, "<> "), want) {
			return GlobalID(account, s.ID), nil
		}
	}
	return "", gone
}
