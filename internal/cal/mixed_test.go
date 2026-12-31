package cal_test

import (
	"strings"
	"testing"

	"petrel/internal/cal"
)

// An invitation is about one event of one organizer (RFC 5546, 3.2): a file
// with more is one of events, as who may change them can't be told.
func TestMixedInvite(t *testing.T) {
	ev := func(uid, by string, more ...string) string {
		return strings.Join(append([]string{"BEGIN:VEVENT", "DTSTAMP:20261201T000000Z", "DTSTART:20270301T080000Z", "UID:" + uid, "ORGANIZER:mailto:" + by}, append(more, "END:VEVENT")...), "\r\n")
	}
	date := "RECURRENCE-ID:20270301T080000Z"
	for name, c := range map[string]struct {
		events []string
		is     bool
	}{
		"one":               {[]string{ev("a", "boss@x")}, true},
		"a date":            {[]string{ev("a", "boss@x", date)}, true},
		"series and date":   {[]string{ev("a", "boss@x", "RRULE:FREQ=DAILY"), ev("a", "Boss@X", date)}, true},
		"another organizer": {[]string{ev("a", "boss@x", date), ev("a", "eve@x")}, false},
		"another ID":        {[]string{ev("a", "boss@x"), ev("b", "boss@x")}, false},
		"twice":             {[]string{ev("a", "boss@x"), ev("a", "boss@x")}, false},
		"no organizer":      {[]string{ev("a", "boss@x", date), strings.Replace(ev("a", "boss@x"), "ORGANIZER", "X-WHO", 1)}, false},
	} {
		inv, _, err := cal.ParseInvite([]byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//T//EN\r\nMETHOD:REQUEST\r\n" + strings.Join(c.events, "\r\n") + "\r\nEND:VCALENDAR\r\n"))
		if err != nil {
			t.Fatal(name, err)
		}
		if (inv.Method == "REQUEST") != c.is {
			t.Errorf("%s: %q", name, inv.Method)
		}
	}
}
