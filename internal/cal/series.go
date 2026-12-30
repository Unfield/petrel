package cal

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-ical"
	"github.com/teambition/rrule-go"
)

// A repeating event is one object: the series, and for each occurrence
// that differs an exception of its own (RECURRENCE-ID); the ones left out
// are dates on the series (EXDATE).

// ErrRule: the series repeats by a rule that can't be moved to other days.
var ErrRule = errors.New("cal: this series' days can't be changed here")

// What of a series a change is for.
const (
	ScopeAll       = ""          // every occurrence
	ScopeThis      = "this"      // the one named
	ScopeFollowing = "following" // it and the later ones
)

// instant is the time a property names, dates as midnight UTC.
func instant(p *ical.Prop) (time.Time, bool) {
	if p == nil {
		return time.Time{}, false
	}
	t, err := p.DateTime(time.Local)
	if err != nil {
		return time.Time{}, false
	}
	if isDate(p) {
		t = DayOf(t)
	}
	return t, true
}

func isDate(p *ical.Prop) bool { return p != nil && p.ValueType() == ical.ValueDate }

// zoneOf is the zone the series keeps its clock times in, else the
// caller's, else UTC.
func zoneOf(master *ical.Component, zone string) *time.Location {
	if master != nil {
		if p := master.Props.Get(ical.PropDateTimeStart); p != nil {
			if id := p.Params.Get(ical.PropTimezoneID); id != "" {
				if loc, err := time.LoadLocation(id); err == nil {
					return loc
				}
			}
		}
	}
	if zone != "" && zone != "Local" {
		if loc, err := time.LoadLocation(zone); err == nil {
			return loc
		}
	}
	return time.UTC
}

// timeProp is a DTSTART, RECURRENCE-ID or EXDATE for t: a date, or a time
// on the zone's clock.
func timeProp(name string, t time.Time, date bool, loc *time.Location) *ical.Prop {
	p := ical.NewProp(name)
	if date {
		p.SetDate(t.UTC())
	} else {
		p.SetDateTime(t.In(loc))
	}
	return p
}

// split finds a calendar object's series and its exceptions.
func split(data *ical.Calendar) (master *ical.Component, exceptions []*ical.Component) {
	for _, ch := range data.Children {
		if ch.Name != ical.CompEvent {
			continue
		}
		if ch.Props.Get(ical.PropRecurrenceID) != nil {
			exceptions = append(exceptions, ch)
		} else {
			master = ch
		}
	}
	return master, exceptions
}

// splitDates gives each date left out of a series, or added to it, a
// property of its own: some calendars write several into one, which the
// iCalendar reader refuses.
func splitDates(comp *ical.Component) {
	for _, name := range []string{ical.PropExceptionDates, ical.PropRecurrenceDates} {
		old := comp.Props[name]
		if !slices.ContainsFunc(old, func(p ical.Prop) bool { return strings.Contains(p.Value, ",") }) {
			continue
		}
		var out []ical.Prop
		for _, p := range old {
			for _, v := range strings.Split(p.Value, ",") {
				if v = strings.TrimSpace(v); v == "" {
					continue
				}
				one := p
				one.Params = cloneParams(p.Params)
				one.Value = v
				out = append(out, one)
			}
		}
		comp.Props[name] = out
	}
}

// readableDates is splitDates for showing a series: a date nobody can read
// is dropped, not the series, and of an added period its start counts.
func readableDates(comp *ical.Component) {
	splitDates(comp)
	for _, name := range []string{ical.PropExceptionDates, ical.PropRecurrenceDates} {
		var out []ical.Prop
		for _, p := range comp.Props[name] {
			if start, _, period := strings.Cut(p.Value, "/"); period {
				p.Value = start
				p.Params = cloneParams(p.Params)
				p.Params.Del(ical.ParamValue)
			}
			if _, err := p.DateTime(time.Local); err == nil {
				out = append(out, p)
			}
		}
		comp.Props[name] = out
	}
}

// nearest is the series' occurrence closest to t.
func nearest(master *ical.Component, t time.Time) (time.Time, bool) {
	dates, err := recurrences(master)
	if err != nil || dates == nil {
		return time.Time{}, false
	}
	date := isDate(master.Props.Get(ical.PropDateTimeStart))
	if date { // dates are read on the server's clock
		t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
	}
	var before, after time.Time
	for d := range dates {
		if !d.After(t) {
			before = d
		}
		if !d.Before(t) {
			after = d
			break
		}
	}
	best := before
	if before.IsZero() || !after.IsZero() && after.Sub(t) < t.Sub(before) {
		best = after
	}
	if date {
		best = DayOf(best)
	}
	return best, !best.IsZero()
}

