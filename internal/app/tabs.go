package app

import (
	"context"
	"encoding/json"
	"strings"
	"sync"

	"petrel/internal/mail"
)

// TabCounts are the unread messages in each inbox tab, of one mailbox or
// all of them, so new mail shows where it is. A tab that couldn't be
// counted is left out.
func (m *MailAccounts) TabCounts(ctx context.Context, userID int64, account string) (map[string]int, error) {
	out := map[string]int{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	var failed error
	for _, c := range []string{mail.CategoryPrimary, mail.CategoryNewsletters, mail.CategoryNotifications} {
		wg.Go(func() {
			page, err := m.Query(ctx, userID, ListQuery{Account: account, Mailbox: "inbox", Category: c, Unread: true, Limit: 1})
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failed = err
			} else if len(page.Errors) == 0 {
				out[c] = page.Total
			}
		})
	}
	wg.Wait()
	return out, failed
}

// maxSenderTabs is how many sorted senders a search asks for: servers limit
// how long a command can be.
const maxSenderTabs = 200

// senderTabs are the senders the user put in a tab of the inbox.
func (m *MailAccounts) senderTabs(ctx context.Context, userID int64) mail.SenderTabs {
	var p struct {
		Senders map[string]string `json:"senderTabs"`
	}
	if json.Unmarshal([]byte(m.Prefs(ctx, userID)), &p) != nil {
		return nil
	}
	out := mail.SenderTabs{}
	for email, tab := range p.Senders {
		c := mail.CategoryName(tab)
		if c == "" || !strings.Contains(strings.Trim(email, "@"), "@") || strings.ContainsAny(email, "\r\n\x00") || len(out) == maxSenderTabs {
			continue
		}
		out[strings.ToLower(email)] = c
	}
	return out
}
