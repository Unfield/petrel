package app

import (
	"context"
	"sort"
	"strings"
	"time"

	"petrel/internal/mail"
)

// Subscription is a list one is on, as Gmail's "Manage subscriptions"
// shows it: who sends, how often, the latest message (to unsubscribe
// with) and every message of it in the inbox (to clear them out).
type Subscription struct {
	Name    string    `json:"name"`
	Email   string    `json:"email"`
	Count   int       `json:"count"`
	Unread  int       `json:"unread"`
	Latest  time.Time `json:"latest"`
	Subject string    `json:"subject"`
	Message string    `json:"message"`
	IDs     []string  `json:"ids"`
}

// subscriptionScan is how many of the inbox's newsletters are read to
// find the senders: a few months of a busy inbox.
const subscriptionScan = 400

// Subscriptions lists the senders of the newsletters in the inbox, those
// sending most first.
func (m *MailAccounts) Subscriptions(ctx context.Context, userID int64) ([]Subscription, error) {
	by := map[string]*Subscription{}
	for offset := 0; offset < subscriptionScan; offset += 100 {
		page, err := m.Query(ctx, userID, ListQuery{Account: "all", Mailbox: "inbox", Category: mail.CategoryNewsletters, byHeaders: true, Offset: offset, Limit: 100})
		if err != nil {
			return nil, err
		}
		for _, s := range page.Messages {
			if len(s.From) == 0 {
				continue
			}
			from := s.From[0]
			key := strings.ToLower(from.Email)
			sub := by[key]
			if sub == nil {
				sub = &Subscription{Name: from.Name, Email: from.Email}
				by[key] = sub
			}
			sub.Count++
			if !s.Seen {
				sub.Unread++
			}
			sub.IDs = append(sub.IDs, s.ID)
			if s.Date.After(sub.Latest) {
				sub.Latest, sub.Subject, sub.Message = s.Date, s.Subject, s.ID
				if from.Name != "" {
					sub.Name = from.Name
				}
			}
		}
		if len(page.Messages) < 100 || page.Total <= offset+100 {
			break
		}
	}
	out := make([]Subscription, 0, len(by))
	for _, s := range by {
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Latest.After(out[j].Latest)
	})
	return out, nil
}
