package cal

import (
	"strings"

	"github.com/emersion/go-ical"
)

// PropColor is an event's own colour, by its CSS name (RFC 7986).
const PropColor = "COLOR"

// Tint is an event's own colour, a CSS name such as "seagreen", or "" where
// it has its calendar's.
func Tint(comp *ical.Component) string {
	v, _ := comp.Props.Text(PropColor)
	v = strings.ToLower(strings.TrimSpace(v))
	if len(v) > 30 || strings.Trim(v, "abcdefghijklmnopqrstuvwxyz") != "" {
		return ""
	}
	return v
}

// SetTint gives an event its own colour, or its calendar's again with "".
func SetTint(comp *ical.Component, name string) {
	setOptional(comp, PropColor, name)
}

// IsCancelled reports whether an event is called off, but still kept.
func IsCancelled(comp *ical.Component) bool {
	v, _ := comp.Props.Text(ical.PropStatus)
	return strings.EqualFold(strings.TrimSpace(v), "CANCELLED")
}
