package cal

import (
	"errors"
	"fmt"
	"iter"
	"slices"
	"time"

	"github.com/emersion/go-ical"
	"github.com/teambition/rrule-go"
)

// The dates of a series. Rules come from strangers, in invitations and in
// calendars subscribed to, and the library works through whatever it is
// told: some rules never end, others make millions of dates. So a rule is
// looked at before it is used, and then followed only so far.

const (
	maxSteps    = 500_000 // dates passed in one series
	maxShown    = 2000    // of one series at once
	maxExpand   = 3 * time.Second
	maxList     = 400
	maxInterval = 10_000
	maxPerDay   = 48
)

var errRule = errors.New("cal: a rule that isn't followed")

// lastYear is when a series without an end stops: the library's own end
// comes 292 years after the start, before today for a birthday in 1604.
var lastYear = time.Date(9998, 1, 1, 0, 0, 0, 0, time.UTC)

// followable reports whether a rule can be worked through in good time.
func followable(o *rrule.ROption) bool {
	if o.Interval < 0 || o.Interval > maxInterval || o.Count < 0 {
		return false
	}
	for _, l := range [][]int{o.Bysetpos, o.Bymonth, o.Bymonthday, o.Byyearday, o.Byweekno, o.Byhour, o.Byminute, o.Bysecond, o.Byeaster} {
		if len(l) > maxList {
			return false
		}
	}
	if len(o.Byweekday) > maxList {
		return false
	}
	perDay := max(1, len(o.Byhour)) * max(1, len(o.Byminute)) * max(1, len(o.Bysecond))
	switch {
	case o.Freq == rrule.SECONDLY, o.Freq == rrule.MINUTELY:
		return false
	case o.Freq == rrule.HOURLY && (perDay > 1 || len(o.Byhour)+len(o.Byminute)+len(o.Bysecond)+len(o.Bysetpos) > 0):
		return false
	case perDay > maxPerDay:
		return false
	}
	for _, d := range o.Byeaster { // days the library has no room for
		if d < -80 || d > 240 {
			return false
		}
	}
	return happens(o)
}

// happens reports whether any day at all fits a rule: for February 30 the
// library would look until the year 9999. The calendar repeats every 28
// years; where weeks start is left open.
func happens(o *rrule.ROption) bool {
	if len(o.Bymonth)+len(o.Bymonthday)+len(o.Byyearday)+len(o.Byweekno)+len(o.Byweekday) == 0 {
		return true
	}
	for d := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC); d.Year() < 2028; d = d.AddDate(0, 0, 1) {
		if len(o.Bymonth) > 0 && !slices.Contains(o.Bymonth, int(d.Month())) {
			continue
		}
		inMonth := time.Date(d.Year(), d.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
		inYear := time.Date(d.Year(), 12, 31, 0, 0, 0, 0, time.UTC).YearDay()
		if len(o.Bymonthday) > 0 && !slices.Contains(o.Bymonthday, d.Day()) && !slices.Contains(o.Bymonthday, d.Day()-inMonth-1) {
			continue
		}
		if len(o.Byyearday) > 0 && !slices.Contains(o.Byyearday, d.YearDay()) && !slices.Contains(o.Byyearday, d.YearDay()-inYear-1) {
			continue
		}
		if len(o.Byweekno) > 0 && !slices.ContainsFunc(o.Byweekno, func(n int) bool {
			_, w := d.ISOWeek()
			if n < 0 {
				n += 53
			}
			off := (n - w + 53) % 53
			return off <= 2 || off >= 51
		}) {
			continue
		}
		if len(o.Byweekday) > 0 && !slices.ContainsFunc(o.Byweekday, func(w rrule.Weekday) bool {
			if w.Day() != weekday(d) {
				return false
			}
			n, day, of := w.N(), d.Day(), inMonth
			if n == 0 || o.Freq > rrule.MONTHLY {
				return true
			}
			if o.Freq == rrule.YEARLY && len(o.Bymonth) == 0 {
				day, of = d.YearDay(), inYear
			}
			return n == (day-1)/7+1 || n == -((of-day)/7+1)
		}) {
			continue
		}
		return true
	}
	return false
}

// newRule builds a rule that starts then, if it can be followed.
func newRule(opt rrule.ROption, start time.Time) (*rrule.RRule, error) {
	if !followable(&opt) {
		return nil, errRule
	}
	opt.Dtstart = start
	if opt.Until.IsZero() || opt.Until.After(lastYear) {
		opt.Until = lastYear
	}
	return rrule.NewRRule(opt)
}

// follow gives a series' dates in order, as far as it is followed.
func follow(iterator func() rrule.Next) iter.Seq[time.Time] {
	return func(yield func(time.Time) bool) {
		var next rrule.Next
		// A rule the library stumbles over ends there, not the server.
		step := func() (t time.Time, ok bool) {
			defer func() {
				if recover() != nil {
					t, ok = time.Time{}, false
				}
			}()
			if next == nil {
				next = iterator()
			}
			return next()
		}
		for range maxSteps {
			if t, ok := step(); !ok || !yield(t) {
				return
			}
		}
	}
}

// recurrences are the dates of a series, read on the server's clock; nil
// for an event that doesn't repeat. A series of days ends with its last day
// there too: read as midnight UTC, it would end the day before west of
// Greenwich.
func recurrences(comp *ical.Component) (iter.Seq[time.Time], error) {
	opt, err := comp.Props.RecurrenceRule()
	if err != nil || opt == nil {
		return nil, err
	}
	first := comp.Props.Get(ical.PropDateTimeStart)
	if first == nil {
		return nil, errRule
	}
	start, err := first.DateTime(time.Local)
	if err != nil {
		return nil, err
	}
	if isDate(first) && !opt.Until.IsZero() {
		u := opt.Until.UTC()
		opt.Until = time.Date(u.Year(), u.Month(), u.Day(), 23, 59, 59, 0, time.Local).UTC()
	}
	rule, err := newRule(*opt, start)
	if err != nil {
		return nil, err
	}
	set := &rrule.Set{}
	set.RRule(rule)
	set.DTStart(start)
	for name, add := range map[string]func(time.Time){ical.PropExceptionDates: set.ExDate, ical.PropRecurrenceDates: set.RDate} {
		for _, p := range comp.Props[name] {
			t, err := p.DateTime(time.Local)
			if err != nil {
				return nil, fmt.Errorf("cal: %s: %w", name, err)
			}
			add(t)
		}
	}
	return follow(func() rrule.Next { return set.Iterator() }), nil
}
