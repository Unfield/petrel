package cal

import (
	"strings"

	"github.com/emersion/go-ical"
)

// PropBusyStatus is Outlook's busy status; OOF marks an absence. keel-mail
// also reads categories such as "Abwesend" (design-office.md §24.3).
const PropBusyStatus = "X-MICROSOFT-CDO-BUSYSTATUS"

var awayCategories = map[string]bool{
	"abwesend": true, "abwesenheit": true, "urlaub": true,
	"out of office": true, "out-of-office": true, "ooo": true, "vacation": true,
}

// IsAway reports whether an event is marked as out of office.
func IsAway(comp *ical.Component) bool {
	if v, _ := comp.Props.Text(PropBusyStatus); strings.EqualFold(strings.TrimSpace(v), "OOF") {
		return true
	}
	for _, p := range comp.Props.Values(ical.PropCategories) {
		for _, c := range strings.Split(p.Value, ",") {
			if awayCategories[strings.ToLower(strings.TrimSpace(c))] {
				return true
			}
		}
	}
	return false
}

// SetAway marks or unmarks an event as out of office. Unmarking drops the
// OOF status and absence categories and keeps every other category.
func SetAway(comp *ical.Component, away bool) {
	if away {
		comp.Props.SetText(PropBusyStatus, "OOF")
		return
	}
	if v, _ := comp.Props.Text(PropBusyStatus); strings.EqualFold(strings.TrimSpace(v), "OOF") {
		comp.Props.Del(PropBusyStatus)
	}
	var keep []ical.Prop
	for _, p := range comp.Props.Values(ical.PropCategories) {
		var cats []string
		for _, c := range strings.Split(p.Value, ",") {
			if c = strings.TrimSpace(c); c != "" && !awayCategories[strings.ToLower(c)] {
				cats = append(cats, c)
			}
		}
		if len(cats) > 0 {
			p.Value = strings.Join(cats, ",")
			keep = append(keep, p)
		}
	}
	comp.Props.Del(ical.PropCategories)
	for _, p := range keep {
		comp.Props.Add(&p)
	}
}
