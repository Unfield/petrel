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

func TestPlaceOfWork(t *testing.T) {
	ctx := context.Background()
	srv := httptest.NewServer(&caldav.Handler{Backend: &memCal{objs: map[string]*ical.Calendar{}}})
	defer srv.Close()
	c, _, err := Connect(ctx, srv.Client(), func(*http.Request) error { return nil }, []string{srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	cals, err := c.Calendars(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cal := cals[0].ID
	monday := time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC)
	day := func(n int) time.Time { return monday.AddDate(0, 0, n) }
	home, other := PlaceHome, PlaceOther
	href, err := c.Save(ctx, Input{Calendar: cal, Title: "Home", Start: monday, End: day(1), AllDay: true, Repeat: "weekly", Show: ShowFree, Place: &home})
	if err != nil {
		t.Fatal(err)
	}
	// One week elsewhere, and an app that knows nothing of it.
	if _, err := c.Save(ctx, Input{Href: href, Calendar: cal, Title: "Lisbon", Start: day(7), End: day(8), AllDay: true, Repeat: "weekly", Occurrence: day(7), Scope: ScopeThis, Place: &other}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Save(ctx, Input{Href: href, Calendar: cal, Title: "At home", Start: day(14), End: day(15), AllDay: true, Repeat: "weekly", Occurrence: day(14), Scope: ScopeThis}); err != nil {
		t.Fatal(err)
	}
	list, err := c.Events(ctx, cal, monday, day(15))
	if err != nil || len(list) != 3 {
		t.Fatalf("%d events, %v", len(list), err)
	}
	for i, want := range []string{PlaceHome, PlaceOther, PlaceHome} {
		if e := list[i]; e.Place != want || e.Show != ShowFree || !e.AllDay {
			t.Errorf("week %d: %+v, want %s", i, e, want)
		}
	}
}
