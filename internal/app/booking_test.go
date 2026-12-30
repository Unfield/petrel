package app

import (
	"testing"
	"time"

	"petrel/internal/cal"
)

func bookingFor(zone string) *BookingPage {
	h := make([]DayHours, 7)
	for d := time.Monday; d <= time.Friday; d++ {
		h[d] = DayHours{On: true, From: 9 * 60, To: 12 * 60}
	}
	return &BookingPage{Minutes: 60, Hours: h, Zone: zone, Horizon: 6}
}

func TestBookingSlots(t *testing.T) {
	berlin, _ := time.LoadLocation("Europe/Berlin")
	at := func(d, h, m int) time.Time { return time.Date(2027, 1, d, h, m, 0, 0, berlin) }
	now := at(4, 8, 0) // a Monday
	p := bookingFor("Europe/Berlin")
	starts := func(list []time.Time, day int) (out []string) {
		for _, s := range list {
			if s.In(berlin).Day() == day {
				out = append(out, s.In(berlin).Format("15:04"))
			}
		}
		return out
	}
	same := func(got []string, want ...string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("got %v, want %v", got, want)
			}
		}
	}
	all := p.slots(nil, now)
	same(starts(all, 4), "09:00", "09:30", "10:00", "10:30", "11:00")
	same(starts(all, 9)) // Saturday
	// Around an event, touching it but not overlapping.
	busy := []cal.Busy{{Start: at(4, 10, 0), End: at(4, 10, 30)}}
	same(starts(p.slots(busy, now), 4), "09:00", "10:30", "11:00")
	p.Buffer = 15
	same(starts(p.slots(busy, now), 4), "11:00")
	// Notice hides what is too soon.
	p.Buffer, p.Notice = 0, 26
	same(starts(p.slots(nil, now), 4))
	same(starts(p.slots(nil, now), 5), "10:00", "10:30", "11:00")
	// The hours stay the same by the clock when it changes, and an hour that
	// is skipped is not offered (28 March 2027, 02:00 to 03:00).
	p = bookingFor("Europe/Berlin")
	p.Minutes, p.Hours[time.Sunday] = 30, DayHours{On: true, From: 60, To: 4 * 60}
	spring := p.slots(nil, time.Date(2027, 3, 26, 20, 0, 0, 0, berlin))
	same(starts(spring, 28), "01:00", "01:30", "03:00", "03:30")
	same(starts(spring, 29)[:1], "09:00")
}

func TestBookingBusy(t *testing.T) {
	loc, _ := time.LoadLocation("America/New_York")
	me := map[string]bool{"sam@petrel.test": true}
	day := cal.Event{AllDay: true, Start: time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC), End: time.Date(2027, 1, 6, 0, 0, 0, 0, time.UTC)}
	if _, ok := busyOf(&day, me, loc); ok {
		t.Error("a holiday keeps busy")
	}
	day.Away = true
	b, ok := busyOf(&day, me, loc)
	if !ok || !b.Start.Equal(time.Date(2027, 1, 5, 0, 0, 0, 0, loc)) || !b.End.Equal(time.Date(2027, 1, 6, 0, 0, 0, 0, loc)) {
		t.Errorf("a day off: %v %v", b, ok)
	}
	e := cal.Event{Start: time.Now(), End: time.Now().Add(time.Hour)}
	if _, ok := busyOf(&e, me, loc); !ok {
		t.Error("an event doesn't keep busy")
	}
	e.Attendees = []cal.Person{{Email: "Sam@petrel.test", Status: "DECLINED"}}
	if _, ok := busyOf(&e, me, loc); ok {
		t.Error("a declined one does")
	}
}

func TestGuestName(t *testing.T) {
	if got, ok := guestName("  Mia \r\n Weber "); !ok || got != "Mia Weber" {
		t.Errorf("%q %v", got, ok)
	}
	for _, s := range []string{" ", "Win at https://spam.test", "www.spam.test", "a@b.test", "spam.test/x"} {
		if _, ok := guestName(s); ok {
			t.Errorf("%q is a name", s)
		}
	}
}

func TestBookingDeclined(t *testing.T) {
	me := map[string]bool{"sam@petrel.test": true}
	who := func(status ...string) (out []cal.Person) {
		out = append(out, cal.Person{Email: "sam@petrel.test", Status: "ACCEPTED"})
		for _, s := range status {
			out = append(out, cal.Person{Email: "g@x.test", Status: s})
		}
		return out
	}
	for want, list := range map[bool][][]cal.Person{true: {who("DECLINED")}, false: {who(), who("ACCEPTED"), who("DECLINED", "NEEDS-ACTION")}} {
		for _, l := range list {
			if declined(l, me) != want {
				t.Errorf("%v: want %v", l, want)
			}
		}
	}
}
