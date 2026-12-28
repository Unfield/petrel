package cal

import (
	"slices"
	"time"

	"github.com/emersion/go-ical"
	"github.com/teambition/rrule-go"
)

// TaskRepeats are how a task can repeat: each time it's done it comes back
// for its next day. "custom" is a rule from another app, which stays.
var TaskRepeats = []string{"daily", "weekdays", "weekly", "monthly", "yearly"}

// taskRule is the rule for a task due on a day. A month without that day
// (the 31st, 29 February) takes its last one.
func taskRule(repeat string, due time.Time) *rrule.ROption {
	upTo := func(day int) (days []int) {
		for d := 28; d <= day; d++ {
			days = append(days, d)
		}
		return days
	}
	switch repeat {
	case "daily":
		return &rrule.ROption{Freq: rrule.DAILY}
	case "weekdays":
		return &rrule.ROption{Freq: rrule.WEEKLY, Byweekday: slices.Clone(week[:5])}
	case "weekly":
		return &rrule.ROption{Freq: rrule.WEEKLY}
	case "monthly":
		if due.Day() > 28 {
			return &rrule.ROption{Freq: rrule.MONTHLY, Bymonthday: upTo(due.Day()), Bysetpos: []int{-1}}
		}
		return &rrule.ROption{Freq: rrule.MONTHLY}
	case "yearly":
		if due.Month() == time.February && due.Day() == 29 {
			return &rrule.ROption{Freq: rrule.YEARLY, Bymonth: []int{2}, Bymonthday: upTo(29), Bysetpos: []int{-1}}
		}
		return &rrule.ROption{Freq: rrule.YEARLY}
	}
	return nil
}

// taskRepeat tells how a task repeats: "" not at all.
func taskRepeat(comp *ical.Component) string {
	if comp.Props.Get(ical.PropRecurrenceRule) == nil {
		return ""
	}
	opt, err := comp.Props.RecurrenceRule()
	if err != nil || opt == nil || opt.Interval > 1 || opt.Count > 0 || !opt.Until.IsZero() {
		return "custom"
	}
	bare := len(opt.Byweekday)+len(opt.Bymonthday)+len(opt.Bymonth)+len(opt.Bysetpos)+len(opt.Byyearday)+len(opt.Byweekno) == 0
	lastDay := len(opt.Bymonthday) > 0 && opt.Bymonthday[0] == 28 && slices.Equal(opt.Bysetpos, []int{-1})
	switch {
	case opt.Freq == rrule.DAILY && bare:
		return "daily"
	case opt.Freq == rrule.WEEKLY && bare:
		return "weekly"
	case opt.Freq == rrule.WEEKLY && len(opt.Byweekday) == 5 && !slices.ContainsFunc(opt.Byweekday, func(d rrule.Weekday) bool { return d.Day() > 4 }):
		return "weekdays"
	case opt.Freq == rrule.MONTHLY && (bare || lastDay):
		return "monthly"
	case opt.Freq == rrule.YEARLY && (bare || lastDay && slices.Equal(opt.Bymonth, []int{2})):
		return "yearly"
	}
	return "custom"
}

// nextDue is the next day of a repeating task done on a day: after the one
// it was due, and after today, so what was missed doesn't pile up. It
// reports false when that was the last time.
func nextDue(comp *ical.Component, due, today time.Time) (time.Time, bool) {
	opt, err := comp.Props.RecurrenceRule()
	if err != nil || opt == nil {
		return time.Time{}, false
	}
	due, today = DayOf(due), DayOf(today)
	rule, err := newRule(*opt, due)
	if err != nil {
		return time.Time{}, false
	}
	after := due
	if today.After(after) {
		after = today
	}
	var next time.Time
	passed := 0
	for d := range follow(rule.Iterator) {
		if d.After(after) {
			next = d
			break
		}
		passed++
	}
	if next.IsZero() {
		return time.Time{}, false
	}
	// So many times: this one, and those passed over, are used up.
	if opt.Count > 0 {
		opt.Count -= passed
		opt.Dtstart = time.Time{}
		setRule(comp, opt, true)
	}
	return next, true
}
