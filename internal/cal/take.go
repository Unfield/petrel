package cal

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-ical"
)

// uidIn is the UID of the event an object holds.
func uidIn(data *ical.Calendar) string {
	for _, ch := range data.Children {
		if ch.Name == ical.CompEvent {
			if uid := uidOf(ch); uid != "" {
				return uid
			}
		}
	}
	return ""
}

// held finds the event uid in whichever of my own calendars has it, or nil.
func (c *Client) held(ctx context.Context, calendars []Calendar, uid string) (*object, error) {
	if uid == "" {
		return nil, nil
	}
	for _, k := range calendars {
		if IsShared(k.ID) {
			continue
		}
		if o, err := c.find(ctx, k.ID, uid); err != nil || o != nil {
			return o, err
		}
	}
	return nil, nil
}

// dateOf is which date of its series a changed one is.
func dateOf(comp *ical.Component) time.Time {
	at, _ := instant(comp.Props.Get(ical.PropRecurrenceID))
	return at
}

// keepAlarms leaves the reminders as they were set: they are mine, not the
// organizer's.
func keepAlarms(comp, was *ical.Component) {
	if was == nil {
		return
	}
	comp.Children = slices.DeleteFunc(comp.Children, func(ch *ical.Component) bool { return ch.Name == ical.CompAlarm })
	for _, ch := range was.Children {
		if ch.Name == ical.CompAlarm {
			comp.Children = append(comp.Children, ch)
		}
	}
}

func sameProp(a, b *ical.Component, name string) bool {
	x, y := a.Props.Get(name), b.Props.Get(name)
	if x == nil || y == nil {
		return x == y
	}
	return x.Value == y.Value
}

// Take puts an invitation I answered into my calendars, or my answer into
// the event they have. An invitation to some dates of a series changes only
// those, and an older one than the calendar's changes nothing but my answer.
// One I declined isn't added.
func (c *Client) Take(ctx context.Context, calendars []Calendar, inv *ical.Calendar, me, name, status string) error {
	in := Accepted(inv, me, name, status)
	o, err := c.held(ctx, calendars, uidIn(in))
	if err != nil {
		return err
	}
	if o == nil {
		if status == "DECLINED" || len(calendars) == 0 {
			return nil
		}
		_, err := c.PutRaw(ctx, calendars[0].ID, in)
		return err
	}
	now, dates := split(in)
	was, had := split(o.data)
	old := now != nil && was != nil && sequence(was) > sequence(now)
	switch {
	case status == "DECLINED" && now != nil || old:
		for _, ch := range append(had, was) {
			if ch != nil {
				setMe(ch, me, name, status)
			}
		}
	case now != nil:
		keepAlarms(now, was)
		// Dates changed before stay so, as long as the series has them.
		if was == nil || sameProp(was, now, ical.PropDateTimeStart) && sameProp(was, now, ical.PropRecurrenceRule) {
			for _, h := range had {
				if !slices.ContainsFunc(dates, func(d *ical.Component) bool { return dateOf(d).Equal(dateOf(h)) }) {
					setMe(h, me, name, status)
					in.Children = append(in.Children, h)
				}
			}
		}
		o.data = in
	default:
		for _, d := range dates {
			i := slices.IndexFunc(o.data.Children, func(ch *ical.Component) bool {
				return ch.Name == ical.CompEvent && ch.Props.Get(ical.PropRecurrenceID) != nil && dateOf(ch).Equal(dateOf(d))
			})
			switch {
			case i < 0:
				keepAlarms(d, was)
				o.data.Children = append(o.data.Children, d)
			case sequence(o.data.Children[i]) > sequence(d):
				setMe(o.data.Children[i], me, name, status)
			default:
				keepAlarms(d, o.data.Children[i])
				o.data.Children[i] = d
			}
		}
		addZones(o.data)
	}
	return c.PutAt(ctx, o.path, o.data)
}

// cancelled is the object that has the event a cancellation is about, from
// the same organizer, or nil once it's gone.
func (c *Client) cancelled(ctx context.Context, calendars []Calendar, inv *ical.Calendar) (*object, error) {
	o, err := c.held(ctx, calendars, uidIn(inv))
	if err != nil || o == nil {
		return nil, err
	}
	by := func(data *ical.Calendar) string {
		for _, ch := range data.Children {
			if ch.Name == ical.CompEvent {
				if p := ch.Props.Get(ical.PropOrganizer); p != nil {
					return person(p).Email
				}
			}
		}
		return ""
	}
	if by(o.data) != by(inv) {
		return nil, nil
	}
	whole, dates := split(inv)
	if whole != nil {
		return o, nil
	}
	for _, d := range dates {
		at := dateOf(d)
		for _, e := range expand(o.data, o.path, "", at.Add(-time.Second), at.Add(time.Second), time.Now().Add(maxExpand)) {
			if e.Occurrence != nil && e.Occurrence.Equal(at) {
				return o, nil
			}
		}
		if _, had := split(o.data); slices.ContainsFunc(had, func(h *ical.Component) bool { return dateOf(h).Equal(at) }) {
			return o, nil // moved to another time
		}
	}
	return nil, nil
}

// HasCancelled tells whether my calendars still have what a cancellation
// calls off.
func (c *Client) HasCancelled(ctx context.Context, calendars []Calendar, inv *ical.Calendar) (bool, error) {
	o, err := c.cancelled(ctx, calendars, inv)
	return o != nil, err
}

// DropCancelled takes what a cancellation calls off out of my calendars: an
// event, or the dates of a series it names.
func (c *Client) DropCancelled(ctx context.Context, calendars []Calendar, inv *ical.Calendar) error {
	o, err := c.cancelled(ctx, calendars, inv)
	if err != nil {
		return err
	}
	if o == nil {
		return ErrGone
	}
	whole, dates := split(inv)
	if whole != nil {
		return c.Delete(ctx, o.path)
	}
	for _, d := range dates {
		if err := c.DeleteOccurrence(ctx, o.path, dateOf(d), ScopeThis); err != nil {
			return err
		}
	}
	return nil
}

// callLinks are where calendars keep a video call's address.
var callLinks = []string{"X-GOOGLE-CONFERENCE", "X-MICROSOFT-SKYPETEAMSMEETINGURL", "X-MICROSOFT-ONLINEMEETINGCONFLINK"}

// linkOf is an event's link to open: its URL, or its video call's.
func linkOf(comp *ical.Component) string {
	for _, name := range append([]string{ical.PropURL}, callLinks...) {
		if p := comp.Props.Get(name); p != nil && webLink(strings.TrimSpace(p.Value)) {
			return strings.TrimSpace(p.Value)
		}
	}
	return ""
}
