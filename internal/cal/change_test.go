package cal_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-ical"

	"petrel/internal/cal"
)

func TestChanged(t *testing.T) {
	ctx := context.Background()
	c, home := connect(t)
	cals, _ := c.Calendars(ctx)
	me := "sam@petrel.test"
	msg := func(lines ...string) *ical.Calendar {
		t.Helper()
		text := strings.Join(lines, "\n")
		for _, d := range []string{"UID:ch1", "SUMMARY:Plan", "ORGANIZER:mailto:mia@example.com", "ATTENDEE;PARTSTAT=NEEDS-ACTION:mailto:" + me} {
			if name, _, _ := strings.Cut(strings.ReplaceAll(d, ";", ":"), ":"); !strings.Contains("\n"+text, "\n"+name) {
				lines = append(lines, d)
			}
		}
		_, raw, err := cal.ParseInvite([]byte(strings.Replace(ics(vevent(lines...)), "PUBLISH", "REQUEST", 1)))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	held := func(inv *ical.Calendar) cal.Held {
		t.Helper()
		h, err := c.Held(ctx, cals, inv)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	// What an invitation is next to the calendar's event.
	is := func(inv *ical.Calendar) string {
		t.Helper()
		ch := held(inv).Changed(inv)
		switch {
		case ch == nil:
			return "same"
		case !ch.Newer:
			return "old"
		case ch.Moved:
			return "moved"
		}
		return "new"
	}
	expect := func(what, want string, inv *ical.Calendar) {
		t.Helper()
		if got := is(inv); got != want {
			t.Errorf("%s: %s, want %s", what, got, want)
		}
	}
	take := func(inv *ical.Calendar, want string) {
		t.Helper()
		h := held(inv)
		status := h.StatusAfter(h.Changed(inv), inv, me)
		if status != want {
			t.Errorf("status %s, want %s", status, want)
		}
		if err := c.TakeInto(ctx, cals, h, inv, me, "Sam", status); err != nil {
			t.Fatal(err)
		}
		expect("taken", "same", inv)
	}
	first := func() *ical.Calendar { return msg("SEQUENCE:0", "DTSTART:20270301T090000Z", "DURATION:PT1H") }
	expect("not in the calendar", "same", first())
	if err := c.Take(ctx, cals, first(), me, "Sam", "ACCEPTED"); err != nil {
		t.Fatal(err)
	}
	expect("the same again", "same", first())

	moved := func() *ical.Calendar { return msg("SEQUENCE:1", "DTSTART:20270301T140000Z", "DURATION:PT1H") }
	expect("someone else's", "same", msg("SEQUENCE:1", "DTSTART:20270301T140000Z", "ORGANIZER:mailto:eve@example.com"))
	expect("the same version at another time", "same", msg("SEQUENCE:0", "DTSTART:20270301T140000Z", "DURATION:PT1H"))
	expect("moved", "moved", moved())
	take(moved(), "NEEDS-ACTION")
	expect("the first is out of date", "old", first())
	if err := c.Take(ctx, cals, moved(), me, "Sam", "TENTATIVE"); err != nil {
		t.Fatal(err)
	}
	// Another place: my answer stands.
	place := func() *ical.Calendar {
		return msg("SEQUENCE:2", "DTSTART:20270301T140000Z", "DURATION:PT1H", "LOCATION:Room 4")
	}
	expect("another place", "new", place())
	take(place(), "TENTATIVE")
	list, err := c.Events(ctx, home, time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 3, 2, 0, 0, 0, 0, time.UTC))
	if err != nil || len(list) != 1 || list[0].Location != "Room 4" || list[0].Start.UTC().Hour() != 14 || list[0].Attendees[0].Status != "TENTATIVE" {
		t.Fatalf("%+v %v", list, err)
	}
	if !cal.Revised(place()) || cal.Revised(first()) {
		t.Error("revised")
	}

	// One date of a series.
	series := func() *ical.Calendar {
		return msg("UID:ch2", "SEQUENCE:0", "DTSTART:20270401T090000Z", "DURATION:PT1H", "RRULE:FREQ=DAILY;COUNT=3")
	}
	date := func(seq, at string) *ical.Calendar {
		return msg("UID:ch2", "SEQUENCE:"+seq, "RECURRENCE-ID:20270402T090000Z", "DTSTART:20270402T"+at+"0000Z", "DURATION:PT1H")
	}
	if err := c.Take(ctx, cals, series(), me, "Sam", "ACCEPTED"); err != nil {
		t.Fatal(err)
	}
	expect("one date as it was", "same", date("1", "09"))
	expect("one date moved", "moved", date("1", "12"))
	take(date("2", "15"), "NEEDS-ACTION")
	expect("moved before that", "old", date("1", "12"))
	expect("the series again", "same", series())
}

func TestTakeAnswer(t *testing.T) {
	ctx := context.Background()
	c, home := connect(t)
	cals, _ := c.Calendars(ctx)
	object := func(method string, lines ...string) *ical.Calendar {
		t.Helper()
		lines = append(lines, "UID:own1", "SUMMARY:Standup", "ORGANIZER:mailto:sam@petrel.test")
		_, raw, err := cal.ParseInvite([]byte(strings.Replace(ics(vevent(lines...)), "PUBLISH", method, 1)))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	mia := func(status string) string { return "ATTENDEE;PARTSTAT=" + status + ":mailto:mia@example.com" }
	own := object("REQUEST", "SEQUENCE:1", "DTSTART;TZID=Europe/Berlin:20270503T090000", "DURATION:PT1H", "RRULE:FREQ=DAILY;COUNT=3", "ATTENDEE;PARTSTAT=ACCEPTED:mailto:sam@petrel.test", mia("NEEDS-ACTION"))
	if _, err := c.PutRaw(ctx, home, cal.Accepted(own, "sam@petrel.test", "", "ACCEPTED")); err != nil {
		t.Fatal(err)
	}
	show := func() string {
		t.Helper()
		list, err := c.Events(ctx, home, time.Date(2027, 5, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 5, 9, 0, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, e := range list {
			out = append(out, e.Start.UTC().Format("2. 15h")+" "+e.Attendees[1].Status[:1])
		}
		return strings.Join(out, ", ")
	}
	answer := func(what, want string, fresh bool, reply *ical.Calendar) {
		t.Helper()
		h, err := c.Held(ctx, cals, reply)
		if err != nil {
			t.Fatal(err)
		}
		if _, got := h.Answered(reply); got != fresh {
			t.Errorf("%s: fresh %v", what, got)
		}
		if err := c.TakeAnswer(ctx, h, reply); err != nil {
			t.Fatal(what, err)
		}
		if got := show(); got != want {
			t.Errorf("%s: %s, want %s", what, got, want)
		}
	}
	answer("to an earlier version", "3. 07h N, 4. 07h N, 5. 07h N", false, object("REPLY", "SEQUENCE:0", "DTSTART;TZID=Europe/Berlin:20270503T090000", mia("ACCEPTED")))
	answer("one date", "3. 07h N, 4. 07h D, 5. 07h N", true, object("REPLY", "SEQUENCE:1", "RECURRENCE-ID;TZID=Europe/Berlin:20270504T090000", "DTSTART;TZID=Europe/Berlin:20270504T090000", mia("DECLINED")))
	answer("all of it", "3. 07h A, 4. 07h D, 5. 07h A", true, object("REPLY", "SEQUENCE:1", "DTSTART;TZID=Europe/Berlin:20270503T090000", mia("ACCEPTED")))
	answer("another one", "3. 07h A, 4. 07h D, 5. 07h A", false, object("REPLY", "SEQUENCE:1", "DTSTART;TZID=Europe/Berlin:20270503T090000", mia("TENTATIVE")))
	eve := object("REPLY", "SEQUENCE:1", "DTSTART;TZID=Europe/Berlin:20270503T090000", "ATTENDEE;PARTSTAT=ACCEPTED:mailto:eve@example.com")
	answer("nobody invited", "3. 07h A, 4. 07h D, 5. 07h A", false, eve)
}
