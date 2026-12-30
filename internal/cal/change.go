package cal

import (
	"context"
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

// Answered is the event a guest's answer is about, as my calendar has it,
// with the answer on it. It is nil when there is none, or someone else's.
// fresh tells that the calendar doesn't have the answer yet: not every
// server puts it there. One given later stands.
func (h Held) Answered(reply *ical.Calendar) (ev *Event, fresh bool) {
	about, answer := h.answered(reply)
	if about == nil || answer == nil {
		return nil, false
	}
	e := read(about)
	if at := dateOf(answer); !at.IsZero() && about.Props.Get(ical.PropRecurrenceID) == nil {
		e.Start, e.End = at, at.Add(e.End.Sub(e.Start))
	}
	for i, p := range news(about, answer) {
		e.Attendees[i].Status, fresh = p, true
	}
	return &e, fresh
}

// news are the answers an event lacks, by the place of the guest on it.
func news(about, answer *ical.Component) map[int]string {
	out := map[int]string{}
	if sequence(answer) < sequence(about) {
		return out // to an earlier version
	}
	for _, p := range answer.Props[ical.PropAttendee] {
		who := person(&p)
		for i, a := range about.Props[ical.PropAttendee] {
			if a := person(&a); strings.EqualFold(a.Email, who.Email) && (a.Status == "" || a.Status == "NEEDS-ACTION") && Answers[who.Status] {
				out[i] = who.Status
			}
		}
	}
	return out
}

// TakeAnswer puts a guest's answer on my event, if it lacks it.
func (c *Client) TakeAnswer(ctx context.Context, h Held, reply *ical.Calendar) error {
	about, answer := h.answered(reply)
	if about == nil || answer == nil {
		return ErrGone
	}
	got := news(about, answer)
	if len(got) == 0 {
		return nil
	}
	if at := dateOf(answer); !at.IsZero() && about.Props.Get(ical.PropRecurrenceID) == nil {
		_, had := split(h.o.data)
		about = exception(h.o.data, about, had, at, zoneOf(about, ""))
		if start, end := read(about).Start, read(about).End; !start.Equal(at) {
			date, loc := isDate(about.Props.Get(ical.PropDateTimeStart)), zoneOf(about, "")
			about.Props.Set(timeProp(ical.PropDateTimeStart, at, date, loc))
			about.Props.Set(timeProp(ical.PropDateTimeEnd, at.Add(end.Sub(start)), date, loc))
			about.Props.Del(ical.PropDuration)
		}
		addZones(h.o.data)
	}
	for i, s := range got {
		about.Props[ical.PropAttendee][i].Params.Set(ical.ParamParticipationStatus, s)
		about.Props[ical.PropAttendee][i].Params.Del(ical.ParamRSVP)
	}
	return c.PutAt(ctx, h.o.path, h.o.data)
}

// answered finds what of my event a guest's answer is about.
func (h Held) answered(reply *ical.Calendar) (about, answer *ical.Component) {
	if h.o == nil || !strings.EqualFold(organizerOf(reply), organizerOf(h.o.data)) {
		return nil, nil
	}
	about, had := split(h.o.data)
	answer, dates := split(reply)
	if answer == nil && len(dates) > 0 {
		answer = dates[0]
		at := dateOf(answer)
		if i := slices.IndexFunc(had, func(x *ical.Component) bool { return dateOf(x).Equal(at) }); i >= 0 {
			about = had[i]
		}
	}
	return about, answer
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
