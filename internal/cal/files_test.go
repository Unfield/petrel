package cal

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-webdav/caldav"
)

func TestFiles(t *testing.T) {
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
	plan := File{Name: "Plan \"A\"; neu, 1.docx\r\nX-EVIL:1", URL: "https://office.test/s/abc?x=1,2;3"}
	in := Input{Calendar: home, Title: "Runde", Start: start, End: start.Add(time.Hour), Repeat: "daily",
		Files: []File{plan, {Name: "bad", URL: "javascript:alert(1)"}, {Name: "bad", URL: "file:///etc/passwd"}}}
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
	names := func(e Event) string {
		var out []string
		for _, f := range e.Files {
			out = append(out, f.Name)
		}
		return strings.Join(out, "|")
	}
	if e := get()[0]; len(e.Files) != 1 || e.Files[0].URL != plan.URL || e.Files[0].Name != "Plan 'A'; neu, 1.docxX-EVIL:1" {
		t.Fatalf("saved %+v", e.Files)
	}
	// One inside the event, as Outlook sends it, and one on somebody's disk.
	obj, err := c.get(ctx, href)
	if err != nil {
		t.Fatal(err)
	}
	master, _ := split(obj)
	inline := ical.NewProp(ical.PropAttach)
	inline.SetValueType(ical.ValueBinary)
	inline.Params.Set(ical.ParamEncoding, "BASE64")
	inline.Params.Set(ical.ParamFormatType, "text/plain")
	inline.Params.Set("X-FILENAME", "notiz.txt")
	inline.Value = "SGFsbG8="
	disk := ical.NewProp(ical.PropAttach)
	disk.Value = "file:///C:/a.doc"
	master.Props[ical.PropAttach] = append(master.Props[ical.PropAttach], *inline, *disk)
	if _, err := c.c.PutCalendarObject(ctx, href, obj); err != nil {
		t.Fatal(err)
	}
	e := get()[1]
	if len(e.Files) != 2 || e.Files[1].Name != "notiz.txt" || e.Files[1].Size != 5 || e.Files[1].URL != "" {
		t.Fatalf("with a file inside %+v", e.Files)
	}
	f, data, err := c.File(ctx, href, e.Files[1].ID)
	if err != nil || string(data) != "Hallo" || f.Type != "text/plain" {
		t.Fatalf("%+v %q %v", f, data, err)
	}
	if _, _, err := c.File(ctx, href, "nope"); !errors.Is(err, ErrGone) {
		t.Fatalf("an unknown file: %v", err)
	}
	// One date gets a link of its own; saved without files, it keeps them.
	day := start.Add(24 * time.Hour)
	in = Input{Href: href, Calendar: home, Title: "Runde 2", Start: day, End: day.Add(time.Hour), Occurrence: day, Scope: ScopeThis, Repeat: "daily",
		Files: []File{plan, {URL: "https://a.test/x/only.pdf"}}}
	if _, err := c.Save(ctx, in); err != nil {
		t.Fatal(err)
	}
	in.Files = nil
	if _, err := c.Save(ctx, in); err != nil {
		t.Fatal(err)
	}
	if got := names(get()[1]); !strings.Contains(got, "only.pdf") || !strings.Contains(got, "notiz.txt") || strings.Contains(names(get()[0]), "only.pdf") {
		t.Fatalf("one date: %s", got)
	}
	// The series' plan goes and a list comes: on that date too, which keeps
	// its own.
	in = Input{Href: href, Calendar: home, Title: "Runde", Start: start, End: start.Add(time.Hour), Occurrence: start, Repeat: "daily", Files: []File{{Name: "Liste", URL: "https://a.test/liste"}}}
	if _, err := c.Save(ctx, in); err != nil {
		t.Fatal(err)
	}
	if a, b := names(get()[0]), names(get()[1]); a != "notiz.txt|Liste" || b != "notiz.txt|only.pdf|Liste" {
		t.Fatalf("series %q, date %q", a, b)
	}
}
