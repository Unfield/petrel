package cal

import (
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-ical"
)

// NoReminder removes an event's reminders when saving it.
const NoReminder = -1

// Reminder returns how many minutes before an event's start its first
// reminder (VALARM) goes off, or nil without one. Reminders set to a fixed
// time or relative to the end, which Petrel doesn't edit, count as none.
func Reminder(comp *ical.Component) *int {
	for _, ch := range comp.Children {
		if ch.Name != ical.CompAlarm {
			continue
		}
		p := ch.Props.Get(ical.PropTrigger)
		if p == nil || p.ValueType() == ical.ValueDateTime || strings.EqualFold(p.Params.Get(ical.ParamRelated), "END") {
			continue
		}
		d, err := p.Duration()
		if err != nil || d > 0 {
			continue
		}
		m := int(-d / time.Minute)
		return &m
	}
	return nil
}

// SetReminder gives an event one reminder, minutes before it starts, in
// place of the ones it had; NoReminder removes them.
func SetReminder(comp *ical.Component, minutes int, title string) {
	var keep []*ical.Component
	for _, ch := range comp.Children {
		if ch.Name != ical.CompAlarm {
			keep = append(keep, ch)
		}
	}
	comp.Children = keep
	if minutes < 0 {
		return
	}
	a := ical.NewComponent(ical.CompAlarm)
	a.Props.SetText(ical.PropAction, "DISPLAY")
	if title == "" {
		title = "Reminder"
	}
	a.Props.SetText(ical.PropDescription, title)
	tp := ical.NewProp(ical.PropTrigger)
	tp.SetValueType(ical.ValueDuration)
	tp.Value = before(minutes)
	a.Props.Set(tp)
	comp.Children = append(comp.Children, a)
}

// before writes a reminder's trigger as calendar apps do: -PT15M, -PT1H, -P1D.
func before(minutes int) string {
	switch {
	case minutes == 0:
		return "PT0S"
	case minutes%1440 == 0:
		return "-P" + strconv.Itoa(minutes/1440) + "D"
	case minutes%60 == 0:
		return "-PT" + strconv.Itoa(minutes/60) + "H"
	}
	return "-PT" + strconv.Itoa(minutes) + "M"
}
