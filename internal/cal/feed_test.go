package cal_test

import (
	"strings"
	"testing"
	"time"

	"petrel/internal/cal"
)

func TestFeed(t *testing.T) {
	f, err := cal.ReadFeed([]byte(strings.ReplaceAll(`BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//x//EN
X-WR-CALNAME:Feiertage\, Hamburg
BEGIN:VEVENT
UID:neujahr
DTSTART;VALUE=DATE:20200101
RRULE:FREQ=YEARLY
SUMMARY:Neujahr
END:VEVENT
BEGIN:VEVENT
DTSTART:20270105T180000Z
DTEND:20270105T190000Z
SUMMARY:Training
END:VEVENT
END:VCALENDAR
`, "\n", "\r\n")))
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "Feiertage, Hamburg" {
		t.Errorf("name %q", f.Name)
	}
	from := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	for range 2 {
		got := f.Events(from, from.AddDate(0, 0, 14))
		if len(got) != 2 || got[0].Title != "Neujahr" || !got[0].AllDay || got[0].Start.Format(time.DateOnly) != "2027-01-01" || got[1].Title != "Training" {
			t.Errorf("events: %+v", got)
		}
	}
	if _, err := cal.ReadFeed([]byte("<html>Sign in</html>")); err == nil {
		t.Error("a web page isn't a calendar")
	}
	if f, err := cal.ReadFeed([]byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\nX-WR-CALNAME:Empty\r\nEND:VCALENDAR\r\n")); err != nil || len(f.Events(from, from.AddDate(1, 0, 0))) != 0 {
		t.Errorf("an empty calendar: %v", err)
	}
}
