package app

import (
	"context"
	"strconv"
	"sync"
	"time"

	"petrel/internal/mail"
)

// draftTurn is a draft being saved, and how many wait for it.
type draftTurn struct {
	sync.Mutex
	n int
}

var (
	draftTurnsMu sync.Mutex
	draftTurns   = map[string]*draftTurn{}
)

// inDraftTurn waits for other saves of the same draft: a page that was closed
// and opened again can ask for the next one while the last still runs.
func inDraftTurn(userID int64, key string) (done func()) {
	if key == "" {
		return func() {}
	}
	key = strconv.FormatInt(userID, 10) + " " + key
	draftTurnsMu.Lock()
	turn := draftTurns[key]
	if turn == nil {
		turn = &draftTurn{}
		draftTurns[key] = turn
	}
	turn.n++
	draftTurnsMu.Unlock()
	turn.Lock()
	return func() {
		turn.Unlock()
		draftTurnsMu.Lock()
		if turn.n--; turn.n == 0 {
			delete(draftTurns, key)
		}
		draftTurnsMu.Unlock()
	}
}

// LastDraft is the ID, in its account, of the last copy saved of a draft: the
// one its browser didn't hear of, or else the one it names. "" if there's none.
func (m *MailAccounts) LastDraft(ctx context.Context, userID int64, in Draft) string {
	var id string
	if in.DraftKey != "" && m.db.QueryRowContext(ctx, `SELECT draft_id FROM draft_keys WHERE user_id = ? AND key = ? AND account_id = ?`, userID, in.DraftKey, in.AccountID).Scan(&id) == nil {
		return id
	}
	if a, id, ok := SplitID(in.DraftID); ok && a == in.AccountID {
		return id
	}
	return ""
}

// SaveDraft saves a message being written, in place of its last copy, and
// returns the ID of the new one.
func (m *MailAccounts) SaveDraft(ctx context.Context, userID int64, p mail.Provider, in Draft, msg mail.Outgoing) (string, error) {
	defer inDraftTurn(userID, in.DraftKey)()
	// Once begun it's finished, also when the page is gone by then.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancel()
	id, err := p.SaveDraft(ctx, msg, m.LastDraft(ctx, userID, in))
	if err != nil || id == "" || in.DraftKey == "" {
		return id, err
	}
	now := time.Now()
	_, _ = m.db.ExecContext(ctx, `DELETE FROM draft_keys WHERE at < ?`, now.AddDate(0, 0, -30).UnixMilli())
	_, _ = m.db.ExecContext(ctx, `INSERT OR REPLACE INTO draft_keys (user_id, key, account_id, draft_id, at) VALUES (?, ?, ?, ?, ?)`,
		userID, in.DraftKey, in.AccountID, id, now.UnixMilli())
	return id, nil
}
