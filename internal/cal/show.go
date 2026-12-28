package cal

import (
	"errors"
	"slices"
	"strings"

	"github.com/emersion/go-ical"
)

// How an event shows to people who look for a free time.
const (
	ShowBusy = "busy"
	ShowFree = "free"
)

// ErrPrivate refuses changing a private event in someone else's calendar:
// what it says is not for this account.
var ErrPrivate = errors.New("cal: the event is private")

// Show reports whether an event says that its time is free or busy
// (TRANSP, or Outlook's status), or "" where it says nothing: by the
// standard that is busy.
func Show(comp *ical.Component) string {
	if v, _ := comp.Props.Text(PropBusyStatus); strings.EqualFold(strings.TrimSpace(v), "FREE") {
		return ShowFree
	}
	switch v, _ := comp.Props.Text(ical.PropTransparency); strings.ToUpper(strings.TrimSpace(v)) {
	case "TRANSPARENT":
		return ShowFree
	case "OPAQUE":
		return ShowBusy
	}
	return ""
}

// SetShow makes an event's time free or busy.
func SetShow(comp *ical.Component, show string) {
	v := "OPAQUE"
	if show == ShowFree {
		v = "TRANSPARENT"
	}
	comp.Props.SetText(ical.PropTransparency, v)
	// Outlook's own status would say otherwise; out of office is SetAway's.
	if s, _ := comp.Props.Text(PropBusyStatus); s != "" && !strings.EqualFold(strings.TrimSpace(s), "OOF") {
		comp.Props.Del(PropBusyStatus)
	}
}

// IsPrivate reports whether an event is only for its owner's eyes (CLASS).
func IsPrivate(comp *ical.Component) bool {
	v, _ := comp.Props.Text(ical.PropClass)
	v = strings.TrimSpace(v)
	return strings.EqualFold(v, "PRIVATE") || strings.EqualFold(v, "CONFIDENTIAL")
}

// SetPrivate marks or unmarks an event as private.
func SetPrivate(comp *ical.Component, private bool) {
	switch {
	case !private:
		comp.Props.Del(ical.PropClass)
	case !IsPrivate(comp):
		comp.Props.SetText(ical.PropClass, "PRIVATE")
	}
}

// locked reports whether an event in someone else's calendar is private,
// or any single date of it.
func locked(href string, data *ical.Calendar) bool {
	return IsShared(href) && slices.ContainsFunc(data.Children, func(ch *ical.Component) bool {
		return ch.Name == ical.CompEvent && IsPrivate(ch)
	})
}

// Veil leaves of an event only when it is.
func (e *Event) Veil(title string) {
	*e = Event{Href: e.Href, Calendar: e.Calendar, UID: e.UID, Title: title, Start: e.Start, End: e.End, AllDay: e.AllDay,
		Occurrence: e.Occurrence, Exception: e.Exception, Repeat: e.Repeat, Rule: e.Rule, Away: e.Away, Show: e.Show, Private: true}
}
