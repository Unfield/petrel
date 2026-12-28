package cal

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-ical"
	"github.com/teambition/rrule-go"
)

// Rule is how a series repeats, as far as Petrel's editor can say it:
// every two weeks on Tuesday and Thursday, the last Friday of each month,
// until a day or a number of times.
type Rule struct {
	Freq     string `json:"freq" validate:"required,oneof=daily|weekly|monthly|yearly"`
	Interval int    `json:"interval" validate:"min=1,max=99"`
	// Days are a weekly series' weekdays, Monday being 0; none means the
	// weekday it starts on.
	Days []int `json:"days,omitempty" validate:"max=7"`
	// Nth is for a monthly series on the nth such weekday (-1 the last)
	// instead of the day of the month; the start says which weekday.
	Nth int `json:"nth,omitempty" validate:"min=-1,max=5"`
	// Until is the last day, as 2027-03-31; Count how many times. At most
	// one of them is set.
	Until string `json:"until,omitempty" validate:"max=10"`
	Count int    `json:"count,omitempty" validate:"min=0,max=999"`
}

var (
	freqs = map[string]rrule.Frequency{"daily": rrule.DAILY, "weekly": rrule.WEEKLY, "monthly": rrule.MONTHLY, "yearly": rrule.YEARLY}
	week  = []rrule.Weekday{rrule.MO, rrule.TU, rrule.WE, rrule.TH, rrule.FR, rrule.SA, rrule.SU}
)

const dayLayout = "2006-01-02"

func weekday(t time.Time) int { return (int(t.Weekday()) + 6) % 7 }

// bare takes out what a rule only repeats of its start, as some calendars
// write it: monthly on the 15th for a series that begins on a 15th.
func bare(opt *rrule.ROption, start time.Time) {
	if (opt.Freq == rrule.MONTHLY || opt.Freq == rrule.YEARLY && len(opt.Bymonth) > 0) && slices.Equal(opt.Bymonthday, []int{start.Day()}) {
		opt.Bymonthday = nil
	}
	if opt.Freq == rrule.YEARLY && len(opt.Bymonthday) == 0 && slices.Equal(opt.Bymonth, []int{int(start.Month())}) {
		opt.Bymonth = nil
	}
}

// readRule is the series' rule, or nil for one the editor can't say.
func readRule(master *ical.Component) *Rule {
	opt, err := master.Props.RecurrenceRule()
	if err != nil || opt == nil {
		return nil
	}
	first := master.Props.Get(ical.PropDateTimeStart)
	start, ok := instant(first)
	if !ok {
		return nil
	}
	loc := time.UTC
	if !isDate(first) {
		loc = zoneOf(master, "")
	}
	start = start.In(loc)
	bare(opt, start)
	if len(opt.Bymonthday)+len(opt.Bymonth)+len(opt.Byyearday)+len(opt.Byweekno)+len(opt.Bysetpos)+len(opt.Byhour)+len(opt.Byminute)+len(opt.Bysecond)+len(opt.Byeaster) > 0 {
		return nil
	}
	r := &Rule{Interval: max(1, opt.Interval), Count: opt.Count}
	for name, f := range freqs {
		if f == opt.Freq {
			r.Freq = name
		}
	}
	switch {
	case r.Freq == "" || r.Interval > 99 || r.Count > 999:
		return nil
	case len(opt.Byweekday) == 0:
	case opt.Freq == rrule.WEEKLY:
		for _, d := range opt.Byweekday {
			if d.N() != 0 {
				return nil
			}
			r.Days = append(r.Days, d.Day())
		}
		slices.Sort(r.Days)
	case opt.Freq == rrule.MONTHLY && len(opt.Byweekday) == 1:
		d := opt.Byweekday[0]
		if d.N() == 0 || d.N() < -1 || d.N() > 5 || d.Day() != weekday(start) {
			return nil
		}
		r.Nth = d.N()
	default:
		return nil
	}
	if !opt.Until.IsZero() {
		until := opt.Until
		if p := master.Props.Get(ical.PropRecurrenceRule); strings.Contains(p.Value, opt.Until.Format("20060102T150405")) {
			until = until.In(loc)
		}
		r.Until = until.Format(dayLayout)
	}
	return r
}

// option is the rule for a series that starts then, on the zone's clock.
func (r Rule) option(start time.Time, date bool, loc *time.Location) *rrule.ROption {
	if date {
		loc = time.UTC
	}
	start = start.In(loc)
	opt := &rrule.ROption{Freq: freqs[r.Freq], Count: r.Count}
	if r.Interval > 1 {
		opt.Interval = r.Interval
	}
	switch r.Freq {
	case "weekly":
		// The weekday it starts on alone is what weekly means.
		if len(r.Days) > 1 || len(r.Days) == 1 && r.Days[0] != weekday(start) {
			for d := range week {
				if slices.Contains(r.Days, d) {
					opt.Byweekday = append(opt.Byweekday, week[d])
				}
			}
		}
	case "monthly":
		if r.Nth != 0 {
			opt.Byweekday = []rrule.Weekday{week[weekday(start)].Nth(r.Nth)}
		}
	}
	if day, err := time.Parse(dayLayout, r.Until); err == nil {
		opt.Count = 0
		// Never before the start: the series would have no day at all.
		if first := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC); day.Before(first) {
			day = first
		}
		opt.Until = day
		if !date {
			opt.Until = time.Date(day.Year(), day.Month(), day.Day(), 23, 59, 59, 0, loc).UTC()
		}
	}
	return opt
}

// recurrences are the dates of a series, read on the server's clock. A
// series of days ends with its last day there too: read as midnight UTC,
// it would end the day before west of Greenwich.
func recurrences(comp *ical.Component) (*rrule.Set, error) {
	if p := comp.Props.Get(ical.PropRecurrenceRule); p != nil && isDate(comp.Props.Get(ical.PropDateTimeStart)) {
		if opt, err := comp.Props.RecurrenceRule(); err == nil && opt != nil && !opt.Until.IsZero() {
			u := opt.Until.UTC()
			opt.Until = time.Date(u.Year(), u.Month(), u.Day(), 23, 59, 59, 0, time.Local).UTC()
			props := maps.Clone(comp.Props)
			comp = &ical.Component{Name: comp.Name, Props: props, Children: comp.Children}
			setRule(comp, opt, false)
		}
	}
	return comp.RecurrenceSet(time.Local)
}

// setRule writes a rule; a series of days ends on a day.
func setRule(comp *ical.Component, opt *rrule.ROption, date bool) {
	p := ical.NewProp(ical.PropRecurrenceRule)
	p.SetValueType(ical.ValueRecurrence)
	p.Value = opt.RRuleString()
	if date && !opt.Until.IsZero() {
		p.Value = strings.Replace(p.Value, opt.Until.Format("20060102T150405Z"), opt.Until.Format("20060102"), 1)
	}
	comp.Props.Set(p)
}
