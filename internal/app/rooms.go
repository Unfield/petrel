package app

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/Unfield/Tern/kit"
	"golang.org/x/sync/semaphore"
)

// Large files and messages take their turn, so that a few people sending
// photos at the same moment can't use up the server's memory. Building a
// message takes several times its size. What's under a megabyte never waits.

// room is how many bytes of something may be in use at a time.
type room struct {
	size int64
	sem  *semaphore.Weighted
}

func newRoom(size int64) *room { return &room{size, semaphore.NewWeighted(size)} }

var (
	spool    = newRoom(180 << 20) // uploads arriving, on disk in the temporary directory
	arriving = newRoom(72 << 20)  // messages arriving as JSON, with the pictures in their text
	working  = newRoom(50 << 20)  // files read to be kept, and messages being built and sent
)

// roomWait is how long a request waits for its turn.
var roomWait = 45 * time.Second

// ErrBusy says that the turn didn't come in time.
var ErrBusy = errors.New("app: too many large files at once")

// take waits for n bytes; release gives them back.
func (r *room) take(ctx context.Context, n int64) (release func(), err error) {
	if n < 1<<20 {
		return func() {}, nil
	}
	n = min(n, r.size)
	wait, cancel := context.WithTimeout(ctx, roomWait)
	defer cancel()
	if r.sem.Acquire(wait, n) != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrBusy
	}
	return func() { r.sem.Release(n) }, nil
}

func busy(ctx context.Context, err error) error {
	if errors.Is(err, ErrBusy) {
		return kit.Error(http.StatusServiceUnavailable, tr(ctx, "e.busy"))
	}
	return err
}

// FileRoom waits until there's memory for a file of n bytes.
func FileRoom(ctx context.Context, n int64) (release func(), err error) {
	release, err = working.take(ctx, n)
	return release, busy(ctx, err)
}

// MessageRoom waits until there's memory to build and send d. A part of
// another message counts as 8 MB: its size isn't known before it's read.
func (m *MailAccounts) MessageRoom(ctx context.Context, userID int64, d Draft) (release func(), err error) {
	n := int64(len(d.HTML))
	for _, r := range d.Attachments {
		var size int64 = 8 << 20
		if r.Upload != "" {
			size = 0
			_ = m.db.QueryRowContext(ctx, `SELECT size FROM uploads WHERE id = ? AND user_id = ?`, r.Upload, userID).Scan(&size)
		}
		n += size
	}
	return FileRoom(ctx, min(n, MaxUpload)) // more than that isn't sent
}
