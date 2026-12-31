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

// keepOwn leaves the reminders and the colour as they were set: they are
// mine, not the organizer's.
func keepOwn(comp, was *ical.Component) {
	SetTint(comp, "")
	if was == nil {
		return
	}
	SetTint(comp, Tint(was))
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
	h, err := c.Held(ctx, calendars, inv)
	if err != nil {
		return err
	}
	return c.TakeInto(ctx, calendars, h, inv, me, name, status)
}

// Held is what my calendars had of an invitation's event before I answered.
type Held struct{ o *object }

// Held finds the event of an invitation in my calendars.
func (c *Client) Held(ctx context.Context, calendars []Calendar, inv *ical.Calendar) (Held, error) {
	o, err := c.held(ctx, calendars, uidIn(inv))
	return Held{o}, err
}

// Other is who organizes the event my calendars have, when inv has its ID but
// is from someone else, or "".
func (h Held) Other(inv *ical.Calendar) string {
	if h.o == nil {
		return ""
	}
	if by := organizerOf(h.o.data); !strings.EqualFold(by, organizerOf(inv)) {
		return by
	}
	return ""
}

// Replies tells whether the server itself will mail the organizer when my
// answer to inv is put into the event it has, so that mine isn't a second
// one: servers that schedule do when my status on the whole event changes
// (RFC 6638, 3.2.2), not for one new to them or a single date.
func (c *Client) Replies(ctx context.Context, h Held, inv *ical.Calendar, me, status string) bool {
	if h.o == nil || IsShared(h.o.path) {
		return false // servers don't write in the name of a calendar's owner
	}
	now, _ := split(inv)
	was, _ := split(h.o.data)
	if now == nil || was == nil || over(was) {
		return false
	}
	if p := was.Props.Get(ical.PropOrganizer); p == nil || !byServer(p) {
		return false
	}
	for _, p := range was.Props[ical.PropAttendee] {
		if a := person(&p); strings.EqualFold(a.Email, me) {
			return byServer(&p) && a.Status != status && c.Invites(ctx)
		}
	}
	return false
}

// RepliesTo is Replies for the event at href, answered in the calendar.
func (c *Client) RepliesTo(ctx context.Context, href string, data *ical.Calendar, me, status string) bool {
	return c.Replies(ctx, Held{&object{href, data}}, data, me, status)
}

// byServer: nobody else was put in charge of an organizer's or guest's mail.
func byServer(p *ical.Prop) bool {
	a := p.Params.Get("SCHEDULE-AGENT")
	return a == "" || strings.EqualFold(a, "SERVER")
}

// over: the event ended more than a day ago, and servers stay silent.
func over(comp *ical.Component) bool {
	limit := time.Now().Add(-24 * time.Hour)
	if comp.Props.Get(ical.PropRecurrenceRule) != nil {
		opt, err := comp.Props.RecurrenceRule()
		return err == nil && opt != nil && !opt.Until.IsZero() && opt.Until.Before(limit)
	}
	return read(comp).End.Before(limit)
}

// TakeInto is Take, with the event the calendars have.
func (c *Client) TakeInto(ctx context.Context, calendars []Calendar, h Held, inv *ical.Calendar, me, name, status string) error {
	in, o := Accepted(inv, me, name, status), h.o
	if o == nil {
		for _, ch := range in.Children {
			if ch.Name == ical.CompEvent {
				SetTint(ch, "")
			}
		}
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
		keepOwn(now, was)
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
				keepOwn(d, was)
				o.data.Children = append(o.data.Children, d)
			case sequence(o.data.Children[i]) > sequence(d):
				setMe(o.data.Children[i], me, name, status)
			default:
				keepOwn(d, o.data.Children[i])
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
	if organizerOf(o.data) != organizerOf(inv) {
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
