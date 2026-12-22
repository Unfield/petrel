package app

import (
	"context"
	"errors"
	"strconv"
	"time"

	"petrel/internal/mail"
)

// MaxMuted is how many conversations a user can mute; the oldest go first.
const MaxMuted = 1000

// Mute mutes or unmutes conversations, by global thread ID.
func (m *MailAccounts) Mute(ctx context.Context, userID int64, threads []string, mute bool) error {
	for _, g := range threads {
		account, thread, ok := SplitID(g)
		if !ok {
			continue
		}
		var err error
		if mute {
			_, err = m.db.ExecContext(ctx, `INSERT OR IGNORE INTO muted_threads (user_id, account_id, thread_id, created_at) VALUES (?, ?, ?, ?)`,
				userID, account, thread, time.Now().UnixMilli())
		} else {
			_, err = m.db.ExecContext(ctx, `DELETE FROM muted_threads WHERE user_id = ? AND account_id = ? AND thread_id = ?`, userID, account, thread)
		}
		if err != nil {
			return err
		}
	}
	if mute {
		_, _ = m.db.ExecContext(ctx, `DELETE FROM muted_threads WHERE user_id = ? AND rowid NOT IN
			(SELECT rowid FROM muted_threads WHERE user_id = ? ORDER BY created_at DESC LIMIT ?)`, userID, userID, MaxMuted)
	}
	return nil
}

// Muted lists the user's muted conversations, as global thread IDs.
func (m *MailAccounts) Muted(ctx context.Context, userID int64) ([]string, error) {
	rows, err := m.db.QueryContext(ctx, `SELECT account_id, thread_id FROM muted_threads WHERE user_id = ?`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var a int64
		var t string
		if err := rows.Scan(&a, &t); err != nil {
			return nil, err
		}
		out = append(out, GlobalID(a, t))
	}
	return out, rows.Err()
}

func (m *MailAccounts) mutedSet(ctx context.Context, userID int64) map[string]bool {
	list, _ := m.Muted(ctx, userID)
	set := make(map[string]bool, len(list))
	for _, g := range list {
		set[g] = true
	}
	return set
}

// SweepMuted runs every few minutes: new messages of muted conversations
// leave the inbox for the archive, unread as they came.
func (m *MailAccounts) SweepMuted(ctx context.Context) error {
	rows, err := m.db.QueryContext(ctx, `SELECT DISTINCT user_id, account_id FROM muted_threads`)
	if err != nil {
		return err
	}
	type pair struct{ user, account int64 }
	var list []pair
	for rows.Next() {
		var p pair
		if rows.Scan(&p.user, &p.account) == nil {
			list = append(list, p)
		}
	}
	rows.Close()
	for _, x := range list {
		n, err := m.sweepMuted(ctx, x.user, x.account)
		if errors.Is(err, ErrNoAccount) {
			_, _ = m.db.ExecContext(ctx, `DELETE FROM muted_threads WHERE user_id = ? AND account_id = ?`, x.user, x.account)
			continue
		}
		if err != nil {
			m.logger.Warn("mail: archiving muted conversations", "account", x.account, "err", err)
			continue
		}
		if n > 0 {
			m.forgetBoxes(x.account)
			_ = m.Hub.Publish("user:"+strconv.FormatInt(x.user, 10), Change{AccountID: x.account})
		}
	}
	return nil
}

func (m *MailAccounts) sweepMuted(ctx context.Context, userID, account int64) (int, error) {
	muted := m.mutedSet(ctx, userID)
	p, _, err := m.Provider(ctx, userID, account)
	if err != nil {
		return 0, err
	}
	inbox, err := m.RoleBox(ctx, userID, account, mail.RoleInbox)
	if err != nil {
		return 0, err
	}
	archive, err := m.RoleBox(ctx, userID, account, mail.RoleArchive)
	if err != nil {
		return 0, nil // nowhere to put them
	}
	page, err := p.Query(ctx, mail.Query{MailboxID: inbox, Limit: 100})
	if err != nil {
		return 0, err
	}
	var ids []string
	for _, s := range page.Messages {
		if muted[GlobalID(account, s.ThreadID)] {
			ids = append(ids, s.ID)
		}
	}
	if len(ids) == 0 {
		return 0, nil
	}
	_, err = p.Move(ctx, ids, archive)
	return len(ids), err
}
