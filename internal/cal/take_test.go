package cal_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-ical"

	"petrel/internal/cal"
)

func TestTake(t *testing.T) {
	ctx := context.Background()
	c, home := connect(t)
	cals, _ := c.Calendars(ctx)
	me := "sam@petrel.test"
	msg := func(method string, lines ...string) *ical.Calendar {
		t.Helper()
		lines = append(lines, "UID:s1", "SUMMARY:Jour fixe", "ORGANIZER:mailto:mia@example.com", "ATTENDEE;PARTSTAT=NEEDS-ACTION:mailto:"+me)
		_, raw, err := cal.ParseInvite([]byte(strings.Replace(ics(vevent(lines...)), "PUBLISH", method, 1)))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	series := func(seq string) *ical.Calendar {
		return msg("REQUEST", "SEQUENCE:"+seq, "DTSTART;TZID=Europe/Berlin:20270301T090000", "DURATION:PT1H", "RRULE:FREQ=WEEKLY;COUNT=4")
	}
	date := func(method string) *ical.Calendar {
		return msg(method, "SEQUENCE:1", "RECURRENCE-ID;TZID=Europe/Berlin:20270308T090000", "DTSTART;TZID=Europe/Berlin:20270309T140000", "DURATION:PT1H")
	}
	berlin, _ := time.LoadLocation("Europe/Berlin")
	show := func() string {
		t.Helper()
		list, err := c.Events(ctx, home, time.Date(2027, 2, 1, 0, 0, 0, 0, berlin), time.Date(2027, 5, 1, 0, 0, 0, 0, berlin))
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, e := range list {
			s := e.Start.In(berlin).Format("2.1. 15h") + " " + e.Attendees[0].Status[:1]
			if e.Reminder != nil {
				s += "!"
			}
			out = append(out, s)
		}
		return strings.Join(out, ", ")
	}
	expect := func(what, want string) {
		t.Helper()
		if got := show(); got != want {
			t.Errorf("%s:\n got %s\nwant %s", what, got, want)
		}
	}
	take := func(inv *ical.Calendar, status string) {
		t.Helper()
		if err := c.Take(ctx, cals, inv, me, "Sam", status); err != nil {
			t.Fatal(err)
		}
	}
	take(series("0"), "DECLINED")
	expect("declined, never there", "")
	take(series("0"), "ACCEPTED")
	expect("accepted", "1.3. 09h A, 8.3. 09h A, 15.3. 09h A, 22.3. 09h A")
	// Only one date moves, the series stays; my reminder too.
	list, _ := c.Events(ctx, home, time.Date(2027, 2, 1, 0, 0, 0, 0, berlin), time.Date(2027, 5, 1, 0, 0, 0, 0, berlin))
	ten := 10
	if _, err := c.Save(ctx, cal.Input{Href: list[0].Href, Calendar: home, Title: "Jour fixe", Start: list[0].Start, End: list[0].End, Occurrence: *list[0].Occurrence, Repeat: "custom", Reminder: &ten}); err != nil {
		t.Fatal(err)
	}
	take(date("REQUEST"), "TENTATIVE")
	moved := "1.3. 09h A!, 9.3. 14h T!, 15.3. 09h A!, 22.3. 09h A!"
	expect("one date moved", moved)
	// The old invitation answered again changes my answer, not the event.
	take(series("0"), "TENTATIVE")
	expect("answered again", strings.ReplaceAll(moved, "A!", "T!"))
	take(series("9"), "DECLINED")
	expect("declined afterwards", strings.NewReplacer("A!", "D!", "T!", "D!").Replace(moved))

	has := func(inv *ical.Calendar) bool {
		t.Helper()
		ok, err := c.HasCancelled(ctx, cals, inv)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	// Someone else can't call it off.
	other := msg("CANCEL", "DTSTART:20270301T080000Z")
	for _, ch := range other.Children {
		if ch.Name == ical.CompEvent {
			ch.Props.Get(ical.PropOrganizer).Value = "mailto:eve@example.com"
		}
	}
	if has(other) || !errors.Is(c.DropCancelled(ctx, cals, other), cal.ErrGone) {
		t.Error("cancelled by someone else")
	}
	if !has(date("CANCEL")) {
		t.Error("the date isn't found")
	}
	if err := c.DropCancelled(ctx, cals, date("CANCEL")); err != nil {
		t.Fatal(err)
	}
	expect("one date cancelled", "1.3. 09h D!, 15.3. 09h D!, 22.3. 09h D!")
	if has(date("CANCEL")) {
		t.Error("the date is still found")
	}
	all := msg("CANCEL", "DTSTART;TZID=Europe/Berlin:20270301T090000")
	if !has(all) {
		t.Error("the series isn't found")
	}
	if err := c.DropCancelled(ctx, cals, all); err != nil {
		t.Fatal(err)
	}
	expect("all cancelled", "")
}

func TestCallLinks(t *testing.T) {
	for line, want := range map[string]string{
		"URL:https://chat.test/a":                                                      "https://chat.test/a",
		"X-GOOGLE-CONFERENCE:https://meet.google.com/abc":                              "https://meet.google.com/abc",
		"X-MICROSOFT-SKYPETEAMSMEETINGURL:https://teams.microsoft.com/l/meetup-join/1": "https://teams.microsoft.com/l/meetup-join/1",
		"URL:javascript:alert(1)":                                                      "",
	} {
		inv, _, err := cal.ParseInvite([]byte(ics(vevent("UID:l", "DTSTART:20270301T080000Z", line))))
		if err != nil || inv.Event.URL != want {
			t.Errorf("%s: %q %v", line, inv.Event.URL, err)
		}
	}
}
