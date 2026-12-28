package cal_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"petrel/internal/cal"
)

func ics(events ...string) string {
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\nMETHOD:PUBLISH\r\n" + strings.Join(events, "") + "END:VCALENDAR\r\n"
}

func vevent(lines ...string) string {
	return "BEGIN:VEVENT\r\nDTSTAMP:20270101T000000Z\r\n" + strings.Join(lines, "\r\n") + "\r\nEND:VEVENT\r\n"
}

func TestImport(t *testing.T) {
	ctx := context.Background()
	c, home := connect(t)
	file := ics(
		vevent("UID:a", "DTSTART;TZID=Europe/Berlin:20270301T090000", "DTEND;TZID=Europe/Berlin:20270301T100000", "SUMMARY:Standup", "RRULE:FREQ=DAILY;COUNT=3", "ORGANIZER:mailto:lena@example.com", "ATTENDEE:mailto:sam@petrel.test"),
		vevent("UID:a", "RECURRENCE-ID;TZID=Europe/Berlin:20270302T090000", "DTSTART;TZID=Europe/Berlin:20270302T110000", "DTEND;TZID=Europe/Berlin:20270302T120000", "SUMMARY:Standup later"),
		vevent("UID:b", "DTSTART;VALUE=DATE:20270305", "SUMMARY:Trip"),
	) + ics(vevent("DTSTART:20270306T100000Z", "SUMMARY:No UID"))
	res, err := c.Import(ctx, home, []byte(file))
	if err != nil || res != (cal.Imported{Added: 3}) {
		t.Fatalf("import: %+v %v", res, err)
	}
	list, err := c.Events(ctx, home, time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 3, 10, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, e := range list {
		got = append(got, e.Start.UTC().Format("02T15")+" "+e.Title)
		if len(e.Attendees) > 0 || e.Organizer != nil {
			t.Errorf("%s kept its guests", e.Title)
		}
	}
	if s := strings.Join(got, ", "); s != "01T08 Standup, 02T10 Standup later, 03T08 Standup, 05T00 Trip, 06T10 No UID" {
		t.Errorf("events: %s", s)
	}
	// Again: only the one that had no name of its own is new.
	if res, err = c.Import(ctx, home, []byte(file)); err != nil || res != (cal.Imported{Added: 1, Known: 2}) {
		t.Errorf("again: %+v %v", res, err)
	}
	if _, err := c.Import(ctx, home, []byte("hello")); err == nil {
		t.Error("text was imported")
	}
	if _, err := c.Import(ctx, home, []byte(ics())); !errors.Is(err, cal.ErrNoCalendar) {
		t.Errorf("empty: %v", err)
	}
}

func TestCounter(t *testing.T) {
	ctx := context.Background()
	c, home := connect(t)
	cals, _ := c.Calendars(ctx)
	invite := func(extra ...string) string {
		return strings.Replace(ics(vevent(append([]string{"UID:m1", "DTSTART;TZID=Europe/Berlin:20270301T090000", "DURATION:PT1H", "SUMMARY:Review", "ORGANIZER:mailto:sam@petrel.test",
			"ATTENDEE;PARTSTAT=ACCEPTED:mailto:mia@example.com", "ATTENDEE;PARTSTAT=ACCEPTED:mailto:sam@petrel.test"}, extra...)...)), "PUBLISH", "REQUEST", 1)
	}
	_, raw, err := cal.ParseInvite([]byte(invite()))
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2027, 3, 4, 13, 0, 0, 0, time.UTC)
	out, err := cal.Counter(raw, "mia@example.com", "Mia", at, at.Add(2*time.Hour), "After lunch?")
	if err != nil {
		t.Fatal(err)
	}
	data, err := cal.Encode(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"METHOD:COUNTER", "UID:m1", "DTSTART:20270304T130000Z", "DTEND:20270304T150000Z", "COMMENT:After lunch?", "PARTSTAT=TENTATIVE:mailto:mia@example.com"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("counter lacks %s:\n%s", want, data)
		}
	}
	_, series, _ := cal.ParseInvite([]byte(invite("RRULE:FREQ=DAILY")))
	if _, err := cal.Counter(series, "mia@example.com", "Mia", at, at.Add(time.Hour), ""); !errors.Is(err, cal.ErrSeries) {
		t.Errorf("series: %v", err)
	}

	if err := c.Move(ctx, cals, "m1", at, at.Add(time.Hour)); !errors.Is(err, cal.ErrGone) {
		t.Errorf("not there: %v", err)
	}
	// Under a name of another program's.
	_, raw, _ = cal.ParseInvite([]byte(invite()))
	if err := c.PutAt(ctx, home+"other-name.ics", cal.Accepted(raw, "sam@petrel.test", "", "ACCEPTED")); err != nil {
		t.Fatal(err)
	}
	if err := c.Move(ctx, cals, "m1", at, at.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	list, _ := c.Events(ctx, home, at.AddDate(0, 0, -7), at.AddDate(0, 0, 7))
	if len(list) != 1 || !list[0].Start.Equal(at) || !list[0].End.Equal(at.Add(2*time.Hour)) {
		t.Fatalf("moved: %+v", list)
	}
	for _, a := range list[0].Attendees {
		if want := map[string]string{"mia@example.com": "NEEDS-ACTION", "sam@petrel.test": "ACCEPTED"}[a.Email]; a.Status != want {
			t.Errorf("%s: %s", a.Email, a.Status)
		}
	}
}
