package app

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"petrel/internal/cal"
)

func TestFocusEnd(t *testing.T) {
	now := time.Date(2027, 1, 4, 9, 30, 0, 0, time.UTC)
	ev := func(calendar string, from, to time.Duration, focus, allDay bool) EventView {
		return EventView{Event: cal.Event{Start: now.Add(from), End: now.Add(to), Focus: focus, AllDay: allDay}, Calendar: GlobalID(1, calendar)}
	}
	on := ev("/me/default/", -time.Hour, time.Hour, true, false)
	for name, c := range map[string]struct {
		events []EventView
		want   time.Time
	}{
		"none":            {nil, time.Time{}},
		"on":              {[]EventView{on}, on.End},
		"the longer":      {[]EventView{ev("/me/default/", -time.Hour, time.Minute, true, false), on}, on.End},
		"an ordinary one": {[]EventView{ev("/me/default/", -time.Hour, time.Hour, false, false)}, time.Time{}},
		"over":            {[]EventView{ev("/me/default/", -time.Hour, 0, true, false)}, time.Time{}},
		"to come":         {[]EventView{ev("/me/default/", time.Minute, time.Hour, true, false)}, time.Time{}},
		"a day":           {[]EventView{ev("/me/default/", -time.Hour, time.Hour, true, true)}, time.Time{}},
		"someone else's":  {[]EventView{ev("/me/shared-7/", -time.Hour, time.Hour, true, false)}, time.Time{}},
	} {
		if got := focusEnd(c.events, now); !got.Equal(c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

// Mail that comes in focus time stays news until its end, over a restart too.
func TestPushHeld(t *testing.T) {
	ctx := t.Context()
	p := NewPush(pushDB(t), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	known, now := map[string]bool{"1.a": true}, map[string]bool{"1.a": true, "1.b": true}
	p.saveKnown(ctx, 1, known)
	fresh := []SummaryView{{}}
	end := time.Now().Add(time.Hour)
	got, until := p.tell(ctx, 1, known, now, fresh, func(context.Context, int64) time.Time { return end })
	if got["1.b"] || !until.Equal(end) || p.loadKnown(ctx, 1)["1.b"] {
		t.Fatalf("in focus time: %v until %v", got, until)
	}
	got, until = p.tell(ctx, 1, got, now, fresh, func(context.Context, int64) time.Time { return time.Time{} })
	if !got["1.b"] || !until.IsZero() || !p.loadKnown(ctx, 1)["1.b"] {
		t.Fatalf("after it: %v until %v", got, until)
	}
}
