package app

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/mail"
)

// MaxSweeps is how many standing sweeps a user can have.
const MaxSweeps = 200

// Sweep goes on clearing one sender's mail out of a mailbox's inbox.
type Sweep struct {
	AccountID int64  `json:"accountId" validate:"required"`
	Account   string `json:"account"`
	Email     string `json:"email" validate:"required,email,max=254"`
	Name      string `json:"name" validate:"max=200"`
	// Keep is "newest", all but the newest message goes, or "old", what is
	// older than Days goes.
	Keep string `json:"keep" validate:"required,oneof=newest old"`
	Days int    `json:"days" validate:"min=0,max=3650"`
	// Action is "trash" or "archive".
	Action string `json:"action" validate:"required,oneof=trash archive"`
}

func (s Sweep) role() string {
	if s.Action == "archive" {
		return mail.RoleArchive
	}
	return mail.RoleTrash
}

// Sweeps lists the user's standing sweeps, by sender.
func (m *MailAccounts) Sweeps(ctx context.Context, userID int64) ([]Sweep, error) {
	rows, err := m.db.QueryContext(ctx, `SELECT s.account_id, a.email, s.email, s.name, s.keep, s.days, s.action
		FROM sweeps s JOIN mail_accounts a ON a.id = s.account_id AND a.user_id = s.user_id WHERE s.user_id = ? ORDER BY s.email, s.account_id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Sweep{}
	for rows.Next() {
		var s Sweep
		if err := rows.Scan(&s.AccountID, &s.Account, &s.Email, &s.Name, &s.Keep, &s.Days, &s.Action); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// SetSweep starts a standing sweep, in place of the sender's last one.
func (m *MailAccounts) SetSweep(ctx *kit.Ctx, userID int64, s Sweep) error {
	if s.Keep == "newest" {
		s.Days = 0
	} else if s.Days < 1 {
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.sweepDays"))
	}
	// The mailbox is the user's, and has somewhere to put the mail.
	if _, err := m.RoleBox(ctx, userID, s.AccountID, s.role()); err != nil {
		return err
	}
	var n int
	if err := m.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sweeps WHERE user_id = ?`, userID).Scan(&n); err != nil {
		return err
	}
	if n >= MaxSweeps {
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.sweepMany"))
	}
	_, err := m.db.ExecContext(ctx, `INSERT INTO sweeps (user_id, account_id, email, name, keep, days, action, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id, account_id, email) DO UPDATE SET name = excluded.name, keep = excluded.keep, days = excluded.days, action = excluded.action`,
		userID, s.AccountID, strings.ToLower(s.Email), s.Name, s.Keep, s.Days, s.Action, time.Now().UnixMilli())
	return err
}

// DropSweep ends a standing sweep.
func (m *MailAccounts) DropSweep(ctx context.Context, userID, account int64, email string) error {
	_, err := m.db.ExecContext(ctx, `DELETE FROM sweeps WHERE user_id = ? AND account_id = ? AND email = ?`, userID, account, strings.ToLower(email))
	return err
}

// RunSweeps runs every few minutes: does what the standing sweeps say.
func (m *MailAccounts) RunSweeps(ctx context.Context) error {
	rows, err := m.db.QueryContext(ctx, `SELECT DISTINCT user_id FROM sweeps`)
	if err != nil {
		return err
	}
	var users []int64
	for rows.Next() {
		var u int64
		if rows.Scan(&u) == nil {
			users = append(users, u)
		}
	}
	rows.Close()
	for _, u := range users {
		list, err := m.Sweeps(ctx, u)
		if err != nil {
			return err
		}
		down := map[int64]bool{} // not asked again for each sender
		for _, s := range list {
			if down[s.AccountID] {
				continue
			}
			n, err := m.runSweep(ctx, u, s)
			if err != nil {
				if !errors.Is(err, ErrNoAccount) {
					m.logger.Warn("mail: sweeping a sender's mail", "account", s.AccountID, "err", err)
				}
				down[s.AccountID] = true
				continue
			}
			if n > 0 {
				m.forgetBoxes(s.AccountID)
				_ = m.Hub.Publish("user:"+strconv.FormatInt(u, 10), Change{AccountID: s.AccountID})
			}
		}
	}
	return nil
}

func (m *MailAccounts) runSweep(ctx context.Context, userID int64, s Sweep) (int, error) {
	p, _, err := m.Provider(ctx, userID, s.AccountID)
	if err != nil {
		return 0, err
	}
	inbox, err := m.RoleBox(ctx, userID, s.AccountID, mail.RoleInbox)
	if err != nil {
		return 0, err
	}
	to, err := m.RoleBox(ctx, userID, s.AccountID, s.role())
	if err != nil {
		return 0, err
	}
	q := mail.Query{MailboxID: inbox, From: []string{s.Email}, Limit: 500}
	now := time.Now()
	if s.Keep == "old" {
		// A day of leeway for time zones; swept looks at the time itself.
		q.Before = now.AddDate(0, 0, 1-s.Days)
	}
	page, err := p.Query(ctx, q)
	if err != nil {
		return 0, err
	}
	ids := swept(s, page.Messages, now)
	if len(ids) == 0 {
		return 0, nil
	}
	_, err = p.Move(ctx, ids, to)
	return len(ids), err
}

// swept picks what a sweep takes of an inbox's messages: only the sender's
// own, by the whole address, and nothing starred or pinned.
func swept(s Sweep, list []mail.Summary, now time.Time) []string {
	var theirs []mail.Summary
	for _, x := range list {
		if len(x.From) > 0 && strings.EqualFold(x.From[0].Email, s.Email) && !x.Date.IsZero() {
			theirs = append(theirs, x)
		}
	}
	sort.SliceStable(theirs, func(i, j int) bool { return theirs[i].Date.After(theirs[j].Date) })
	if s.Keep == "newest" && len(theirs) > 0 {
		theirs = theirs[1:]
	}
	var ids []string
	for _, x := range theirs {
		if x.Flagged || x.Pinned || s.Keep == "old" && !x.Date.Before(now.AddDate(0, 0, -s.Days)) {
			continue
		}
		ids = append(ids, x.ID)
	}
	return ids
}
