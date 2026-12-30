package cal

import (
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-ical"
)

// Change is how an invitation differs from the event my calendar has.
type Change struct {
	// Newer: the organizer changed the event since. Otherwise the calendar
	// is ahead, and the invitation out of date.
	Newer bool
	// Was is the event as the calendar has it.
	Was Event
	// Moved tells whether the time is another one.
	Moved bool
}

// organizerOf is the address of whoever an object's event is from.
func organizerOf(data *ical.Calendar) string {
	for _, ch := range data.Children {
		if ch.Name == ical.CompEvent {
			if p := ch.Props.Get(ical.PropOrganizer); p != nil {
				return person(p).Email
			}
		}
	}
	return ""
}

// Revised tells whether an invitation is a later version of its event.
func Revised(inv *ical.Calendar) bool {
	whole, dates := split(inv)
	if whole == nil && len(dates) > 0 {
		whole = dates[0]
	}
	return whole != nil && sequence(whole) > 0
}

// Changed compares an invitation with the event my calendars have. It is nil
// when they have none, one of another organizer, or the same.
func (h Held) Changed(inv *ical.Calendar) *Change {
	if h.o == nil {
		return nil
	}
	by := organizerOf(inv)
	if by == "" || !strings.EqualFold(by, organizerOf(h.o.data)) {
		return nil
	}
	was, had := split(h.o.data)
	now, dates := split(inv)
	if now != nil {
		if was == nil {
			return nil
		}
		return changed(read(was), read(now), order(was, now), sameProp(was, now, ical.PropRecurrenceRule))
	}
	// Some dates of a series: the first that differs.
	for _, d := range dates {
		at := dateOf(d)
		if i := slices.IndexFunc(had, func(x *ical.Component) bool { return dateOf(x).Equal(at) }); i >= 0 {
			if c := changed(read(had[i]), read(d), order(had[i], d), true); c != nil {
				return c
			}
			continue
		}
		if was == nil || sequence(d) < sequence(was) {
			continue // the series itself was changed later
		}
		for _, e := range expand(h.o.data, h.o.path, "", at.Add(-time.Second), at.Add(time.Second), time.Now().Add(maxExpand)) {
			if e.Occurrence != nil && e.Occurrence.Equal(at) {
				if c := changed(e, read(d), 1, true); c != nil {
					return c
				}
			}
		}
	}
	return nil
}

// order tells which version of an event is the later one: above 0 for now,
// below for was, 0 when that can't be told. Organizers count their versions,
// but not all count a change of the place; those are known by their date.
func order(was, now *ical.Component) int {
	if n := sequence(now) - sequence(was); n != 0 {
		return n
	}
	a, _ := instant(was.Props.Get(ical.PropDateTimeStamp))
	b, _ := instant(now.Props.Get(ical.PropDateTimeStamp))
	if !a.IsZero() && b.After(a) {
		return 1
	}
	return 0
}

func changed(was, now Event, order int, sameRule bool) *Change {
	moved := !was.Start.Equal(now.Start) || !was.End.Equal(now.End) || was.AllDay != now.AllDay || !sameRule
	text := func(a, b string) bool { return strings.TrimSpace(a) == strings.TrimSpace(b) }
	same := !moved && text(was.Title, now.Title) && text(was.Location, now.Location)
	if order == 0 || same && (order < 0 || text(was.Description, now.Description) && was.URL == now.URL) {
		return nil
	}
	return &Change{Newer: order > 0, Was: was, Moved: moved}
}

// StatusOf is how me answered the event the calendar has, or "".
func (h Held) StatusOf(me string) string {
	if h.o == nil {
		return ""
	}
	return statusIn(h.o.data, me)
}

func statusIn(data *ical.Calendar, me string) string {
	for _, ch := range data.Children {
		if ch.Name != ical.CompEvent {
			continue
		}
		for _, p := range ch.Props[ical.PropAttendee] {
			if a := person(&p); strings.EqualFold(a.Email, me) {
				return a.Status
			}
		}
	}
	return ""
}

// StatusAfter is my answer once the calendar takes a change over: the one
// the organizer sent, or mine as it was while the time stays.
func (h Held) StatusAfter(ch *Change, inv *ical.Calendar, me string) string {
	mine, sent := h.StatusOf(me), statusIn(inv, me)
	if mine != "" && (!ch.Moved || sent == "") {
		return mine
	}
	if sent == "" {
		return "NEEDS-ACTION"
	}
	return sent
}
