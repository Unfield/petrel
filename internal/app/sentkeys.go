package app

import (
	"context"
	"net/http"
	"time"

	"github.com/Unfield/Tern/kit"
)

// sendingFor is how long a send may take: after it, one that never said how
// it ended (the server stopped) can be tried again.
const sendingFor = 3 * time.Minute

// BeginSend claims a browser's key for one send. It returns how many copies
// already went out under it, or 0 if this is the one to send. A send still
// under way elsewhere is a 409, to ask again later.
func (m *MailAccounts) BeginSend(ctx context.Context, userID int64, key string) (int, error) {
	if key == "" {
		return 0, nil
	}
	now := time.Now()
	_, _ = m.db.ExecContext(ctx, `DELETE FROM sent_keys WHERE at < ?`, now.AddDate(0, 0, -30).UnixMilli())
	res, err := m.db.ExecContext(ctx, `INSERT INTO sent_keys (user_id, key, at) VALUES (?, ?, ?)
		ON CONFLICT (user_id, key) DO UPDATE SET at = excluded.at WHERE copies = 0 AND at < ?`,
		userID, key, now.UnixMilli(), now.Add(-sendingFor).UnixMilli())
	if err != nil {
		return 0, err
	}
	if n, err := res.RowsAffected(); err != nil || n > 0 {
		return 0, err
	}
	var copies int
	if err := m.db.QueryRowContext(ctx, `SELECT copies FROM sent_keys WHERE user_id = ? AND key = ?`, userID, key).Scan(&copies); err != nil {
		return 0, err
	}
	if copies == 0 {
		return 0, kit.Error(http.StatusConflict, tr(ctx, "e.stillSending", nil))
	}
	return copies, nil
}

// EndSend says how a send ended: copies that went out, or 0 when none did
// and the key may be used again.
func (m *MailAccounts) EndSend(ctx context.Context, userID int64, key string, copies int) {
	if key == "" {
		return
	}
	if copies == 0 {
		_, _ = m.db.ExecContext(ctx, `DELETE FROM sent_keys WHERE user_id = ? AND key = ?`, userID, key)
		return
	}
	_, _ = m.db.ExecContext(ctx, `UPDATE sent_keys SET copies = ? WHERE user_id = ? AND key = ?`, copies, userID, key)
}
