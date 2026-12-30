package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/mail"
)

// ─── Send later ──────────────────────────────────────────

// Scheduled is a message waiting to be sent, as the list of them shows it.
type Scheduled struct {
	ID         int64     `json:"id"`
	AccountID  int64     `json:"accountId"`
	SendAt     time.Time `json:"sendAt"`
	Subject    string    `json:"subject"`
	Recipients string    `json:"recipients"`
	Error      string    `json:"error,omitempty"` // the last try's, if it failed
}

// sendTries is how often a due message is tried, a minute apart, before
// Petrel stops and shows the error.
const sendTries = 5

// checkSendAt refuses a time that is past, or more than a year away.
func checkSendAt(ctx context.Context, at time.Time) error {
	if now := time.Now(); at.Before(now.Add(-time.Minute)) || at.After(now.AddDate(1, 0, 0)) {
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.sendAt"))
	}
	return nil
}

// Schedule builds a draft into the message to send and keeps it until
// sendAt. The draft it replaces goes, as sending does.
func (m *MailAccounts) Schedule(ctx *kit.Ctx, userID int64, d Draft, sendAt time.Time) (int64, error) {
	if err := checkSendAt(ctx, sendAt); err != nil {
		return 0, err
	}
	release, err := m.MessageRoom(ctx, userID, d)
	if err != nil {
		return 0, err
	}
	defer release()
	p, msg, err := m.Outgoing(ctx, userID, d, true)
	if err != nil {
		return 0, err
	}
	if len(msg.To)+len(msg.Cc)+len(msg.Bcc) == 0 {
		return 0, kit.Error(http.StatusBadRequest, tr(ctx, "e.noRecipient"))
	}
	var inline []mail.File
	msg.HTML, inline = mail.InlineImages(msg.HTML, msg.From.Email)
	msg.Attachments = append(msg.Attachments, inline...)
	// What goes back to Drafts if it's cancelled: the message before
	// OpenPGP sealed it.
	draft := msg
	if d.Encrypt || d.Sign {
		if _, draft, err = m.Outgoing(ctx, userID, d, false); err != nil {
			return 0, err
		}
	}
	// Sent separately, each recipient's copy waits on its own (and can be
	// cancelled on its own).
	type part struct{ msg, draft mail.Outgoing }
	list := []part{{msg, draft}}
	if d.Separately {
		if err := CheckSeparately(ctx, d, msg); err != nil {
			return 0, err
		}
		list = list[:0]
		for _, c := range Separately(msg) {
			list = append(list, part{c, c})
		}
	}
	var id int64
	bg := context.WithoutCancel(ctx)
	for _, c := range list {
		msg := c.msg
		if d.FollowUp > 0 {
			PrepareFollowUp(&msg)
		}
		// OpenPGP now, while the key is unlocked.
		if err := mail.PreSeal(&msg); err != nil {
			return 0, err
		}
		body, err := json.Marshal(msg)
		if err != nil {
			return 0, err
		}
		plain, err := json.Marshal(c.draft)
		if err != nil {
			return 0, err
		}
		var names []string
		for _, a := range append(append(append([]mail.Address{}, msg.To...), msg.Cc...), msg.Bcc...) {
			if a.Name != "" {
				names = append(names, a.Name)
			} else {
				names = append(names, a.Email)
			}
		}
		res, err := m.db.ExecContext(ctx, `INSERT INTO scheduled_sends (user_id, account_id, send_at, message, draft, reply_to, subject, recipients, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			userID, d.AccountID, sendAt.UnixMilli(), string(body), string(plain), d.ReplyTo, msg.Subject, strings.Join(names, ", "), time.Now().UnixMilli())
		if err != nil {
			return 0, err
		}
		if id == 0 {
			id, _ = res.LastInsertId()
		}
		if err := m.AddFollowUp(bg, userID, d.AccountID, msg, sendAt, d.FollowUp); err != nil {
			m.logger.Warn("mail: keeping a follow-up", "err", err)
		}
	}
	if a, did, ok := SplitID(d.DraftID); ok && a == d.AccountID {
		_ = p.Destroy(bg, []string{did})
	}
	m.Remember(bg, userID, append(append(msg.To, msg.Cc...), msg.Bcc...), 3)
	m.DropUploads(bg, userID, d.Attachments)
	return id, nil
}

// ScheduledList is the user's messages waiting to be sent, soonest first.
func (m *MailAccounts) ScheduledList(ctx context.Context, userID int64) ([]Scheduled, error) {
	rows, err := m.db.QueryContext(ctx, `SELECT id, account_id, send_at, subject, recipients, error FROM scheduled_sends WHERE user_id = ? ORDER BY send_at, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Scheduled{}
	for rows.Next() {
		var s Scheduled
		var at int64
		if err := rows.Scan(&s.ID, &s.AccountID, &at, &s.Subject, &s.Recipients, &s.Error); err != nil {
			return nil, err
		}
		s.SendAt = time.UnixMilli(at).UTC()
		out = append(out, s)
	}
	return out, rows.Err()
}

// ErrNoScheduled is a scheduled message that isn't there (any more).
var ErrNoScheduled = errors.New("app: no such scheduled message")

// claimFor is how long a scheduled message stays with who took it to send
// it, longer than a job runs: after that, that one is gone.
const claimFor = 6 * time.Minute

// claimScheduled takes a waiting message, so nobody else sends it or puts
// it back in Drafts meanwhile. It reports whether it was there to take.
func (m *MailAccounts) claimScheduled(ctx context.Context, id int64) bool {
	now := time.Now()
	res, err := m.db.ExecContext(ctx, `UPDATE scheduled_sends SET claimed_at = ? WHERE id = ? AND claimed_at < ?`, now.UnixMilli(), id, now.Add(-claimFor).UnixMilli())
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n > 0
}

// CancelScheduled puts a message waiting to be sent back in Drafts and
// returns the draft's ID.
func (m *MailAccounts) CancelScheduled(ctx context.Context, userID, id int64) (string, error) {
	var account int64
	var raw, sending string
	err := m.db.QueryRowContext(ctx, `SELECT account_id, draft, message FROM scheduled_sends WHERE id = ? AND user_id = ?`, id, userID).Scan(&account, &raw, &sending)
	if err != nil {
		return "", ErrNoScheduled
	}
	var draft mail.Outgoing
	if err := json.Unmarshal([]byte(raw), &draft); err != nil {
		return "", err
	}
	p, _, err := m.Provider(ctx, userID, account)
	if err != nil {
		return "", err
	}
	if !m.claimScheduled(ctx, id) {
		return "", ErrNoScheduled // it's being sent
	}
	ctx = context.WithoutCancel(ctx)
	saved, err := p.SaveDraft(ctx, draft, "")
	if err != nil {
		_, _ = m.db.ExecContext(ctx, `UPDATE scheduled_sends SET claimed_at = 0 WHERE id = ?`, id)
		return "", err
	}
	if _, err := m.db.ExecContext(ctx, `DELETE FROM scheduled_sends WHERE id = ? AND user_id = ?`, id, userID); err != nil {
		return "", err
	}
	// Not sent: nothing to wait for a reply to.
	var head struct{ MessageID string }
	if json.Unmarshal([]byte(sending), &head) == nil && head.MessageID != "" {
		m.DropFollowUp(ctx, userID, head.MessageID)
	}
	m.forgetBoxes(account)
	_ = m.Hub.Publish("user:"+strconv.FormatInt(userID, 10), Change{AccountID: account})
	return GlobalID(account, saved), nil
}

// Reschedule gives a waiting message another time, and moves the look for a
// reply along. One that failed is tried anew.
func (m *MailAccounts) Reschedule(ctx context.Context, userID, id int64, at time.Time) error {
	if err := checkSendAt(ctx, at); err != nil {
		return err
	}
	var was int64
	var raw string
	if err := m.db.QueryRowContext(ctx, `SELECT send_at, message FROM scheduled_sends WHERE id = ? AND user_id = ?`, id, userID).Scan(&was, &raw); err != nil {
		return ErrNoScheduled
	}
	now := time.Now()
	// Not one that is being sent.
	res, err := m.db.ExecContext(ctx, `UPDATE scheduled_sends SET send_at = ?, attempts = 0, error = '' WHERE id = ? AND user_id = ? AND claimed_at < ?`,
		at.UnixMilli(), id, userID, now.Add(-claimFor).UnixMilli())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoScheduled
	}
	var head struct{ MessageID string }
	if json.Unmarshal([]byte(raw), &head) == nil && head.MessageID != "" {
		by := at.UnixMilli() - was
		_, err = m.db.ExecContext(context.WithoutCancel(ctx), `UPDATE follow_ups SET sent_at = sent_at + ?, due_at = due_at + ? WHERE user_id = ? AND message_id = ?`,
			by, by, userID, strings.Trim(head.MessageID, "<> "))
	}
	return err
}

// SendScheduledNow makes a waiting message due, and sends what's due.
func (m *MailAccounts) SendScheduledNow(ctx context.Context, userID, id int64) error {
	res, err := m.db.ExecContext(ctx, `UPDATE scheduled_sends SET send_at = ?, attempts = 0, error = '' WHERE id = ? AND user_id = ?`, time.Now().UnixMilli(), id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoScheduled
	}
	// Once it's on its way it finishes, also if who asked is gone.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancel()
	return m.SendDue(ctx)
}

// SendDue sends the messages whose time came. It runs every minute (see
// app.go); one that fails is tried again the next minute, sendTries times.
func (m *MailAccounts) SendDue(ctx context.Context) error {
	rows, err := m.db.QueryContext(ctx, `SELECT id, user_id, account_id, message, reply_to FROM scheduled_sends WHERE send_at <= ? AND attempts < ? ORDER BY send_at`, time.Now().UnixMilli(), sendTries)
	if err != nil {
		return err
	}
	type due struct {
		id, user, account int64
		msg, replyTo      string
	}
	var list []due
	for rows.Next() {
		var d due
		if err := rows.Scan(&d.id, &d.user, &d.account, &d.msg, &d.replyTo); err == nil {
			list = append(list, d)
		}
	}
	rows.Close()
	for _, d := range list {
		// Claimed first, so two runs at once don't send it twice.
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !m.claimScheduled(ctx, d.id) {
			continue
		}
		// How it went is kept even if the server is stopping: a message
		// sent but not crossed off would go out again.
		bg := context.WithoutCancel(ctx)
		_, _ = m.db.ExecContext(bg, `UPDATE scheduled_sends SET attempts = attempts + 1 WHERE id = ?`, d.id)
		err := m.sendScheduled(ctx, d.user, d.account, d.msg, d.replyTo)
		if errors.Is(err, ErrNoAccount) {
			// The mailbox is gone: so is what it was to send.
			_, _ = m.db.ExecContext(bg, `DELETE FROM scheduled_sends WHERE id = ?`, d.id)
			continue
		}
		if err != nil {
			m.logger.Warn("mail: sending a scheduled message", "account", d.account, "err", err)
			_, _ = m.db.ExecContext(bg, `UPDATE scheduled_sends SET error = ?, claimed_at = 0 WHERE id = ?`, err.Error(), d.id)
			continue
		}
		_, _ = m.db.ExecContext(bg, `DELETE FROM scheduled_sends WHERE id = ?`, d.id)
		m.forgetBoxes(d.account)
		_ = m.Hub.Publish("user:"+strconv.FormatInt(d.user, 10), Change{AccountID: d.account})
	}
	return nil
}

func (m *MailAccounts) sendScheduled(ctx context.Context, user, account int64, raw, replyTo string) error {
	var msg mail.Outgoing
	if err := json.Unmarshal([]byte(raw), &msg); err != nil {
		return err
	}
	p, _, err := m.Provider(ctx, user, account)
	if err != nil {
		return err
	}
	if err := p.Send(ctx, msg); err != nil {
		return err
	}
	if a, id, ok := SplitID(replyTo); ok && a == account {
		_ = p.SetKeywords(ctx, []string{id}, []string{"$answered"}, nil)
	}
	return nil
}
