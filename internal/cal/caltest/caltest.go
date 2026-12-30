// Package caltest is a small CalDAV server that keeps its events in
// memory, for tests and cmd/devmail.
package caltest

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"slices"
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
	// NoRename answers renaming as servers without it do.
	NoRename bool
	// Colors keeps calendars' colours, as Apple's and keel's servers do.
	Colors bool
	// Schedules answers invitations as RFC 6638's servers do: a guest whose
	// status changes on an event the calendar has. Replied notes them.
	Schedules bool
	Replied   []string

	mu    sync.Mutex
	users map[string]map[string]*ical.Calendar
	// lists are each user's calendars: Calendars, and what they changed.
	lists map[string][]caldav.Calendar
	// colors are by user and path.
	colors map[string]string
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
		s.lists = map[string][]caldav.Calendar{}
		s.colors = map[string]string{}
	}
	if s.users[user] == nil {
		s.users[user] = map[string]*ical.Calendar{}
		for _, name := range s.Calendars {
			s.lists[user] = append(s.lists[user], calendar(home+strings.ToLower(name)+"/", name))
		}
	}
	s.mu.Unlock()
	if s.manage(w, r, user) {
		return
	}
	(&caldav.Handler{Backend: &backend{s: s, user: user, quiet: r.Header.Get("Schedule-Reply") == "F"}, Prefix: "/dav"}).ServeHTTP(w, r)
}

func calendar(path, name string) caldav.Calendar {
	return caldav.Calendar{Path: path, Name: name, SupportedComponentSet: []string{ical.CompEvent, ical.CompToDo}}
}

// manage renames and removes calendars, which go-webdav's handler can't.
func (s *Server) manage(w http.ResponseWriter, r *http.Request, user string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	at := slices.IndexFunc(s.lists[user], func(c caldav.Calendar) bool { return c.Path == r.URL.Path })
	if r.Method == "PROPFIND" && r.URL.Path == principal && s.Schedules {
		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
		if !bytes.Contains(body, []byte("schedule-outbox-URL")) {
			return false
		}
		w.WriteHeader(http.StatusMultiStatus)
		fmt.Fprintf(w, `<D:multistatus xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav"><D:response><D:href>%s</D:href><D:propstat><D:prop><C:schedule-outbox-URL><D:href>%soutbox/</D:href></C:schedule-outbox-URL></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response></D:multistatus>`, principal, principal)
		return true
	}
	if r.Method == "PROPFIND" && r.URL.Path == home && s.Colors {
		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
		if !bytes.Contains(body, []byte("calendar-color")) {
			return false
		}
		w.WriteHeader(http.StatusMultiStatus)
		fmt.Fprint(w, `<D:multistatus xmlns:D="DAV:" xmlns:A="http://apple.com/ns/ical/">`)
		for _, c := range s.lists[user] {
			if color := s.colors[user+c.Path]; color != "" {
				fmt.Fprintf(w, `<D:response><D:href>%s</D:href><D:propstat><D:prop><A:calendar-color>%s</A:calendar-color></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>`, c.Path, color)
			}
		}
		fmt.Fprint(w, `</D:multistatus>`)
		return true
	}
	switch {
	case at < 0:
		return false
	case r.Method == http.MethodDelete:
		for p := range s.users[user] {
			if strings.HasPrefix(p, r.URL.Path) {
				delete(s.users[user], p)
			}
		}
		s.lists[user] = slices.Delete(s.lists[user], at, at+1)
		w.WriteHeader(http.StatusNoContent)
		return true
	case r.Method == "PROPPATCH" && !s.NoRename:
		var in struct {
			Name  string `xml:"DAV: set>prop>displayname"`
			Color string `xml:"set>prop>calendar-color"`
		}
		if err := xml.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return true
		}
		status := "200 OK"
		switch {
		case in.Color == "":
			s.lists[user][at].Name = in.Name
		case s.Colors:
			s.colors[user+r.URL.Path] = in.Color + "FF" // as Apple writes them
		default:
			status = "403 Forbidden"
		}
		w.WriteHeader(http.StatusMultiStatus)
		fmt.Fprintf(w, `<D:multistatus xmlns:D="DAV:"><D:response><D:href>%s</D:href><D:propstat><D:prop><D:displayname/></D:prop><D:status>HTTP/1.1 %s</D:status></D:propstat></D:response></D:multistatus>`, r.URL.Path, status)
		return true
	}
	return false
}

type backend struct {
	s    *Server
	user string
	// quiet: the request asks not to tell the organizer.
	quiet bool
}

func (b *backend) CurrentUserPrincipal(context.Context) (string, error) { return principal, nil }
func (b *backend) CalendarHomeSetPath(context.Context) (string, error)  { return home, nil }
func (b *backend) CreateCalendar(_ context.Context, c *caldav.Calendar) error {
	b.s.mu.Lock()
	defer b.s.mu.Unlock()
	b.s.lists[b.user] = append(b.s.lists[b.user], calendar(c.Path, c.Name))
	return nil
}

func (b *backend) ListCalendars(context.Context) ([]caldav.Calendar, error) {
	b.s.mu.Lock()
	defer b.s.mu.Unlock()
	return slices.Clone(b.s.lists[b.user]), nil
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
	if was := b.s.users[b.user][path]; b.s.Schedules && was != nil && !b.quiet && !strings.Contains(path, "/shared-") {
		if s := status(c, b.user); s != "" && s != status(was, b.user) {
			b.s.Replied = append(b.s.Replied, s)
		}
	}
	b.s.users[b.user][path] = c
	o := object(path, c)
	return &o, nil
}

// status is what user answered to the whole event.
func status(c *ical.Calendar, user string) string {
	for _, ch := range c.Children {
		if ch.Name != ical.CompEvent || ch.Props.Get(ical.PropRecurrenceID) != nil {
			continue
		}
		for _, p := range ch.Props[ical.PropAttendee] {
			if strings.EqualFold(p.Value, "mailto:"+user) {
				return p.Params.Get(ical.ParamParticipationStatus)
			}
		}
	}
	return ""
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
