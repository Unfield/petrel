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

func TestShowAndPrivate(t *testing.T) {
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
	home := cals[0].ID
	start := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	yes, no := true, false
	in := Input{Calendar: home, Title: "Arzt", Start: start, End: start.Add(time.Hour), Repeat: "daily", Show: ShowFree, Private: &yes, Focus: &yes}
	href, err := c.Save(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	get := func() []Event {
		t.Helper()
		list, err := c.Events(ctx, home, start.Add(-time.Hour), start.Add(50*time.Hour))
		if err != nil || len(list) != 3 {
			t.Fatalf("%d events, %v", len(list), err)
		}
		return list
	}
	if e := get()[0]; e.Show != ShowFree || !e.Private {
		t.Fatalf("saved %+v", e)
	}
	// An app that knows neither leaves both alone.
	in = Input{Href: href, Calendar: home, Title: "Arzttermin", Start: start.Add(24 * time.Hour), End: start.Add(25 * time.Hour), Occurrence: start.Add(24 * time.Hour), Scope: ScopeThis, Repeat: "daily"}
	if _, err := c.Save(ctx, in); err != nil {
		t.Fatal(err)
	}
	for _, e := range get() {
		if e.Show != ShowFree || !e.Private || !e.Focus {
			t.Fatalf("after another app %+v", e)
		}
	}
	// Changed for the series, it holds for the dates changed on their own.
	in = Input{Href: href, Calendar: home, Title: "Arzt", Start: start, End: start.Add(time.Hour), Occurrence: start, Repeat: "daily", Show: ShowBusy, Private: &no, Focus: &no}
	if _, err := c.Save(ctx, in); err != nil {
		t.Fatal(err)
	}
	for _, e := range get() {
		if e.Private || e.Focus {
			t.Fatalf("still private %+v", e)
		}
	}
	if e := get()[0]; e.Show != ShowBusy {
		t.Fatalf("still free %+v", e)
	}
}

func TestShowFromOutlook(t *testing.T) {
	comp := ical.NewComponent(ical.CompEvent)
	if Show(comp) != "" || IsPrivate(comp) {
		t.Fatal("an event that says nothing")
	}
	comp.Props.SetText(PropBusyStatus, "FREE")
	comp.Props.SetText(ical.PropClass, "CONFIDENTIAL")
	if Show(comp) != ShowFree || !IsPrivate(comp) {
		t.Fatal("Outlook's free and confidential")
	}
	SetPrivate(comp, true)
	if v, _ := comp.Props.Text(ical.PropClass); v != "CONFIDENTIAL" {
		t.Fatalf("class %q", v)
	}
	SetShow(comp, ShowBusy)
	if Show(comp) != ShowBusy {
		t.Fatal("not busy")
	}
	SetAway(comp, true)
	SetShow(comp, ShowBusy)
	if !IsAway(comp) {
		t.Fatal("no longer away")
	}
}

func TestLocked(t *testing.T) {
	data := ical.NewCalendar()
	comp := ical.NewComponent(ical.CompEvent)
	data.Children = append(data.Children, comp)
	const theirs, mine = "/dav/cal/a/calendars/shared-1/x.ics", "/dav/cal/a/calendars/default/x.ics"
	if locked(theirs, data) {
		t.Fatal("a public event")
	}
	SetPrivate(comp, true)
	if !locked(theirs, data) || locked(mine, data) {
		t.Fatal("private in a shared calendar only")
	}
	e := Event{Title: "Arzt", Location: "Praxis", Description: "Knie", URL: "https://x", Attendees: []Person{{Email: "a@b.c"}}}
	e.Veil("Privat")
	if e.Title != "Privat" || e.Location != "" || e.Description != "" || e.URL != "" || e.Attendees != nil || !e.Private {
		t.Fatalf("%+v", e)
	}
}
