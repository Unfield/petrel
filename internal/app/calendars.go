package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/cal"
)

// CalendarLook is how the user has a calendar in Petrel, whatever its server
// says: for calendars others share, and for names and colours the server
// can't keep.
type CalendarLook struct {
	Name  string `json:"name,omitempty"`
	Color string `json:"color,omitempty"`
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// looks are the user's calendar looks, by the calendar's global ID.
func (m *MailAccounts) looks(ctx context.Context, userID int64) map[string]CalendarLook {
	var p struct {
		Calendars map[string]CalendarLook `json:"calendars"`
	}
	_ = json.Unmarshal([]byte(m.Prefs(ctx, userID)), &p)
	return p.Calendars
}

func (l CalendarLook) on(v *CalendarView) {
	if l.Name != "" {
		v.Name = l.Name
	}
	if hexColor.MatchString(l.Color) {
		v.Color = l.Color
	}
}

// CreateCalendar adds a calendar to a mailbox's calendars. It reports
// whether the server keeps its colour; if not, the page does.
func (m *MailAccounts) CreateCalendar(ctx context.Context, userID, account int64, name, color string) (string, bool, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", false, kit.Error(http.StatusBadRequest, tr(ctx, "e.calName"))
	}
	client, _, err := m.calClient(ctx, userID, account)
	if err != nil {
		return "", false, calError(ctx, err)
	}
	path, err := client.CreateCalendar(ctx, name)
	if errors.Is(err, cal.ErrNotOffered) {
		return "", false, kit.Error(http.StatusConflict, tr(ctx, "e.calNoNew"))
	}
	if err != nil {
		return "", false, calError(ctx, err)
	}
	kept := hexColor.MatchString(color) && client.ColorCalendar(ctx, path, color) == nil
	forgetCalendars(account)
	return GlobalID(account, path), kept, nil
}

// ChangeCalendar gives a calendar another name or colour on its server. It
// reports false when that isn't possible, for the page to keep it in Petrel.
func (m *MailAccounts) ChangeCalendar(ctx context.Context, userID int64, id, name, color string) (bool, error) {
	account, path, ok := SplitID(id)
	if !ok {
		return false, kit.NotFound()
	}
	name = strings.TrimSpace(name)
	if name == "" && !hexColor.MatchString(color) {
		return false, kit.Error(http.StatusBadRequest, tr(ctx, "e.calName"))
	}
	client, cals, err := m.calClient(ctx, userID, account)
	if err != nil {
		return false, calError(ctx, err)
	}
	if !slices.ContainsFunc(cals, func(c cal.Calendar) bool { return c.ID == path }) {
		return false, kit.NotFound()
	}
	if cal.IsShared(path) { // its owner's to change; everyone has their own look
		return false, nil
	}
	if name != "" {
		err = client.RenameCalendar(ctx, path, name)
	} else {
		err = client.ColorCalendar(ctx, path, color)
	}
	if errors.Is(err, cal.ErrNotOffered) {
		return false, nil
	}
	if err != nil {
		return false, calError(ctx, err)
	}
	forgetCalendars(account)
	return true, nil
}

// DeleteCalendar removes one of the user's own calendars, with everything in
// it. The last one of a mailbox stays: new events need a place.
func (m *MailAccounts) DeleteCalendar(ctx context.Context, userID int64, id string) error {
	account, path, ok := SplitID(id)
	if !ok {
		return kit.NotFound()
	}
	client, cals, err := m.calClient(ctx, userID, account)
	if err != nil {
		return calError(ctx, err)
	}
	own := slices.DeleteFunc(slices.Clone(cals), func(c cal.Calendar) bool { return cal.IsShared(c.ID) })
	// Only a calendar in the list: the path must not name an event or the
	// home of them all.
	if !slices.ContainsFunc(own, func(c cal.Calendar) bool { return c.ID == path }) {
		return kit.NotFound()
	}
	if len(own) == 1 {
		return kit.Error(http.StatusConflict, tr(ctx, "e.calLast"))
	}
	err = client.DeleteCalendar(ctx, path)
	if errors.Is(err, cal.ErrNotOffered) {
		return kit.Error(http.StatusConflict, tr(ctx, "e.calNoDelete"))
	}
	if err != nil {
		return calError(ctx, err)
	}
	forgetCalendars(account)
	return nil
}
