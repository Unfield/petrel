package cal

import (
	"strings"

	"github.com/emersion/go-ical"
)

// PropPlace marks where its owner works that day, as Google's working
// location: PlaceOffice, PlaceHome or PlaceOther, whose name is the event's
// title. Other calendars show an ordinary all-day event that keeps no time.
const PropPlace = "X-PETREL-PLACE"

// The places of work.
const (
	PlaceOffice = "office"
	PlaceHome   = "home"
	PlaceOther  = "other"
)

// Place reports where an event says its owner works, "" if it is about
// something else.
func Place(comp *ical.Component) string {
	v, _ := comp.Props.Text(PropPlace)
	switch v = strings.ToLower(strings.TrimSpace(v)); v {
	case PlaceOffice, PlaceHome, PlaceOther:
		return v
	}
	return ""
}

// SetPlace makes an event say where its owner works; "" takes that away.
func SetPlace(comp *ical.Component, place string) {
	if place == "" {
		comp.Props.Del(PropPlace)
		return
	}
	comp.Props.SetText(PropPlace, strings.ToUpper(place))
}
