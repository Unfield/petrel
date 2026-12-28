package app

import (
	"context"
	"crypto/rand"
	"database/sql"
	"time"
)

// Leases are locks in the database, for what only one process may do at a
// time: while a new version takes over from the one before, both run. A
// lease ends by itself, so one left by a process that died is taken over.
type Leases struct {
	db     *sql.DB
	holder string
}

func NewLeases(db *sql.DB) *Leases { return &Leases{db: db, holder: rand.Text()} }

// Take takes a lease that's free, has run out, or is held already, and
// reports whether it's held now.
func (l *Leases) Take(ctx context.Context, name string, ttl time.Duration) (bool, error) {
	now := time.Now()
	res, err := l.db.ExecContext(ctx, `INSERT INTO leases (name, holder, until) VALUES (?, ?, ?)
		ON CONFLICT (name) DO UPDATE SET holder = excluded.holder, until = excluded.until WHERE until <= ? OR holder = excluded.holder`,
		name, l.holder, now.Add(ttl).UnixMilli(), now.UnixMilli())
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// Drop gives a lease back, if it's still held.
func (l *Leases) Drop(ctx context.Context, name string) {
	_, _ = l.db.ExecContext(ctx, `DELETE FROM leases WHERE name = ? AND holder = ?`, name, l.holder)
}

// Wait takes a lease as soon as it's free. Goroutines of one process have
// to keep each other out themselves: to the lease they are the same holder.
func (l *Leases) Wait(ctx context.Context, name string, ttl time.Duration) error {
	for {
		ok, err := l.Take(ctx, name, ttl)
		if ok || err != nil {
			return err
		}
		if !sleep(ctx, 100*time.Millisecond) {
			return ctx.Err()
		}
	}
}
