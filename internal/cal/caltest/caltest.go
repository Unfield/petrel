// Package caltest is a small CalDAV server that keeps its events in
// memory, for tests and cmd/devmail.
package caltest

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-webdav/caldav"
)

const (
	principal = "/dav/me/"
	home      = "/dav/me/calendars/"
)

// Server holds the calendars of each user, by name.
type Server struct {
	// Password is what every user signs in with.
	Password string
	// Calendars are the names each user's calendars get.
	Calendars []string

	mu    sync.Mutex
	users map[string]map[string]*ical.Calendar
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	user, pass, ok := r.BasicAuth()
	if !ok || pass != s.Password {
		w.Header().Set("WWW-Authenticate", `Basic realm="caltest"`)
		http.Error(w, "sign in", http.StatusUnauthorized)
		return
	}
	s.mu.Lock()
	if s.users == nil {
		s.users = map[string]map[string]*ical.Calendar{}
	}
	if s.users[user] == nil {
		s.users[user] = map[string]*ical.Calendar{}
	}
	s.mu.Unlock()
	(&caldav.Handler{Backend: &backend{s: s, user: user}, Prefix: "/dav"}).ServeHTTP(w, r)
}

type backend struct {
	s    *Server
	user string
}

func (b *backend) CurrentUserPrincipal(context.Context) (string, error) { return principal, nil }
func (b *backend) CalendarHomeSetPath(context.Context) (string, error)  { return home, nil }
func (b *backend) CreateCalendar(context.Context, *caldav.Calendar) error {
	return fmt.Errorf("caltest: calendars can't be added")
}

func (b *backend) ListCalendars(context.Context) ([]caldav.Calendar, error) {
	out := []caldav.Calendar{}
	for _, name := range b.s.Calendars {
		out = append(out, caldav.Calendar{Path: home + strings.ToLower(name) + "/", Name: name, SupportedComponentSet: []string{ical.CompEvent, ical.CompToDo}})
	}
	return out, nil
}

func (b *backend) GetCalendar(ctx context.Context, path string) (*caldav.Calendar, error) {
	list, _ := b.ListCalendars(ctx)
	for _, c := range list {
		if c.Path == path {
			return &c, nil
		}
	}
	return nil, notFound(path)
}

func notFound(path string) error {
	return fmt.Errorf("caltest: %s isn't there", path)
}

func object(path string, c *ical.Calendar) caldav.CalendarObject {
	return caldav.CalendarObject{Path: path, ETag: fmt.Sprintf("%p", c), Data: c}
}

func (b *backend) GetCalendarObject(_ context.Context, path string, _ *caldav.CalendarCompRequest) (*caldav.CalendarObject, error) {
	b.s.mu.Lock()
	defer b.s.mu.Unlock()
	c, ok := b.s.users[b.user][path]
	if !ok {
		return nil, notFound(path)
	}
	o := object(path, c)
	return &o, nil
}

func (b *backend) ListCalendarObjects(_ context.Context, path string, _ *caldav.CalendarCompRequest) ([]caldav.CalendarObject, error) {
	b.s.mu.Lock()
	defer b.s.mu.Unlock()
	out := []caldav.CalendarObject{}
	for p, c := range b.s.users[b.user] {
		if strings.HasPrefix(p, path) {
			out = append(out, object(p, c))
		}
	}
	return out, nil
}

// QueryCalendarObjects answers by component only: clients check the times
// of what they get.
func (b *backend) QueryCalendarObjects(ctx context.Context, path string, q *caldav.CalendarQuery) ([]caldav.CalendarObject, error) {
	list, err := b.ListCalendarObjects(ctx, path, nil)
	if err != nil {
		return nil, err
	}
	out := []caldav.CalendarObject{}
	for _, o := range list {
		has := len(q.CompFilter.Comps) == 0
		for _, f := range q.CompFilter.Comps {
			for _, ch := range o.Data.Children {
				has = has || ch.Name == f.Name
			}
		}
		if has {
			out = append(out, o)
		}
	}
	return out, nil
}

func (b *backend) PutCalendarObject(_ context.Context, path string, c *ical.Calendar, _ *caldav.PutCalendarObjectOptions) (*caldav.CalendarObject, error) {
	b.s.mu.Lock()
	defer b.s.mu.Unlock()
	b.s.users[b.user][path] = c
	o := object(path, c)
	return &o, nil
}

func (b *backend) DeleteCalendarObject(_ context.Context, path string) error {
	b.s.mu.Lock()
	defer b.s.mu.Unlock()
	if _, ok := b.s.users[b.user][path]; !ok {
		return notFound(path)
	}
	delete(b.s.users[b.user], path)
	return nil
}
