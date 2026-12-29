package app

import (
	"context"
	"time"

	"petrel/internal/cal"
)

// focusEnd is when the focus time that is on now ends, or zero. A
// colleague's calendar doesn't quiet mine, and days have no hours to hold
// mail back for.
func focusEnd(events []EventView, now time.Time) time.Time {
	var end time.Time
	for _, e := range events {
		if _, path, ok := SplitID(e.Calendar); !ok || cal.IsShared(path) {
			continue
		}
		if e.Focus && !e.AllDay && !e.Start.After(now) && e.End.After(now) && e.End.After(end) {
			end = e.End
		}
	}
	return end
}

// focusing asks the calendars. Where they don't answer, mail is told of:
// rather a notification too many than one lost.
func (p *Push) focusing(ctx context.Context, userID int64) time.Time {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	now := time.Now()
	events, err := p.mail.Events(ctx, userID, now.Add(-time.Minute), now.Add(time.Minute), nil)
	if err != nil {
		return time.Time{}
	}
	return focusEnd(events, now)
}
