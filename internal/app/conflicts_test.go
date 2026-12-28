package app

import (
	"slices"
	"testing"
	"time"

	"petrel/internal/cal"
)

func TestOverlapping(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 12, 21, h, 0, 0, 0, time.UTC) }
	ev := func(uid, title string, s, e int, allDay bool) EventView {
		return EventView{Event: cal.Event{UID: uid, Title: title, Start: at(s), End: at(e), AllDay: allDay}}
	}
	events := []EventView{
		ev("a", "Standup", 9, 10, false),    // ends when the invitation starts
		ev("b", "Kunde", 10, 11, false),     // overlaps
		ev("c", "", 10, 12, false),          // overlaps, untitled
		ev("d", "Feiertag", 0, 24, true),    // all-day: ignored
		ev("inv", "Planung", 10, 11, false), // the invitation itself
		ev("e", "Mittag", 11, 12, false),    // starts when it ends
	}
	free, theirs := ev("f", "Frei", 10, 11, false), ev("g", "Lenas", 10, 11, false)
	free.Show, theirs.Calendar = cal.ShowFree, "1~/dav/cal/a/calendars/shared-2/"
	events = append(events, free, theirs) // neither takes my time
	got := overlapping(events, "inv", at(10), at(11), "Ohne Titel")
	if !slices.Equal(got, []string{"Kunde", "Ohne Titel"}) {
		t.Fatalf("got %q", got)
	}
}