// exception is the occurrence's own event in data, made from the series
// when it has none yet.
func exception(data *ical.Calendar, master *ical.Component, exceptions []*ical.Component, at time.Time, loc *time.Location) *ical.Component {
	for _, x := range exceptions {
		if t, ok := instant(x.Props.Get(ical.PropRecurrenceID)); ok && t.Equal(at) {
			return x
		}
	}
	x := ical.NewComponent(ical.CompEvent)
	for name, props := range master.Props {
		switch name {
		case ical.PropRecurrenceRule, ical.PropRecurrenceDates, ical.PropExceptionDates, "EXRULE":
			continue
		}
		for _, p := range props {
			p.Params = cloneParams(p.Params)
			x.Props[name] = append(x.Props[name], p)
		}
	}
	for _, ch := range master.Children {
		c := ical.NewComponent(ch.Name)
		for name, props := range ch.Props {
			for _, p := range props {
				p.Params = cloneParams(p.Params)
				c.Props[name] = append(c.Props[name], p)
			}
		}
		x.Children = append(x.Children, c)
	}
	x.Props.Set(timeProp(ical.PropRecurrenceID, at, isDate(master.Props.Get(ical.PropDateTimeStart)), loc))
	data.Children = append(data.Children, x)
	return x
}

func cloneParams(in ical.Params) ical.Params {
	out := ical.Params{}
	for k, v := range in {
		out[k] = slices.Clone(v)
	}
	return out
}

func uidOf(comp *ical.Component) string {
	uid, _ := comp.Props.Text(ical.PropUID)
	return uid
}

// following makes data the part of a series from the occurrence at on, as a
// series of its own: with the rest of its dates, and what was changed or
// left out among them.
func following(data *ical.Calendar, master *ical.Component, exceptions []*ical.Component, at time.Time) (*ical.Component, []*ical.Component, error) {
	opt, err := master.Props.RecurrenceRule()
	if err != nil {
		return nil, nil, err
	}
	first := master.Props.Get(ical.PropDateTimeStart)
	date, loc := isDate(first), zoneOf(master, "")
	start, _ := instant(first)
	when := func(t time.Time) time.Time { // as instant reads it
		if date {
			return DayOf(t)
		}
		return t
	}
	if opt.Count > 0 {
		from, err := first.DateTime(time.Local)
		if err != nil {
			return nil, nil, err
		}
		rule, err := newRule(*opt, from)
		if err != nil {
			return nil, nil, err
		}
		left := opt.Count
		for d := range follow(func() rrule.Next { return rule.Iterator() }) {
			if !when(d).Before(at) {
				break
			}
			left--
		}
		opt.Count = max(left, 1)
		setRule(master, opt, date)
	}
	length := time.Duration(0)
	if end, ok := instant(master.Props.Get(ical.PropDateTimeEnd)); ok {
		length = end.Sub(start)
	}
	master.Props.Set(timeProp(ical.PropDateTimeStart, at, date, loc))
	if master.Props.Get(ical.PropDateTimeEnd) != nil {
		master.Props.Set(timeProp(ical.PropDateTimeEnd, at.Add(length), date, loc))
	}
	for _, name := range []string{ical.PropExceptionDates, ical.PropRecurrenceDates} {
		master.Props[name] = slices.DeleteFunc(master.Props[name], func(p ical.Prop) bool {
			t, ok := instant(&p)
			return ok && t.Before(at)
		})
	}
	early := func(x *ical.Component) bool {
		t, ok := instant(x.Props.Get(ical.PropRecurrenceID))
		return ok && t.Before(at)
	}
	data.Children = slices.DeleteFunc(data.Children, func(ch *ical.Component) bool { return ch.Name == ical.CompEvent && early(ch) })
	exceptions = slices.DeleteFunc(slices.Clone(exceptions), early)
	uid := newUID()
	for _, ch := range append([]*ical.Component{master}, exceptions...) {
		ch.Props.SetText(ical.PropUID, uid)
		ch.Props.Del(ical.PropSequence)
		// It is a new invitation to everyone but whoever sends it.
		var me *Person
		if p := ch.Props.Get(ical.PropOrganizer); p != nil {
			me = person(p)
		}
		for i := range ch.Props[ical.PropAttendee] {
			p := &ch.Props[ical.PropAttendee][i]
			if who := person(p); me == nil || who == nil || who.Email != me.Email {
				p.Params.Set(ical.ParamParticipationStatus, "NEEDS-ACTION")
			}
		}
	}
	return master, exceptions, nil
}

