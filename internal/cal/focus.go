package cal

import (
	"strings"

	"github.com/emersion/go-ical"
)

// PropFocus marks focus time: an event during which Petrel holds back the
// notifications of new mail. Other calendars show an ordinary busy event.
const PropFocus = "X-PETREL-FOCUS"

// IsFocus reports whether an event is focus time.
func IsFocus(comp *ical.Component) bool {
	v, _ := comp.Props.Text(PropFocus)
	return strings.EqualFold(strings.TrimSpace(v), "TRUE")
}

// SetFocus marks or unmarks an event as focus time.
func SetFocus(comp *ical.Component, on bool) {
	if on {
		comp.Props.SetText(PropFocus, "TRUE")
	} else {
		comp.Props.Del(PropFocus)
	}
}
