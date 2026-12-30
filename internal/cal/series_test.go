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

	// From one on, and back: what was changed or left out stays so.
	was := show()
	kept, err := c.SaveKeep(ctx, cal.Input{Href: href, Calendar: home, Zone: "Europe/Berlin", Title: "V", Start: at(3, 24, 8), End: at(3, 24, 9), Repeat: "weekly", Occurrence: occ(2), Scope: cal.ScopeFollowing})
	if err != nil || kept.Href == href || len(kept.Before) == 0 {
		t.Fatalf("following: %+v %v", kept, err)
	}
	expect("from one on", "U 2.3. 10:00, Y 9.3. 12:00, V 24.3. 08:00, V 31.3. 08:00, V 7.4. 08:00")
	if err := c.Restore(ctx, href, kept.Before, kept.Href); err != nil {
		t.Fatal(err)
	}
	expect("and back", was)
	kept, err = c.SaveKeep(ctx, cal.Input{Href: href, Calendar: home, Zone: "Europe/Berlin", Title: "W", Start: at(3, 9, 15), End: at(3, 9, 16), Repeat: "weekly", Occurrence: at(3, 9, 10), Scope: cal.ScopeFollowing})
	if err != nil {
		t.Fatal(err)
	}
	expect("the changed and the left out one go along", "U 2.3. 10:00, Y 9.3. 12:00, W 23.3. 15:00, W 30.3. 15:00, W 6.4. 15:00")
	if err := c.Restore(ctx, href, kept.Before, kept.Href); err != nil {
		t.Fatal(err)
	}
	expect("and back again", was)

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

func TestRules(t *testing.T) {
	ctx := context.Background()
	berlin, _ := time.LoadLocation("Europe/Berlin")
	at := func(month time.Month, day int) time.Time { return time.Date(2027, month, day, 9, 0, 0, 0, berlin) }
	for _, x := range []struct {
		name  string
		start time.Time
		rule  cal.Rule
		want  string
		moved string // a day later as a whole
	}{
		{"every two weeks on two days", at(3, 2), cal.Rule{Freq: "weekly", Interval: 2, Days: []int{3, 1}}, "2.3 4.3 16.3 18.3 30.3 1.4 13.4 15.4 27.4 29.4", "3.3 5.3 17.3 19.3 31.3 2.4 14.4 16.4 28.4 30.4"},
		{"until a day, that day too", at(3, 2), cal.Rule{Freq: "weekly", Interval: 1, Until: "2027-03-16"}, "2.3 9.3 16.3", "3.3 10.3"},
		{"four times", at(3, 26), cal.Rule{Freq: "daily", Interval: 1, Count: 4}, "26.3 27.3 28.3 29.3", "27.3 28.3 29.3 30.3"},
		{"the last Friday", at(3, 26), cal.Rule{Freq: "monthly", Interval: 1, Nth: -1}, "26.3 30.4", "27.3 24.4"},
		{"the first Monday", at(3, 1), cal.Rule{Freq: "monthly", Interval: 1, Nth: 1}, "1.3 5.4", "2.3 6.4"},
		{"never without a day", at(3, 2), cal.Rule{Freq: "daily", Interval: 1, Until: "2026-01-01"}, "2.3", ""},
	} {
		for _, days := range []bool{false, true} {
			c, home := connect(t)
			in := cal.Input{Calendar: home, Title: "R", Start: x.start, End: x.start.Add(time.Hour), Repeat: "custom", Rule: &x.rule, Zone: "Europe/Berlin", AllDay: days}
			if days {
				in.Start = cal.DayOf(x.start)
				in.End = in.Start.AddDate(0, 0, 1)
			}
			show := func() (string, []cal.Event) {
				list, err := c.Events(ctx, home, at(3, 1).AddDate(0, 0, -1), at(5, 1).Add(-10*time.Hour))
				if err != nil {
					t.Fatal(err)
				}
				out := []string{}
				for _, e := range list {
					d := e.Start
					if !days {
						d = d.In(berlin)
					}
					out = append(out, d.Format("2.1"))
				}
				return strings.Join(out, " "), list
			}
			href, err := c.Save(ctx, in)
			if err != nil {
				t.Fatal(err)
			}
			got, list := show()
			if got != x.want {
				t.Errorf("%s (days %v):\n got %s\nwant %s", x.name, days, got, x.want)
			}
			if len(list) == 0 || list[0].Repeat != "custom" || list[0].Rule == nil || list[0].Rule.Freq != x.rule.Freq || list[0].Rule.Nth != x.rule.Nth || list[0].Rule.Count != x.rule.Count || len(list[0].Rule.Days) != len(x.rule.Days) || (x.moved != "" && list[0].Rule.Until != x.rule.Until) {
				t.Errorf("%s: read back as %+v", x.name, list[0].Rule)
				continue
			}
			if x.moved == "" {
				continue
			}
			in.Href, in.Rule, in.Occurrence = href, nil, *list[0].Occurrence
			in.Start, in.End = in.Start.AddDate(0, 0, 1), in.End.AddDate(0, 0, 1)
			if _, err := c.Save(ctx, in); err != nil {
				t.Fatal(err)
			}
			if got, _ := show(); got != x.moved {
				t.Errorf("%s, a day later (days %v):\n got %s\nwant %s", x.name, days, got, x.moved)
			}
		}
	}
}

// Ten times in all: split after three, seven are left, and a rule that ends
// some day still does.
func TestFollowingCounts(t *testing.T) {
	ctx := context.Background()
	c, home := connect(t)
	day := func(d int) time.Time { return time.Date(2027, 5, d, 9, 0, 0, 0, time.UTC) }
	list := func() (out []cal.Event) {
		t.Helper()
		out, err := c.Events(ctx, home, day(1), day(60))
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	for _, allDay := range []bool{false, true} {
		from := day(3)
		in := cal.Input{Calendar: home, Title: "A", Start: from, End: from.Add(time.Hour), AllDay: allDay, Repeat: "custom", Rule: &cal.Rule{Freq: "daily", Interval: 1, Count: 10}}
		if allDay {
			in.Start, in.End = cal.DayOf(from), cal.DayOf(from).AddDate(0, 0, 1)
		}
		href, err := c.Save(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		fourth := list()[3]
		in.Href, in.Title, in.Rule, in.Occurrence, in.Scope = href, "B", nil, *fourth.Occurrence, cal.ScopeFollowing
		in.Start, in.End = fourth.Start, fourth.End
		kept, err := c.SaveKeep(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		for _, e := range list() {
			got += e.Title
		}
		if got != "AAABBBBBBB" {
			t.Errorf("all day %v: %s", allDay, got)
		}
		for _, h := range []string{href, kept.Href} {
			if err := c.Delete(ctx, h); err != nil {
				t.Fatal(err)
			}
		}
	}
}
