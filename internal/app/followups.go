package app

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"petrel/internal/mail"
)

// MaxFollowUpDays is the longest "remind me if there's no reply" wait.
const MaxFollowUpDays = 30

// FollowUp is a sent message waiting for a reply.
type FollowUp struct {
	ID         int64     `json:"id"`
	AccountID  int64     `json:"accountId"`
	Subject    string    `json:"subject"`
	Recipients string    `json:"recipients"`
	SentAt     time.Time `json:"sentAt"`
	DueAt      time.Time `json:"dueAt"`
	// Due: the time came and nobody answered.
	Due bool `json:"due"`
	// SentID is the global ID of the sent copy, once found, to open it.
	SentID string `json:"sentId,omitempty"`
}

func recipientsOf(m mail.Outgoing) string {
	var names []string
	for _, a := range append(append([]mail.Address{}, m.To...), m.Cc...) {
		if a.Name != "" {
			names = append(names, a.Name)
		} else {
			names = append(names, a.Email)
		}
	}
	return clip(strings.Join(names, ", "), 500)
}

// PrepareFollowUp gives a message its own Message-ID, so a follow-up can
// find replies to it.
func PrepareFollowUp(m *mail.Outgoing) {
	if m.MessageID == "" {
		_, domain, _ := strings.Cut(m.From.Email, "@")
		m.MessageID = mail.NewMessageID(domain)
	}
}