// Restore puts a series back as Saved.Before had it, and takes away the one
// split off from it, if there is one.
func (c *Client) Restore(ctx context.Context, href string, before []byte, split string) error {
	was, err := Decode(before)
	if err != nil {
		return ErrGone
	}
	now, err := c.get(ctx, href)
	if err != nil {
		return ErrGone
	}
	if locked(href, now) {
		return ErrPrivate
	}
	uid, seq := "", 0
	for _, ch := range now.Children {
		if ch.Name == ical.CompEvent {
			uid, seq = uidOf(ch), max(seq, sequence(ch))
		}
	}
	for _, ch := range was.Children {
		if ch.Name != ical.CompEvent {
			continue
		}
		if uidOf(ch) != uid {
			return ErrGone
		}
		// The newest of all, or those invited would keep the change.
		p := ical.NewProp(ical.PropSequence)
		p.Value = strconv.Itoa(seq + 1)
		ch.Props.Set(p)
	}
	if err := c.PutAt(ctx, href, was); err != nil {
		return err
	}
	if split != "" && split != href {
		return c.Delete(ctx, split)
	}
	return nil
}

// shift moves the series so that its occurrence at from starts at to: the
// series' start, the dates left out, and which occurrence each exception
// stands for, on the zone's clock. It gives back the series' new start.
func shift(master *ical.Component, exceptions []*ical.Component, from, to time.Time, date bool, loc *time.Location) (time.Time, error) {
	if date {
		loc = time.UTC
	}
	f, t := from.In(loc), to.In(loc)
	days := int(time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC).Sub(time.Date(f.Year(), f.Month(), f.Day(), 0, 0, 0, 0, time.UTC)).Hours() / 24)
	minutes := (t.Hour()*60 + t.Minute()) - (f.Hour()*60 + f.Minute())
	move := func(x time.Time) time.Time {
		x = x.In(loc)
		return time.Date(x.Year(), x.Month(), x.Day()+days, x.Hour(), x.Minute()+minutes, x.Second(), 0, loc)
	}
	start, _ := instant(master.Props.Get(ical.PropDateTimeStart))
	if days != 0 {
		if err := shiftRule(master, days, start.In(loc), move(start), date); err != nil {
			return time.Time{}, err
		}
	}
	for i, p := range master.Props[ical.PropExceptionDates] {
		if x, ok := instant(&p); ok {
			master.Props[ical.PropExceptionDates][i] = *timeProp(ical.PropExceptionDates, move(x), date, loc)
		}
	}
	for _, e := range exceptions {
		if x, ok := instant(e.Props.Get(ical.PropRecurrenceID)); ok {
			e.Props.Set(timeProp(ical.PropRecurrenceID, move(x), date, loc))
		}
	}
	return move(start), nil
}

// shiftRule moves a rule's days along: weekdays by as many days, the nth
// weekday of a month to the one it starts on now, and rules that go by the
// start need nothing. Others stay as they are, so the change is refused.
func shiftRule(master *ical.Component, days int, was, start time.Time, date bool) error {
	opt, err := master.Props.RecurrenceRule()
	if err != nil || opt == nil {
		return nil
	}
	bare(opt, was)
	if len(opt.Bymonthday)+len(opt.Bymonth)+len(opt.Byyearday)+len(opt.Byweekno)+len(opt.Bysetpos) > 0 {
		return ErrRule
	}
	switch {
	case len(opt.Byweekday) == 0:
	case opt.Freq == rrule.WEEKLY:
		for i, d := range opt.Byweekday {
			opt.Byweekday[i] = week[((d.Day()+days)%7+7)%7]
		}
	case opt.Freq == rrule.MONTHLY && len(opt.Byweekday) == 1 && opt.Byweekday[0].N() != 0:
		n := (start.Day()-1)/7 + 1
		if last := start.AddDate(0, 0, 7).Month() != start.Month(); last && (n == 5 || opt.Byweekday[0].N() < 0) {
			n = -1
		}
		opt.Byweekday[0] = week[weekday(start)].Nth(n)
	default:
		return ErrRule
	}
	setRule(master, opt, date)
	return nil
}

