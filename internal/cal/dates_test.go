package cal_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"petrel/internal/cal"
)

func feedOf(t *testing.T, events ...string) *cal.Feed {
	t.Helper()
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\n")
	for i, e := range events {
		fmt.Fprintf(&b, "BEGIN:VEVENT\r\nUID:u%d\r\nSUMMARY:E%d\r\n%s\r\nEND:VEVENT\r\n", i, i, strings.ReplaceAll(e, "\n", "\r\n"))
	}
	b.WriteString("END:VCALENDAR\r\n")
	f, err := cal.ReadFeed([]byte(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// Rules made to keep a server busy end quickly, and show their first date.
func TestCostlyRules(t *testing.T) {
	ints := func(n, mod int) string {
		var l []string
		for i := range n {
			l = append(l, fmt.Sprint(i%mod))
		}
		return strings.Join(l, ",")
	}
	from := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	start := "DTSTART:20261229T000000Z\nRRULE:"
	refused := map[string]string{
		"never leaves the hour":  "FREQ=HOURLY;INTERVAL=24;BYHOUR=5",
		"every second":           "FREQ=SECONDLY",
		"every minute":           "FREQ=MINUTELY",
		"many times a day":       "FREQ=DAILY;BYHOUR=" + ints(24, 24) + ";BYMINUTE=" + ints(60, 60) + ";BYSECOND=" + ints(60, 60),
		"a long list":            "FREQ=DAILY;BYHOUR=" + ints(5000, 24),
		"a huge interval":        "FREQ=DAILY;INTERVAL=9223372036854775807",
		"February 30":            "FREQ=DAILY;BYMONTH=2;BYMONTHDAY=30",
		"day 300 in January":     "FREQ=HOURLY;BYMONTH=1;BYYEARDAY=300",
		"week 1 in July":         "FREQ=DAILY;BYWEEKNO=1;BYMONTH=7",
		"the fifth Monday first": "FREQ=MONTHLY;BYDAY=5MO;BYMONTHDAY=1",
		"far from Easter":        "FREQ=YEARLY;BYEASTER=4000",
	}
	for name, rule := range refused {
		began := time.Now()
		got := feedOf(t, start+rule).Events(from, from.AddDate(0, 0, 7))
		if len(got) != 1 {
			t.Errorf("%s: %d events", name, len(got))
		}
		if d := time.Since(began); d > 500*time.Millisecond {
			t.Errorf("%s took %v", name, d)
		}
	}
	// Dates that exist, but never on this rule's steps.
	for _, rule := range []string{"FREQ=DAILY;INTERVAL=7;BYDAY=MO", "FREQ=YEARLY;INTERVAL=2;BYMONTH=2;BYMONTHDAY=29", "FREQ=HOURLY;INTERVAL=168;BYDAY=MO"} {
		began := time.Now()
		feedOf(t, "DTSTART:20270105T000000Z\nRRULE:"+rule).Events(from, from.AddDate(0, 0, 7))
		t.Logf("%s: %v", rule, time.Since(began))
		if d := time.Since(began); d > 2*time.Second {
			t.Errorf("%s took %v", rule, d)
		}
	}
	// Many of them together.
	var many []string
	for range 400 {
		many = append(many, "DTSTART:19000105T000000Z\nRRULE:FREQ=HOURLY")
	}
	f := feedOf(t, many...)
	began := time.Now()
	f.Events(from, from.AddDate(0, 0, 7))
	if d := time.Since(began); d > 5*time.Second {
		t.Errorf("many took %v", d)
	}
}

func TestRulesStillFollowed(t *testing.T) {
	from := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	for rule, want := range map[string]int{
		"DTSTART;VALUE=DATE:16041230\nRRULE:FREQ=YEARLY":                              1, // Apple's birthdays without a year
		"DTSTART;VALUE=DATE:16040101\nRRULE:FREQ=YEARLY;COUNT=1000":                   1,
		"DTSTART;VALUE=DATE:20200103\nRRULE:FREQ=WEEKLY;UNTIL=20270101":               1,
		"DTSTART:20261201T080000Z\nRRULE:FREQ=HOURLY;INTERVAL=6":                      28,
		"DTSTART:20261201T080000Z\nRRULE:FREQ=DAILY;BYHOUR=8,12,18":                   21,
		"DTSTART:20200101T080000Z\nRRULE:FREQ=MONTHLY;BYDAY=-1WE":                     1,
		"DTSTART:20200101T080000Z\nRRULE:FREQ=YEARLY;BYWEEKNO=53;BYDAY=FR":            1,
		"DTSTART:20200101T080000Z\nRRULE:FREQ=YEARLY;BYWEEKNO=-1;BYDAY=FR":            1,
		"DTSTART:20200101T080000Z\nRRULE:FREQ=YEARLY;BYYEARDAY=-1":                    1,
		"DTSTART:20200101T080000Z\nRRULE:FREQ=YEARLY;BYDAY=1FR":                       1,
		"DTSTART:20261228T080000Z\nRRULE:FREQ=DAILY\nEXDATE:20261229T080000Z":         6,
		"DTSTART:20250101T080000Z\nRRULE:FREQ=YEARLY;COUNT=1\nRDATE:20261230T080000Z": 1,
	} {
		if got := feedOf(t, rule).Events(from, from.AddDate(0, 0, 7)); len(got) != want {
			t.Errorf("%q: %d events, want %d", rule, len(got), want)
		}
	}
}
