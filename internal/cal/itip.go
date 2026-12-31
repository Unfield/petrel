package cal

import (
	"context"
	"strings"
	"time"

	"github.com/emersion/go-ical"
)

// Invite is an iTIP message from mail (RFC 5546): an invitation (REQUEST),
// a cancellation (CANCEL), or someone's answer (REPLY).
type Invite struct {
	Method string `json:"method"`
	Event  Event  `json:"event"`
}

// ParseInvite reads a text/calendar part. A file that isn't about one event
// of one organizer is no invitation (RFC 5546, 3.2), but one of events.
func ParseInvite(data []byte) (*Invite, *ical.Calendar, error) {
	c, err := Decode(data)
	if err != nil {
		return nil, nil, err
	}
	inv := &Invite{}
	inv.Method, _ = c.Props.Text(ical.PropMethod)
	inv.Method = strings.ToUpper(inv.Method)
	if !oneEvent(c) {
		inv.Method = ""
	}
	for _, ch := range c.Children {
		if ch.Name == ical.CompEvent && ch.Props.Get(ical.PropRecurrenceID) == nil {
			inv.Event = read(ch)
			return inv, c, nil
		}
	}
	for _, ch := range c.Children {
		if ch.Name == ical.CompEvent {
			inv.Event = read(ch) // one date of a series
			at := dateOf(ch)
			inv.Event.Occurrence, inv.Event.Exception = &at, true
			return inv, c, nil
		}
	}
	return nil, nil, ErrNoCalendar
}

// oneEvent tells whether all in a calendar file is one event, or dates of it,
// of one organizer. What is shown of it, who may change it and what goes in
// the calendar could each be read from another one otherwise.
func oneEvent(c *ical.Calendar) bool {
	var first *ical.Component
	by := func(ev *ical.Component) string {
		if p := ev.Props.Get(ical.PropOrganizer); p != nil {
			return person(p).Email
		}
		return ""
	}
	whole := 0
	for _, ch := range c.Children {
		if ch.Name != ical.CompEvent {
			continue
		}
		if ch.Props.Get(ical.PropRecurrenceID) == nil {
			whole++
		}
		if first == nil {
			first = ch
		}
		if uidOf(ch) != uidOf(first) || by(ch) != by(first) || whole > 1 {
			return false
		}
	}
	return true
}

// Answers are the participation statuses a reply can give.
var Answers = map[string]bool{"ACCEPTED": true, "TENTATIVE": true, "DECLINED": true}

// setMe sets the attendee me's answer in an event, adding them if the
// invitation didn't name them (it went to an alias, or a list).
func setMe(ev *ical.Component, me, name, status string) {
	for i, p := range ev.Props[ical.PropAttendee] {
		if strings.EqualFold(person(&p).Email, me) {
			ev.Props[ical.PropAttendee][i].Params.Set(ical.ParamParticipationStatus, status)
			ev.Props[ical.PropAttendee][i].Params.Del("RSVP")
			return
		}
	}
	p := ical.NewProp(ical.PropAttendee)
	p.Value = "mailto:" + me
	p.Params.Set(ical.ParamParticipationStatus, status)
	if name != "" {
		p.Params.Set(ical.ParamCommonName, name)
	}
	ev.Props.Add(p)
}

// Reply is the answer to an invitation, from me, for the organizer.
func Reply(inv *ical.Calendar, me, name, status, note string) (*ical.Calendar, error) {
	out := ical.NewCalendar()
	out.Props.SetText(ical.PropVersion, "2.0")
	out.Props.SetText(ical.PropProductID, "-//Petrel//Petrel//EN")
	out.Props.SetText(ical.PropMethod, "REPLY")
	for _, ch := range inv.Children {
		if ch.Name != ical.CompEvent {
			continue
		}
		ev := ical.NewComponent(ical.CompEvent)
		for _, name := range []string{ical.PropUID, ical.PropSequence, ical.PropDateTimeStart, ical.PropDateTimeEnd, ical.PropSummary, ical.PropOrganizer, ical.PropRecurrenceID} {
			if p := ch.Props.Get(name); p != nil {
				ev.Props.Set(p)
			}
		}
		ev.Props.SetDateTime(ical.PropDateTimeStamp, time.Now().UTC())
		setMe(ev, me, name, status)
		// Only me: a reply names its sender alone.
		mine := ev.Props[ical.PropAttendee][:0]
		for _, p := range ev.Props[ical.PropAttendee] {
			if strings.EqualFold(person(&p).Email, me) {
				mine = append(mine, p)
			}
		}
		ev.Props[ical.PropAttendee] = mine
		if note != "" {
			ev.Props.SetText(ical.PropComment, note)
		}
		out.Children = append(out.Children, ev)
	}
	if len(out.Children) == 0 {
		return nil, ErrNoCalendar
	}
	return out, nil
}

// Accepted is an invitation as it goes in my calendar: without the iTIP
// method, with my answer.
func Accepted(inv *ical.Calendar, me, name, status string) *ical.Calendar {
	out := ical.NewCalendar()
	for k, v := range inv.Props {
		if k != ical.PropMethod {
			out.Props[k] = v
		}
	}
	for _, ch := range inv.Children {
		if ch.Name == ical.CompEvent {
			setMe(ch, me, name, status)
		}
		out.Children = append(out.Children, ch)
	}
	return out
}

// Object is the event stored at href as it is, with the event it holds
// (the main one, not a changed occurrence).
func (c *Client) Object(ctx context.Context, href string) (*ical.Calendar, *Event, error) {
	obj, err := c.c.GetCalendarObject(ctx, href)
	if err != nil {
		return nil, nil, err
	}
	for _, ch := range obj.Data.Children {
		if ch.Name == ical.CompEvent && ch.Props.Get(ical.PropRecurrenceID) == nil {
			e := Event{AllDay: isDate(ch.Props.Get(ical.PropDateTimeStart))}
			if s, err := ch.Props.Text(ical.PropSummary); err == nil {
				e.Title = s
			}
			if p := ch.Props.Get(ical.PropOrganizer); p != nil {
				e.Organizer = person(p)
			}
			for _, p := range ch.Props[ical.PropAttendee] {
				e.Attendees = append(e.Attendees, *person(&p))
			}
			return obj.Data, &e, nil
		}
	}
	return nil, nil, ErrNoCalendar
}

// PutAt stores a calendar object at href, replacing what is there.
func (c *Client) PutAt(ctx context.Context, href string, data *ical.Calendar) error {
	_, err := c.c.PutCalendarObject(ctx, href, data)
	return err
}
