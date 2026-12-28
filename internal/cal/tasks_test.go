package cal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-webdav"
	"github.com/emersion/go-webdav/caldav"
)

// memCal is a CalDAV server in memory, as keel's: one calendar that holds
// events and to-dos.
type memCal struct {
	mu   sync.Mutex
	objs map[string]*ical.Calendar
}

func (b *memCal) CurrentUserPrincipal(context.Context) (string, error) { return "/u/", nil }
func (b *memCal) CalendarHomeSetPath(context.Context) (string, error)  { return "/u/cal/", nil }
func (b *memCal) CreateCalendar(context.Context, *caldav.Calendar) error {
	return webdav.NewHTTPError(http.StatusForbidden, nil)
}
func (b *memCal) cal() caldav.Calendar {
	return caldav.Calendar{Path: "/u/cal/main/", Name: "Main", SupportedComponentSet: []string{ical.CompEvent, ical.CompToDo}}
}
func (b *memCal) ListCalendars(context.Context) ([]caldav.Calendar, error) {
	return []caldav.Calendar{b.cal()}, nil
}
func (b *memCal) GetCalendar(_ context.Context, p string) (*caldav.Calendar, error) {
	if c := b.cal(); strings.TrimSuffix(p, "/") == strings.TrimSuffix(c.Path, "/") {
		return &c, nil
	}
	return nil, webdav.NewHTTPError(http.StatusNotFound, nil)
}
func (b *memCal) object(p string) caldav.CalendarObject {
	return caldav.CalendarObject{Path: p, ModTime: time.Now(), ETag: `"x"`, Data: b.objs[p]}
}
func (b *memCal) GetCalendarObject(_ context.Context, p string, _ *caldav.CalendarCompRequest) (*caldav.CalendarObject, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.objs[p] == nil {
		return nil, webdav.NewHTTPError(http.StatusNotFound, nil)
	}
	o := b.object(p)
	return &o, nil
}
func (b *memCal) ListCalendarObjects(_ context.Context, _ string, _ *caldav.CalendarCompRequest) ([]caldav.CalendarObject, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := []caldav.CalendarObject{}
	for p := range b.objs {
		out = append(out, b.object(p))
	}
	return out, nil
}
func (b *memCal) QueryCalendarObjects(ctx context.Context, p string, q *caldav.CalendarQuery) ([]caldav.CalendarObject, error) {
	all, _ := b.ListCalendarObjects(ctx, p, nil)
	return caldav.Filter(q, all)
}
func (b *memCal) PutCalendarObject(_ context.Context, p string, c *ical.Calendar, _ *caldav.PutCalendarObjectOptions) (*caldav.CalendarObject, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.objs[p] = c
	o := b.object(p)
	return &o, nil
}
func (b *memCal) DeleteCalendarObject(_ context.Context, p string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.objs, p)
	return nil
}

func TestTasks(t *testing.T) {
	srv := httptest.NewServer(&caldav.Handler{Backend: &memCal{objs: map[string]*ical.Calendar{}}})
	defer srv.Close()
	ctx := context.Background()
	c, _, err := Connect(ctx, srv.Client(), func(*http.Request) error { return nil }, []string{srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	cals, err := c.Calendars(ctx)
	if err != nil || len(cals) != 1 {
		t.Fatalf("calendars %v %v", cals, err)
	}
	home := cals[0].ID
	due := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	href, err := c.SaveTask(ctx, TaskInput{Calendar: home, Title: "Antwort an Lena", Note: "Hamburg", Due: &due, URL: "https://petrel.test/mail?open=3~a"})
	if err != nil {
		t.Fatal(err)
	}
	// An event beside it isn't a task.
	if _, err := c.Save(ctx, Input{Calendar: home, Title: "Meeting", Start: due.Add(9 * time.Hour), End: due.Add(10 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	list, err := c.Tasks(ctx, home)
	if err != nil || len(list) != 1 {
		t.Fatalf("tasks %+v %v", list, err)
	}
	got := list[0]
	if got.Title != "Antwort an Lena" || got.Note != "Hamburg" || got.Done || got.Due == nil || !got.Due.Equal(due) || got.URL != "https://petrel.test/mail?open=3~a" || got.Href != href {
		t.Fatalf("task %+v", got)
	}
	// Done, without its due date; the link stays.
	if _, err := c.SaveTask(ctx, TaskInput{Href: href, Calendar: home, Title: "Antwort an Lena", Done: true}); err != nil {
		t.Fatal(err)
	}
	list, _ = c.Tasks(ctx, home)
	if got = list[0]; !got.Done || got.Due != nil || got.URL == "" || got.Note != "" {
		t.Fatalf("done task %+v", got)
	}
	if _, err := c.SaveTask(ctx, TaskInput{Href: href, Calendar: home, Title: "Antwort an Lena"}); err != nil {
		t.Fatal(err)
	}
	if list, _ = c.Tasks(ctx, home); list[0].Done {
		t.Fatal("still done")
	}
	// A step names its task, also once it is changed.
	step, err := c.SaveTask(ctx, TaskInput{Calendar: home, Parent: got.UID, Title: "Zug buchen"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.SaveTask(ctx, TaskInput{Href: step, Calendar: home, Title: "Zug gebucht", Done: true}); err != nil {
		t.Fatal(err)
	}
	list, _ = c.Tasks(ctx, home)
	for _, x := range list {
		if want := map[string]string{step: got.UID}[x.Href]; x.Parent != want {
			t.Fatalf("parent of %q is %q, want %q", x.Title, x.Parent, want)
		}
	}
	if err := c.Delete(ctx, step); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(ctx, href); err != nil {
		t.Fatal(err)
	}
	if list, _ = c.Tasks(ctx, home); len(list) != 0 {
		t.Fatalf("deleted task still there: %+v", list)
	}
}