// DeleteOccurrence leaves one occurrence out of a series, or it and all
// the later ones (scope). Without a scope the whole event goes.
func (c *Client) DeleteOccurrence(ctx context.Context, href string, at time.Time, scope string) error {
	if IsShared(href) {
		if data, err := c.get(ctx, href); err != nil {
			return err
		} else if locked(href, data) {
			return ErrPrivate
		}
	}
	if scope == ScopeAll || at.IsZero() {
		return c.Delete(ctx, href)
	}
	data, err := c.get(ctx, href)
	if err != nil {
		return err
	}
	master, dates := split(data)
	if master == nil && scope == ScopeThis && len(dates) > 1 {
		// Invited to single dates of a series: the others stay.
		data.Children = slices.DeleteFunc(data.Children, func(ch *ical.Component) bool { return ch.Name == ical.CompEvent && dateOf(ch).Equal(at) })
		return c.PutAt(ctx, href, data)
	}
	if master == nil || master.Props.Get(ical.PropRecurrenceRule) == nil {
		return c.Delete(ctx, href)
	}
	splitDates(master)
	first := master.Props.Get(ical.PropDateTimeStart)
	date := isDate(first)
	start, _ := instant(first)
	if scope == ScopeFollowing && !at.After(start) {
		return c.Delete(ctx, href)
	}
	data.Children = slices.DeleteFunc(data.Children, func(ch *ical.Component) bool {
		t, ok := instant(ch.Props.Get(ical.PropRecurrenceID))
		return ch.Name == ical.CompEvent && ok && (t.Equal(at) || scope == ScopeFollowing && t.After(at))
	})
	if scope == ScopeFollowing {
		opt, err := master.Props.RecurrenceRule()
		if err != nil {
			return err
		}
		opt.Count = 0
		if date {
			opt.Until = at.AddDate(0, 0, -1)
		} else {
			opt.Until = at.Add(-time.Second).UTC()
		}
		setRule(master, opt, date)
		master.Props[ical.PropRecurrenceDates] = slices.DeleteFunc(master.Props[ical.PropRecurrenceDates], func(p ical.Prop) bool {
			t, ok := instant(&p)
			return ok && !t.Before(at)
		})
	} else {
		master.Props.Add(timeProp(ical.PropExceptionDates, at, date, zoneOf(master, "")))
	}
	bump(master)
	_, err = c.c.PutCalendarObject(ctx, href, data)
	return err
}

// addZones describes the zones the events' times are in, as iCalendar
// wants it: every change of the clocks from the first event on, for some
// years.
func addZones(data *ical.Calendar) {
	need := map[string]time.Time{}
	have := map[string]bool{}
	for _, ch := range data.Children {
		if ch.Name == ical.CompTimezone {
			id, _ := ch.Props.Text(ical.PropTimezoneID)
			have[id] = true
			continue
		}
		p := ch.Props.Get(ical.PropDateTimeStart)
		if p == nil || p.Params.Get(ical.PropTimezoneID) == "" {
			continue
		}
		id := p.Params.Get(ical.PropTimezoneID)
		if t, ok := instant(p); ok && (need[id].IsZero() || t.Before(need[id])) {
			need[id] = t
		}
	}
	ids := []string{}
	for id := range need {
		if !have[id] {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		if loc, err := time.LoadLocation(id); err == nil {
			data.Children = append([]*ical.Component{timezone(loc, need[id])}, data.Children...)
		}
	}
}

func timezone(loc *time.Location, from time.Time) *ical.Component {
	z := ical.NewComponent(ical.CompTimezone)
	z.Props.SetText(ical.PropTimezoneID, loc.String())
	add := func(at time.Time, before int) {
		name, offset := at.Zone()
		kind := ical.CompTimezoneStandard
		if at.IsDST() {
			kind = ical.CompTimezoneDaylight
		}
		o := ical.NewComponent(kind)
		start := ical.NewProp(ical.PropDateTimeStart)
		// The clock's reading just before the change.
		start.Value = at.UTC().Add(time.Duration(before) * time.Second).Format("20060102T150405")
		o.Props.Set(start)
		for prop, off := range map[string]int{ical.PropTimezoneOffsetFrom: before, ical.PropTimezoneOffsetTo: offset} {
			p := ical.NewProp(prop)
			p.SetValueType(ical.ValueUTCOffset)
			p.Value = time.Unix(0, 0).In(time.FixedZone("", off)).Format("-0700")
			o.Props.Set(p)
		}
		o.Props.SetText(ical.PropTimezoneName, name)
		z.Children = append(z.Children, o)
	}
	t := time.Date(from.Year()-1, 1, 1, 0, 0, 0, 0, time.UTC).In(loc)
	_, off := t.Zone()
	add(t, off)
	for end := t.AddDate(12, 0, 0); ; {
		_, next := t.ZoneBounds()
		if next.IsZero() || next.After(end) {
			return z
		}
		_, before := t.Zone()
		t = next.In(loc)
		add(t, before)
	}
}
