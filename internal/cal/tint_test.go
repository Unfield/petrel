package cal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-webdav/caldav"
)

func TestTint(t *testing.T) {
	mem := &memCal{objs: map[string]*ical.Calendar{}}
	srv := httptest.NewServer(&caldav.Handler{Backend: mem})
	defer srv.Close()
	ctx := context.Background()
	c, _, err := Connect(ctx, srv.Client(), func(*http.Request) error { return nil }, []string{srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	cals, err := c.Calendars(ctx)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	name := func(s string) *string { return &s }
	in := Input{Calendar: cals[0].ID, Title: "Yoga", Start: start, End: start.Add(time.Hour), Repeat: "daily", Tint: name("seagreen")}
	saved, err := c.Save(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	in.Href = saved
	want := func(when string, tints ...string) {
		t.Helper()
		list, err := c.Events(ctx, cals[0].ID, start.Add(-time.Hour), start.Add(50*time.Hour))
		if err != nil || len(list) != 3 {
			t.Fatalf("%s: %d events, %v", when, len(list), err)
		}
		for i, e := range list {
			if e.Tint != tints[i] {
				t.Fatalf("%s: date %d is %q, not %q", when, i, e.Tint, tints[i])
			}
		}
	}
	want("made", "seagreen", "seagreen", "seagreen")
	day := in
	day.Occurrence, day.Scope = start.AddDate(0, 0, 1), ScopeThis
	day.Start, day.End, day.Tint = day.Start.AddDate(0, 0, 1), day.End.AddDate(0, 0, 1), name("crimson")
	if _, err := c.Save(ctx, day); err != nil {
		t.Fatal(err)
	}
	want("one date", "seagreen", "crimson", "seagreen")
	in.Tint = nil
	if _, err := c.Save(ctx, in); err != nil {
		t.Fatal(err)
	}
	want("left out", "seagreen", "crimson", "seagreen")
	in.Tint = name("")
	if _, err := c.Save(ctx, in); err != nil {
		t.Fatal(err)
	}
	want("the calendar's", "", "crimson", "")

	// On an event I'm invited to, the organizer's number stays.
	in.Invite, in.Organizer, in.Attendees = true, Person{Email: "boss@example.com"}, []Person{{Email: "me@example.com"}}
	number := func() int {
		if _, err := c.Save(ctx, in); err != nil {
			t.Fatal(err)
		}
		for _, o := range mem.objs {
			whole, _ := split(o)
			return sequence(whole)
		}
		return -1
	}
	was := number()
	if in.Invite = false; number() != was {
		t.Fatal("a guest's change counts as the organizer's")
	}
	if in.Invite = true; number() != was+1 {
		t.Fatal("the organizer's change doesn't count")
	}

	comp := ical.NewComponent(ical.CompEvent)
	for _, bad := range []string{"#ff0000", "red;x:url(y)", "Not A Colour"} {
		if comp.Props.SetText(PropColor, bad); Tint(comp) != "" {
			t.Fatalf("%q is taken for a colour", bad)
		}
	}
	if comp.Props.SetText(PropColor, "DarkOrange"); Tint(comp) != "darkorange" {
		t.Fatal("names are the same in capitals")
	}
	// The organizer's colour isn't mine, and mine stays.
	mine := ical.NewComponent(ical.CompEvent)
	SetTint(mine, "teal")
	if keepOwn(comp, mine); Tint(comp) != "teal" {
		t.Fatal("my colour is gone")
	}
	if keepOwn(comp, nil); Tint(comp) != "" {
		t.Fatal("the organizer's colour came along")
	}
	if comp.Props.SetText(ical.PropStatus, "cancelled"); !read(comp).Cancelled {
		t.Fatal("not cancelled")
	}
}
