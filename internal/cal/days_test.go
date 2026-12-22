package cal

import (
	"testing"
	"time"

	"github.com/emersion/go-ical"
)

func TestAllDayDates(t *testing.T) {
	want := time.Date(2027, 1, 8, 0, 0, 0, 0, time.UTC)
	for _, s := range []string{"2027-01-07T23:00:00Z", "2027-01-08T05:00:00Z", "2027-01-08T00:00:00Z", "2027-01-07T13:00:00Z", "2027-01-08T11:59:00Z"} {
		in, _ := time.Parse(time.RFC3339, s)
		if got := NearestDay(in); !got.Equal(want) {
			t.Errorf("NearestDay(%s) = %s", s, got)
		}
	}
	berlin, _ := time.LoadLocation("Europe/Berlin")
	if got := DayOf(time.Date(2027, 1, 8, 0, 0, 0, 0, berlin)); !got.Equal(want) {
		t.Errorf("DayOf = %s", got)
	}
	// A saved all-day event reads back as the same date.
	c := &ical.Component{Name: ical.CompEvent, Props: ical.Props{}}
	c.Props.SetDate(ical.PropDateTimeStart, NearestDay(time.Date(2027, 1, 8, 0, 0, 0, 0, berlin)))
	if e := read(c); !e.AllDay || !e.Start.Equal(want) || !e.End.Equal(want.AddDate(0, 0, 1)) {
		t.Errorf("read = %v %s %s", e.AllDay, e.Start, e.End)
	}
}
