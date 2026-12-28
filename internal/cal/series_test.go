package cal_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"petrel/internal/cal"
	"petrel/internal/cal/caltest"
)

func connect(t *testing.T) (*cal.Client, string) {
	t.Helper()
	srv := httptest.NewServer(&caltest.Server{Password: "petrel", Calendars: []string{"Personal"}})
	t.Cleanup(srv.Close)
	auth := func(r *http.Request) error { r.SetBasicAuth("sam@petrel.test", "petrel"); return nil }
	c, _, err := cal.Connect(context.Background(), srv.Client(), auth, []string{srv.URL + "/dav/"})
	if err != nil {
		t.Fatal(err)
	}
	cals, err := c.Calendars(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return c, cals[0].ID
}

func TestSeries(t *testing.T) {
	ctx := context.Background()
	c, home := connect(t)
	berlin, _ := time.LoadLocation("Europe/Berlin")
	at := func(month time.Month, day, hour int) time.Time {
		return time.Date(2027, month, day, hour, 0, 0, 0, berlin)
	}
	from, to := at(3, 1, 0), at(4, 12, 0)
	list := func() []cal.Event {
		t.Helper()
		out, err := c.Events(ctx, home, from, to)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	show := func() string {
		out := []string{}
		for _, e := range list() {
			out = append(out, e.Title+" "+e.Start.In(berlin).Format("2.1. 15:04"))
		}
		return strings.Join(out, ", ")
	}
	expect := func(what, want string) {
		t.Helper()
		if got := show(); got != want {
			t.Errorf("%s:\n got %s\nwant %s", what, got, want)
		}
	}
	save := func(in cal.Input) string {
		t.Helper()
		in.Calendar, in.Zone, in.End = home, "Europe/Berlin", in.Start.Add(time.Hour)
		href, err := c.Save(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		return href
	}

	// The clocks change on 28 March: it stays at nine.
	href := save(cal.Input{Title: "S", Start: at(3, 1, 9), Repeat: "weekly"})
	expect("weekly", "S 1.3. 09:00, S 8.3. 09:00, S 15.3. 09:00, S 22.3. 09:00, S 29.3. 09:00, S 5.4. 09:00")

	occ := func(i int) time.Time { return *list()[i].Occurrence }
	save(cal.Input{Href: href, Title: "X", Start: at(3, 9, 11), Repeat: "weekly", Occurrence: occ(1), Scope: cal.ScopeThis})
	expect("one moved", "S 1.3. 09:00, X 9.3. 11:00, S 15.3. 09:00, S 22.3. 09:00, S 29.3. 09:00, S 5.4. 09:00")
	if e := list()[1]; !e.Exception || !e.Occurrence.Equal(at(3, 8, 9)) || e.Repeat != "" {
		t.Errorf("exception: %+v", e)
	}
	// Changed once more, it stays one.
	save(cal.Input{Href: href, Title: "Y", Start: at(3, 9, 12), Occurrence: occ(1), Scope: cal.ScopeThis})
	expect("moved again", "S 1.3. 09:00, Y 9.3. 12:00, S 15.3. 09:00, S 22.3. 09:00, S 29.3. 09:00, S 5.4. 09:00")

	if err := c.DeleteOccurrence(ctx, href, occ(2), cal.ScopeThis); err != nil {
		t.Fatal(err)
	}
	expect("one left out", "S 1.3. 09:00, Y 9.3. 12:00, S 22.3. 09:00, S 29.3. 09:00, S 5.4. 09:00")

	// All of them, from one after the clocks changed: the earlier ones stay,
	// and so do the ones changed and left out.
	save(cal.Input{Href: href, Title: "T", Start: at(3, 30, 10), Repeat: "weekly", Occurrence: occ(3)})
	expect("all moved", "T 2.3. 10:00, Y 9.3. 12:00, T 23.3. 10:00, T 30.3. 10:00, T 6.4. 10:00")
	// A client that doesn't say which one it edited.
	save(cal.Input{Href: href, Title: "U", Start: at(3, 23, 10), Repeat: "weekly"})
	expect("without the occurrence", "U 2.3. 10:00, Y 9.3. 12:00, U 23.3. 10:00, U 30.3. 10:00, U 6.4. 10:00")

	if err := c.DeleteOccurrence(ctx, href, occ(3), cal.ScopeFollowing); err != nil {
		t.Fatal(err)
	}
	expect("ended", "U 2.3. 10:00, Y 9.3. 12:00, U 23.3. 10:00")
	if err := c.DeleteOccurrence(ctx, href, occ(1), cal.ScopeThis); err != nil {
		t.Fatal(err)
	}
	expect("the changed one left out", "U 2.3. 10:00, U 23.3. 10:00")
	if err := c.DeleteOccurrence(ctx, href, occ(0), cal.ScopeFollowing); err != nil {
		t.Fatal(err)
	}
	expect("from the first on", "")
}

func TestSeriesOfDays(t *testing.T) {
	ctx := context.Background()
	c, home := connect(t)
	day := func(d int) time.Time { return time.Date(2027, 5, d, 0, 0, 0, 0, time.UTC) }
	show := func() string {
		list, err := c.Events(ctx, home, day(1), day(8))
		if err != nil {
			t.Fatal(err)
		}
		out := ""
		for _, e := range list {
			out += fmt.Sprintf("%s%d ", e.Title, e.Start.Day())
			if !e.AllDay || e.End.Sub(e.Start) != 24*time.Hour {
				t.Errorf("not a day: %+v", e)
			}
		}
		return strings.TrimSpace(out)
	}
	save := func(in cal.Input) string {
		t.Helper()
		in.Calendar, in.AllDay, in.End = home, true, in.Start.AddDate(0, 0, 1)
		href, err := c.Save(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		return href
	}
	href := save(cal.Input{Title: "D", Start: day(3), Repeat: "daily"})
	save(cal.Input{Href: href, Title: "E", Start: day(5), Occurrence: day(5), Scope: cal.ScopeThis})
	if err := c.DeleteOccurrence(ctx, href, day(4), cal.ScopeThis); err != nil {
		t.Fatal(err)
	}
	if got := show(); got != "D3 E5 D6 D7" {
		t.Error(got)
	}
	if err := c.DeleteOccurrence(ctx, href, day(7), cal.ScopeFollowing); err != nil {
		t.Fatal(err)
	}
	if got := show(); got != "D3 E5 D6" {
		t.Error(got)
	}
	// All of them a day later, from the third.
	save(cal.Input{Href: href, Title: "F", Start: day(7), Repeat: "custom", Occurrence: day(6)})
	if got := show(); !strings.HasPrefix(got, "F4") || strings.Contains(got, "F5") {
		t.Error(got)
	}
}