// AddFollowUp remembers to look for a reply to m, sent (or to be sent) at
// sentAt, after days.
func (m *MailAccounts) AddFollowUp(ctx context.Context, userID, account int64, msg mail.Outgoing, sentAt time.Time, days int) error {
	if days <= 0 || msg.MessageID == "" {
		return nil
	}
	if days > MaxFollowUpDays {
		days = MaxFollowUpDays
	}
	_, err := m.db.ExecContext(ctx, `INSERT INTO follow_ups (user_id, account_id, message_id, subject, recipients, sent_at, due_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		userID, account, strings.Trim(msg.MessageID, "<> "), clip(msg.Subject, 500), recipientsOf(msg), sentAt.UnixMilli(), sentAt.Add(time.Duration(days)*24*time.Hour).UnixMilli(), time.Now().UnixMilli())
	return err
}

// DropFollowUp forgets the follow-up of a message, by Message-ID (a
// scheduled message that was cancelled).
func (m *MailAccounts) DropFollowUp(ctx context.Context, userID int64, messageID string) {
	_, _ = m.db.ExecContext(ctx, `DELETE FROM follow_ups WHERE user_id = ? AND message_id = ?`, userID, strings.Trim(messageID, "<> "))
}

// FollowUps lists the user's follow-ups: due ones first, then by when.
func (m *MailAccounts) FollowUps(ctx context.Context, userID int64) ([]FollowUp, error) {
	rows, err := m.db.QueryContext(ctx, `SELECT id, account_id, subject, recipients, sent_at, due_at, due, sent_id FROM follow_ups
		WHERE user_id = ? ORDER BY due DESC, due_at`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FollowUp{}
	for rows.Next() {
		var f FollowUp
		var sent, due int64
		var sentID string
		if err := rows.Scan(&f.ID, &f.AccountID, &f.Subject, &f.Recipients, &sent, &due, &f.Due, &sentID); err != nil {
			return nil, err
		}
		f.SentAt, f.DueAt = time.UnixMilli(sent), time.UnixMilli(due)
		if sentID != "" {
			f.SentID = GlobalID(f.AccountID, sentID)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// DismissFollowUp ends a follow-up: done, or no longer wanted.
func (m *MailAccounts) DismissFollowUp(ctx context.Context, userID, id int64) error {
	_, err := m.db.ExecContext(ctx, `DELETE FROM follow_ups WHERE user_id = ? AND id = ?`, userID, id)
	return err
}

func bareSubject(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	for {
		t := strings.TrimSpace(s)
		for _, p := range []string{"re:", "aw:", "fwd:", "fw:", "wg:", "antw:", "sv:"} {
			t = strings.TrimSpace(strings.TrimPrefix(t, p))
		}
		if t == s {
			return s
		}
		s = t
	}
}

// replied looks for an answer to a follow-up's message: in its thread, or
// with its subject from someone it went to, in the inbox or the archive,
// since it was sent. sentID is the sent copy's ID, when found.
func (m *MailAccounts) replied(ctx context.Context, userID, account int64, messageID, subject string, sentAt time.Time) (bool, string, error) {
	p, acc, err := m.Provider(ctx, userID, account)
	if err != nil {
		return false, "", err
	}
	since := sentAt.Add(-time.Hour)
	mine := map[string]bool{strings.ToLower(acc.Email): true}
	// The sent copy gives the thread and the recipients.
	var thread, sentID string
	to := map[string]bool{}
	if box, err := m.RoleBox(ctx, userID, account, mail.RoleSent); err == nil {
		page, err := p.Query(ctx, mail.Query{MailboxID: box, Since: since, Limit: 200})
		if err != nil {
			return false, "", err
		}
		for _, s := range page.Messages {
			if strings.EqualFold(strings.Trim(s.MessageID, "<> "), messageID) {
				thread, sentID = s.ThreadID, s.ID
				for _, a := range append(append([]mail.Address{}, s.To...), s.Cc...) {
					to[strings.ToLower(a.Email)] = true
				}
				for _, a := range s.From {
					mine[strings.ToLower(a.Email)] = true
				}
				break
			}
		}
	}
	bare := bareSubject(subject)
	for _, role := range []string{mail.RoleInbox, mail.RoleArchive} {
		box, err := m.RoleBox(ctx, userID, account, role)
		if err != nil {
			continue
		}
		page, err := p.Query(ctx, mail.Query{MailboxID: box, Since: since, Limit: 500})
		if err != nil {
			return false, sentID, err
		}
		for _, s := range page.Messages {
			if len(s.From) == 0 || mine[strings.ToLower(s.From[0].Email)] || s.Date.Before(sentAt.Add(-time.Minute)) {
				continue
			}
			sameThread := thread != "" && s.ThreadID == thread
			sameTalk := bare != "" && bareSubject(s.Subject) == bare && (len(to) == 0 || to[strings.ToLower(s.From[0].Email)])
			if sameThread || sameTalk {
				return true, sentID, nil
			}
		}
	}
	return false, sentID, nil
}

// CheckFollowUps runs every few minutes: a follow-up whose time came is
// dropped when someone replied, and else shown as due.
func (m *MailAccounts) CheckFollowUps(ctx context.Context) error {
	return m.CheckFollowUpsAt(ctx, time.Now())
}

// CheckFollowUpsAt checks as if it were now (tests).
func (m *MailAccounts) CheckFollowUpsAt(ctx context.Context, now time.Time) error {
	rows, err := m.db.QueryContext(ctx, `SELECT id, user_id, account_id, message_id, subject, sent_at FROM follow_ups WHERE due = 0 AND due_at <= ? LIMIT 100`, now.UnixMilli())
	if err != nil {
		return err
	}
	type row struct {
		id, user, account, sent int64
		msg, subject            string
	}
	var list []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.user, &r.account, &r.msg, &r.subject, &r.sent); err == nil {
			list = append(list, r)
		}
	}
	rows.Close()
	for _, r := range list {
		yes, sentID, err := m.replied(ctx, r.user, r.account, r.msg, r.subject, time.UnixMilli(r.sent))
		switch {
		case errors.Is(err, ErrNoAccount):
			_, _ = m.db.ExecContext(ctx, `DELETE FROM follow_ups WHERE id = ?`, r.id)
			continue
		case err != nil:
			m.logger.Warn("mail: checking a follow-up", "account", r.account, "err", err)
			continue // next time
		case yes:
			_, _ = m.db.ExecContext(ctx, `DELETE FROM follow_ups WHERE id = ?`, r.id)
		default:
			_, _ = m.db.ExecContext(ctx, `UPDATE follow_ups SET due = 1, sent_id = ? WHERE id = ?`, sentID, r.id)
			if m.OnFollowUpDue != nil {
				f := FollowUp{ID: r.id, AccountID: r.account, Subject: r.subject, Due: true}
				_ = m.db.QueryRowContext(ctx, `SELECT recipients FROM follow_ups WHERE id = ?`, r.id).Scan(&f.Recipients)
				if sentID != "" {
					f.SentID = GlobalID(r.account, sentID)
				}
				m.OnFollowUpDue(ctx, r.user, f)
			}
		}
		_ = m.Hub.Publish("user:"+strconv.FormatInt(r.user, 10), Change{AccountID: r.account})
	}
	return nil
}

// RecheckFollowUps drops due follow-ups that got a reply meanwhile, for the
// list: cheap enough to run when it is opened.
func (m *MailAccounts) RecheckFollowUps(ctx context.Context, userID int64) {
	rows, err := m.db.QueryContext(ctx, `SELECT id, account_id, message_id, subject, sent_at FROM follow_ups WHERE user_id = ? AND due = 1 LIMIT 20`, userID)
	if err != nil {
		return
	}
	type row struct {
		id, account, sent int64
		msg, subject      string
	}
	var list []row
	for rows.Next() {
		var r row
		if rows.Scan(&r.id, &r.account, &r.msg, &r.subject, &r.sent) == nil {
			list = append(list, r)
		}
	}
	rows.Close()
	for _, r := range list {
		if yes, _, err := m.replied(ctx, userID, r.account, r.msg, r.subject, time.UnixMilli(r.sent)); err == nil && yes {
			_, _ = m.db.ExecContext(ctx, `DELETE FROM follow_ups WHERE id = ?`, r.id)
		}
	}
}
