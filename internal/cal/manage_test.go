package cal_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"petrel/internal/cal"
	"petrel/internal/cal/caltest"
)

func managed(t *testing.T, s *caltest.Server) *cal.Client {
	t.Helper()
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	c, _, err := cal.Connect(context.Background(), srv.Client(), func(r *http.Request) error { r.SetBasicAuth("ada", "x"); return nil }, []string{srv.URL + "/dav/"})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// TestManage: calendars are added, renamed and removed with what's in them.
func TestManage(t *testing.T) {
	ctx := context.Background()
	c := managed(t, &caltest.Server{Password: "x", Calendars: []string{"Personal"}})
	path, err := c.CreateCalendar(ctx, "Choir & <friends>")
	if err != nil {
		t.Fatal(err)
	}
	names := func() (out string) {
		list, err := c.Calendars(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range list {
			out += x.Name + ";"
		}
		return out
	}
	if n := names(); n != "Choir & <friends>;Personal;" {
		t.Errorf("created: %s", n)
	}
	at := time.Now().Add(time.Hour)
	if _, err := c.Save(ctx, cal.Input{Calendar: path, Title: "Rehearsal", Start: at, End: at.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := c.RenameCalendar(ctx, path, "Band"); err != nil {
		t.Fatal(err)
	}
	if n := names(); n != "Band;Personal;" {
		t.Errorf("renamed: %s", n)
	}
	// A server without colours says so inside its answer.
	if err := c.ColorCalendar(ctx, path, "#e03131"); !errors.Is(err, cal.ErrNotOffered) {
		t.Errorf("a server without colours: %v", err)
	}
	if err := c.DeleteCalendar(ctx, path); err != nil {
		t.Fatal(err)
	}
	if n := names(); n != "Personal;" {
		t.Errorf("deleted: %s", n)
	}
	c = managed(t, &caltest.Server{Password: "x", Calendars: []string{"Personal", "Team"}, Colors: true})
	list, _ := c.Calendars(ctx)
	if err := c.ColorCalendar(ctx, list[0].ID, "#E03131"); err != nil {
		t.Fatal(err)
	}
	if list, err := c.Calendars(ctx); err != nil || list[0].Color != "#e03131" || list[1].Color != "" {
		t.Errorf("coloured: %+v %v", list, err)
	}
	c = managed(t, &caltest.Server{Password: "x", Calendars: []string{"Personal"}, NoRename: true})
	list, _ = c.Calendars(ctx)
	if err := c.RenameCalendar(ctx, list[0].ID, "Mine"); !errors.Is(err, cal.ErrNotOffered) {
		t.Errorf("a server that can't rename: %v", err)
	}
}

// TestTaskRepeats: a repeating task comes back for its next day when done.
func TestTaskRepeats(t *testing.T) {
	ctx := context.Background()
	c := managed(t, &caltest.Server{Password: "x", Calendars: []string{"Personal"}})
	list, _ := c.Calendars(ctx)
	day := func(s string) time.Time {
		d, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	for _, x := range []struct{ repeat, due, today, next, after string }{
		{"daily", "2027-01-04", "2027-01-04", "2027-01-05", "2027-01-06"},
		{"daily", "2027-01-01", "2027-01-04", "2027-01-05", "2027-01-06"}, // late: nothing piles up
		{"daily", "2027-01-08", "2027-01-04", "2027-01-09", "2027-01-10"}, // early
		{"weekdays", "2027-01-08", "2027-01-08", "2027-01-11", "2027-01-12"},
		{"weekly", "2027-01-01", "2027-01-10", "2027-01-15", "2027-01-22"},
		{"monthly", "2027-01-31", "2027-01-31", "2027-02-28", "2027-03-31"},
		{"monthly", "2027-01-15", "2027-01-15", "2027-02-15", "2027-03-15"},
		{"yearly", "2028-02-29", "2028-02-29", "2029-02-28", "2030-02-28"},
	} {
		due := day(x.due)
		href, err := c.SaveTask(ctx, cal.TaskInput{Calendar: list[0].ID, Title: x.repeat, Due: &due, Repeat: &x.repeat})
		if err != nil {
			t.Fatal(err)
		}
		get := func() cal.Task {
			tasks, err := c.Tasks(ctx, list[0].ID)
			if err != nil {
				t.Fatal(err)
			}
			for _, k := range tasks {
				if k.Href == href {
					return k
				}
			}
			t.Fatal("the task is gone")
			return cal.Task{}
		}
		if k := get(); k.Repeat != x.repeat {
			t.Errorf("%s: reads %q", x.repeat, k.Repeat)
		}
		today := day(x.today)
		for i, want := range []string{x.next, x.after} {
			k := get()
			// The second time as an app that knows no repeating.
			in := cal.TaskInput{Href: href, Title: k.Title, Due: k.Due, Done: true, Today: today}
			if i == 0 {
				in.Repeat = &k.Repeat
			}
			if _, err := c.SaveTask(ctx, in); err != nil {
				t.Fatal(err)
			}
			k = get()
			if k.Done || k.Due == nil || k.Due.Format(time.DateOnly) != want || k.Repeat != x.repeat {
				t.Errorf("%s from %s, done %s: %+v %v, not %s", x.repeat, x.due, today.Format(time.DateOnly), k, k.Due, want)
			}
			if i == 0 {
				today = *k.Due
			}
		}
		// Without a repeat it is simply done.
		none := ""
		k := get()
		if _, err := c.SaveTask(ctx, cal.TaskInput{Href: href, Title: k.Title, Due: k.Due, Done: true, Repeat: &none}); err != nil {
			t.Fatal(err)
		}
		if k := get(); !k.Done || k.Repeat != "" {
			t.Errorf("%s ended: %+v", x.repeat, k)
		}
	}
}
