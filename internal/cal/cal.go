// Package cal is Petrel's calendar: CalDAV (RFC 4791) on the mail
// account's server, and iTIP invitations (RFC 5546) that arrive by mail.
package cal

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-webdav"
	"github.com/emersion/go-webdav/caldav"
	"github.com/teambition/rrule-go"
)

// ErrNoCalendar: the server has no CalDAV calendars Petrel could find.
var ErrNoCalendar = errors.New("cal: no calendars found")

// Calendar is one of an account's calendars.
type Calendar struct {
	ID   string `json:"id"` // its path on the server
	Name string `json:"name"`
	// Color is the one the server keeps, as #rrggbb, or "".
	Color string `json:"color,omitempty"`
}

// Person is an organizer or attendee.
type Person struct {
	Email  string `json:"email"`
	Name   string `json:"name,omitempty"`
	Status string `json:"status,omitempty"` // ACCEPTED, DECLINED, TENTATIVE, NEEDS-ACTION
	// Kind is room or resource (CUTYPE) for a room or equipment, "" for a person.
	Kind string `json:"kind,omitempty"`
}

// Event is an event, or one occurrence of a repeating one.
type Event struct {
	// Href is the event's resource on the server; with Start it names an
	// occurrence.
	Href        string    `json:"href"`
	Calendar    string    `json:"calendar"`
	UID         string    `json:"uid"`
	Title       string    `json:"title"`
	Start       time.Time `json:"start"`
	End         time.Time `json:"end"`
	AllDay      bool      `json:"allDay"`
	Location    string    `json:"location,omitempty"`
	Description string    `json:"description,omitempty"`
	// Repeat is daily, weekly, monthly or yearly for a simple repeating
	// event, "custom" for any other rule.
	Repeat string `json:"repeat,omitempty"`
	// Rule is a custom rule the editor can show and change.
	Rule *Rule `json:"rule,omitempty"`
	// Occurrence names one of a series: when it starts by the series' rule.
	Occurrence *time.Time `json:"occurrence,omitempty"`
	// Exception: this one was changed apart from its series.
	Exception bool `json:"exception,omitempty"`
	// Away marks an absence (out of office); on keel it turns on the
	// mailbox's vacation reply for the event's time.
	Away bool `json:"away,omitempty"`
	// Focus marks focus time: notifications of new mail wait until its end.
	Focus bool `json:"focus,omitempty"`
	// Place says where its owner works that day: PlaceOffice and so on.
	Place string `json:"place,omitempty"`
	// Show is ShowBusy or ShowFree, or "" where the event doesn't say.
	Show string `json:"show,omitempty"`
	// Private: others who see the calendar only learn when it is.
	Private bool `json:"private,omitempty"`
	// Tint is the event's own colour, by its CSS name; "" is its calendar's.
	Tint string `json:"tint,omitempty"`
	// Cancelled: called off, but kept in the calendar.
	Cancelled bool `json:"cancelled,omitempty"`
	// URL is the event's link, such as its video call (keel Chat).
	URL string `json:"url,omitempty"`
	// Files are links to files, and files inside the event.
	Files []File `json:"files,omitempty"`
	// Reminder is how many minutes before the start a reminder goes off.
	Reminder  *int     `json:"reminder,omitempty"`
	Organizer *Person  `json:"organizer,omitempty"`
	Attendees []Person `json:"attendees,omitempty"`
}

// Auth adds credentials to requests.
type Auth func(*http.Request) error

type authed struct {
	c    *http.Client
	auth Auth
}

func (a authed) Do(req *http.Request) (*http.Response, error) {
	if err := a.auth(req); err != nil {
		return nil, err
	}
	if req.Method == http.MethodPut && req.Context().Value(answered{}) != nil {
		req.Header.Set("Schedule-Reply", "F")
	}
	return a.c.Do(req)
}

type answered struct{}

// Answered is ctx for saving an answer the organizer was mailed already: a
// server that would do so too is asked not to (RFC 6638, 8.1).
func Answered(ctx context.Context) context.Context {
	return context.WithValue(ctx, answered{}, true)
}

// Client is a connection to an account's calendars.
type Client struct {
	c    *caldav.Client
	home string
	// raw and base send requests go-webdav has no call for (sharing).
	raw  authed
	base string
	// principal is the user's principal (scheduling outbox, address books).
	principal string
}

// Connect finds the calendars at one of the candidate addresses: the
// first that has a calendar home answers.
func Connect(ctx context.Context, hc *http.Client, auth Auth, candidates []string) (*Client, string, error) {
	h := authed{hc, auth}
	var last error = ErrNoCalendar
	for _, base := range candidates {
		c, err := caldav.NewClient(h, base)
		if err != nil {
			last = err
			continue
		}
		wc, _ := webdav.NewClient(h, base)
		principal, err := wc.FindCurrentUserPrincipal(ctx)
		if err != nil {
			last = err
			continue
		}
		home, err := c.FindCalendarHomeSet(ctx, principal)
		if err != nil {
			last = err
			continue
		}
		return &Client{c: c, home: home, raw: h, base: base, principal: principal}, base, nil
	}
	return nil, "", last
}

// Calendars lists the calendars that hold events.
func (c *Client) Calendars(ctx context.Context) ([]Calendar, error) {
	colors := make(chan map[string]string, 1)
	go func() { colors <- c.colors(ctx) }()
	list, err := c.c.FindCalendars(ctx, c.home)
	if err != nil {
		return nil, err
	}
	out := []Calendar{}
	for _, cal := range list {
		events := len(cal.SupportedComponentSet) == 0
		for _, comp := range cal.SupportedComponentSet {
			events = events || comp == ical.CompEvent
		}
		if !events {
			continue
		}
		name := cal.Name
		if name == "" {
			name = strings.Trim(cal.Path[strings.LastIndex(strings.TrimSuffix(cal.Path, "/"), "/")+1:], "/")
		}
		out = append(out, Calendar{ID: cal.Path, Name: name})
	}
	if len(out) == 0 {
		return nil, ErrNoCalendar
	}
	kept := <-colors
	for i, x := range out {
		out[i].Color = kept[strings.TrimSuffix(x.ID, "/")]
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Events lists the events in a calendar between from and to, repeating
// events as their occurrences.
func (c *Client) Events(ctx context.Context, calendar string, from, to time.Time) ([]Event, error) {
	objs, err := c.query(ctx, calendar, ical.CompEvent, from, to)
	if err != nil {
		return nil, err
	}
	out := []Event{}
	deadline := time.Now().Add(maxExpand)
	for _, o := range objs {
		out = append(out, expand(o.data, o.path, calendar, from, to, deadline)...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
	return out, nil
}

// read reads one VEVENT.
func read(comp *ical.Component) Event {
	e := Event{}
	e.UID, _ = comp.Props.Text(ical.PropUID)
	e.Title, _ = comp.Props.Text(ical.PropSummary)
	e.Location, _ = comp.Props.Text(ical.PropLocation)
	e.Description, _ = comp.Props.Text(ical.PropDescription)
	e.Away, e.Focus, e.Place = IsAway(comp), IsFocus(comp), Place(comp)
	e.Show, e.Private = Show(comp), IsPrivate(comp)
	e.Tint, e.Cancelled = Tint(comp), IsCancelled(comp)
	e.Reminder = Reminder(comp)
	e.URL = linkOf(comp)
	e.Files = Files(comp)
	ev := &ical.Event{Component: comp}
	e.Start, _ = ev.DateTimeStart(time.Local)
	e.End, _ = ev.DateTimeEnd(time.Local)
	if p := comp.Props.Get(ical.PropDateTimeStart); p != nil && p.ValueType() == ical.ValueDate {
		e.AllDay = true
		e.Start, e.End = DayOf(e.Start), DayOf(e.End)
	}
	if e.End.IsZero() || !e.End.After(e.Start) {
		if e.AllDay {
			e.End = e.Start.AddDate(0, 0, 1)
		} else {
			e.End = e.Start.Add(time.Hour)
		}
	}
	if p := comp.Props.Get(ical.PropRecurrenceRule); p != nil {
		e.Repeat = "custom"
		switch r := strings.ToUpper(p.Value); {
		case r == "FREQ=DAILY":
			e.Repeat = "daily"
		case r == "FREQ=WEEKLY":
			e.Repeat = "weekly"
		case r == "FREQ=MONTHLY":
			e.Repeat = "monthly"
		case r == "FREQ=YEARLY":
			e.Repeat = "yearly"
		default:
			e.Rule = readRule(comp)
		}
	}
	if p := comp.Props.Get(ical.PropOrganizer); p != nil {
		e.Organizer = person(p)
	}
	for _, p := range comp.Props[ical.PropAttendee] {
		e.Attendees = append(e.Attendees, *person(&p))
	}
	return e
}

func person(p *ical.Prop) *Person {
	email := p.Value
	if i := strings.Index(strings.ToLower(email), "mailto:"); i >= 0 {
		email = email[i+len("mailto:"):]
	}
	out := &Person{Email: strings.ToLower(email), Name: p.Params.Get(ical.ParamCommonName), Status: strings.ToUpper(p.Params.Get(ical.ParamParticipationStatus))}
	switch strings.ToUpper(p.Params.Get(ical.ParamCalendarUserType)) {
	case "ROOM":
		out.Kind = "room"
	case "RESOURCE":
		out.Kind = "resource"
	}
	return out
}

// expand turns a calendar object's events into occurrences in [from, to):
// the series, less the dates its exceptions move, plus the exceptions.
// Past the deadline a series shows its first date only: many costly ones
// together mustn't hold up the calendar.
func expand(data *ical.Calendar, href, calendar string, from, to, deadline time.Time) []Event {
	var out []Event
	moved := map[int64]bool{}
	var master *ical.Component
	for _, comp := range data.Children {
		if comp.Name != ical.CompEvent {
			continue
		}
		if p := comp.Props.Get(ical.PropRecurrenceID); p != nil {
			e := read(comp)
			if t, err := p.DateTime(time.Local); err == nil {
				moved[t.Unix()] = true
				at, _ := instant(p)
				e.Occurrence, e.Exception = &at, true
			}
			e.Href, e.Calendar = href, calendar
			if e.End.After(from) && e.Start.Before(to) {
				out = append(out, e)
			}
			continue
		}
		master = comp
	}
	if master == nil {
		return out
	}
	e := read(master)
	e.Href, e.Calendar = href, calendar
	if master.Props.Get(ical.PropRecurrenceRule) == nil {
		if e.End.After(from) && e.Start.Before(to) {
			out = append(out, e)
		}
		return out
	}
	readableDates(master)
	dates, err := recurrences(master)
	if err != nil || dates == nil || time.Now().After(deadline) {
		// A rule Petrel can't read: the first one is still shown, on its day.
		if e.End.After(from) && e.Start.Before(to) {
			out = append(out, e)
		}
		return out
	}
	length := e.End.Sub(e.Start)
	steps, shown := 0, 0
	for start := range dates {
		if steps++; steps%1024 == 0 && time.Now().After(deadline) {
			break
		}
		if start.Before(from.Add(-length)) {
			continue
		}
		if e.AllDay && !DayOf(start).Before(to) || !e.AllDay && !start.Before(to) {
			break
		}
		if shown++; shown > maxShown {
			break
		}
		if moved[start.Unix()] {
			continue
		}
		o := e
		if e.AllDay {
			start = DayOf(start)
		}
		o.Start, o.End = start, start.Add(length)
		o.Occurrence = &start
		out = append(out, o)
	}
	return out
}

// DayOf is midnight UTC of t's calendar date: how all-day events go out,
// whatever zone the server runs in, so clients read the date in UTC.
func DayOf(t time.Time) time.Time {
	if t.IsZero() {
		return t
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// NearestDay is the date an all-day start or end means: clients send the
// day's local midnight, which in any zone from UTC-12 to UTC+12 lies
// within twelve hours of that date's midnight UTC.
func NearestDay(t time.Time) time.Time {
	if t.IsZero() {
		return t
	}
	return t.UTC().Add(12 * time.Hour).Truncate(24 * time.Hour)
}

// NewUID makes a UID for a new event.
func NewUID() string { return newUID() }

func newUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b) + "@petrel"
}

// Input is an event to save.
type Input struct {
	Href        string // "" for a new event
	Calendar    string
	Title       string
	Start, End  time.Time
	AllDay      bool
	Location    string
	Description string
	Repeat      string // "", daily, weekly, monthly, yearly; "custom" keeps the rule, or sets Rule
	Rule        *Rule
	Away        bool    // out of office
	Focus       *bool   // focus time; nil keeps what the event has
	Place       *string // where its owner works, "" for nothing of it; nil keeps what the event has
	Show        string  // ShowBusy or ShowFree; "" keeps what the event has
	Private     *bool   // nil keeps what the event has
	Tint        *string // its own colour, "" for the calendar's; nil keeps what the event has
	UID         string  // for a new event: its UID ("" makes one)
	URL         string  // the event's link (video call); "" removes it
	Files       []File  // the files it links to; nil keeps what the event has
	// Reminder: minutes before the start; NoReminder removes it, nil keeps
	// what the event has.
	Reminder *int
	// Invite: set the attendees to Attendees, with Organizer as organizer
	// (the server sends the invitations). Without it they stay as they are.
	Invite    bool
	Organizer Person
	Attendees []Person
	// Occurrence is the one of a series that was edited, as Event gives it;
	// Scope says whether only it changes (ScopeThis) or every one. Without
	// it, the one nearest to Start is meant.
	Occurrence time.Time
	Scope      string
	// Zone is the user's time zone: a series keeps its time of day there
	// when the clocks change.
	Zone string
}

// Save creates or changes an event. Changing a repeating event changes
// the series, keeping its exceptions and anything Petrel doesn't edit,
// or only one of its occurrences (Scope).
func (c *Client) Save(ctx context.Context, in Input) (string, error) {
	s, err := c.SaveKeep(ctx, in)
	return s.Href, err
}

// Saved is what became of an event.
type Saved struct {
	Href string
	// Before is what a series was like before all of it or its later part
	// changed, for Restore.
	Before []byte
}

// SaveKeep is Save, and keeps what a series was like.
func (c *Client) SaveKeep(ctx context.Context, in Input) (Saved, error) {
	var calData *ical.Calendar
	var comp *ical.Component
	var exceptions []*ical.Component
	var before []byte
	href := in.Href
	if href != "" {
		var err error
		if calData, err = c.get(ctx, href); err != nil {
			return Saved{}, err
		}
		if locked(href, calData) {
			return Saved{}, ErrPrivate
		}
		comp, exceptions = split(calData)
		if comp == nil && len(exceptions) > 0 && in.Scope == ScopeThis {
			comp = exceptions[0] // invited to single dates of a series
		}
		if comp == nil {
			return Saved{}, errors.New("cal: the event is empty")
		}
		if in.Scope != ScopeThis && comp.Props.Get(ical.PropRecurrenceRule) != nil {
			before, _ = Encode(calData) // without it there's no way back, but the change goes on
		}
	} else {
		calData = ical.NewCalendar()
		calData.Props.SetText(ical.PropVersion, "2.0")
		calData.Props.SetText(ical.PropProductID, "-//Petrel//Petrel//EN")
		comp = ical.NewComponent(ical.CompEvent)
		uid := in.UID
		if uid == "" || len(uid) > 255 || strings.ContainsAny(uid, "/\\\r\n") {
			uid = newUID()
		}
		comp.Props.SetText(ical.PropUID, uid)
		calData.Children = append(calData.Children, comp)
		href = strings.TrimSuffix(in.Calendar, "/") + "/" + url.PathEscape(uid) + ".ics"
	}
	if in.AllDay {
		in.Start, in.End = NearestDay(in.Start), NearestDay(in.End)
	}
	zone := in.Zone
	if len(exceptions) > 0 || comp.Props.Get(ical.PropExceptionDates) != nil {
		zone = "" // its dates are told apart by the zone it has
	}
	loc := zoneOf(comp, zone)
	series := in.Href != "" && comp.Props.Get(ical.PropRecurrenceRule) != nil
	one, later := false, false
	if series {
		splitDates(comp)
		first := comp.Props.Get(ical.PropDateTimeStart)
		start, _ := instant(first)
		if later = in.Scope == ScopeFollowing && in.Occurrence.After(start); later {
			// The later ones become a series of their own, and that changes.
			var err error
			if comp, exceptions, err = following(calData, comp, exceptions, in.Occurrence); err != nil {
				return Saved{}, err
			}
			href = in.Href[:strings.LastIndex(in.Href, "/")+1] + url.PathEscape(uidOf(comp)) + ".ics"
			first = comp.Props.Get(ical.PropDateTimeStart)
			start, _ = instant(first)
		}
		at := in.Occurrence
		if at.IsZero() {
			at = start
			if near, ok := nearest(comp, in.Start); ok && in.Start.After(start) {
				at = near
			}
		}
		if one = in.Scope == ScopeThis; one {
			comp = exception(calData, comp, exceptions, at, loc)
		} else if in.AllDay == isDate(first) {
			// The one edited moves; the series moves with it.
			length := in.End.Sub(in.Start)
			if in.Repeat != "custom" || in.Rule != nil {
				comp.Props.Del(ical.PropRecurrenceRule) // another one follows
			}
			moved, err := shift(comp, exceptions, at, in.Start, in.AllDay, loc)
			if err != nil {
				return Saved{}, err
			}
			in.Start, in.End = moved, moved.Add(length)
			if in.Repeat == "" { // no series any more
				comp.Props.Del(ical.PropExceptionDates)
				comp.Props.Del(ical.PropRecurrenceDates)
				calData.Children = slices.DeleteFunc(calData.Children, func(ch *ical.Component) bool { return slices.Contains(exceptions, ch) })
			}
		} else {
			// Days instead of times, or the other way round: what was left
			// out or changed can't be told apart any more.
			comp.Props.Del(ical.PropExceptionDates)
			calData.Children = slices.DeleteFunc(calData.Children, func(ch *ical.Component) bool { return slices.Contains(exceptions, ch) })
			length := in.End.Sub(in.Start)
			if !in.AllDay {
				days := int(DayOf(in.Start.In(loc)).Sub(at).Hours() / 24)
				f := start.AddDate(0, 0, days)
				s := in.Start.In(loc)
				in.Start = time.Date(f.Year(), f.Month(), f.Day(), s.Hour(), s.Minute(), 0, 0, loc)
			} else {
				days := int(in.Start.Sub(DayOf(at.In(loc))).Hours() / 24)
				in.Start = DayOf(start.In(loc)).AddDate(0, 0, days)
			}
			in.End = in.Start.Add(length)
		}
	}
	if !series && (in.Repeat == "" || comp.Props.Get(ical.PropRecurrenceID) != nil) {
		loc = time.UTC // a single time is the same everywhere
	}
	comp.Props.SetDateTime(ical.PropDateTimeStamp, time.Now().UTC())
	comp.Props.SetText(ical.PropSummary, in.Title)
	setOptional(comp, ical.PropLocation, in.Location)
	setOptional(comp, ical.PropDescription, in.Description)
	if in.URL != linkOf(comp) {
		// The old one goes; one that isn't a web address was never shown.
		for _, name := range append([]string{ical.PropURL}, callLinks...) {
			if p := comp.Props.Get(name); p != nil && webLink(strings.TrimSpace(p.Value)) {
				comp.Props.Del(name)
			}
		}
	}
	if in.URL != "" && in.URL != linkOf(comp) {
		up := ical.NewProp(ical.PropURL)
		up.SetValueType(ical.ValueURI)
		up.Value = in.URL
		comp.Props.Set(up)
	}
	if in.Files != nil {
		was := Files(comp)
		SetLinks(comp, in.Files)
		if !one {
			for _, ch := range exceptions {
				followLinks(ch, was, in.Files)
			}
		}
	}
	SetAway(comp, in.Away)
	if in.Focus != nil {
		SetFocus(comp, *in.Focus)
		if !one {
			for _, ch := range exceptions {
				SetFocus(ch, *in.Focus)
			}
		}
	}
	if in.Place != nil {
		SetPlace(comp, *in.Place)
	}
	if in.Show != "" {
		SetShow(comp, in.Show)
	}
	if in.Private != nil {
		SetPrivate(comp, *in.Private)
		if !one { // nor may a single date tell what the series doesn't
			for _, ch := range exceptions {
				SetPrivate(ch, *in.Private)
			}
		}
	}
	if in.Tint != nil && *in.Tint != Tint(comp) {
		was := Tint(comp)
		SetTint(comp, *in.Tint)
		if !one { // dates with a colour of their own keep it
			for _, ch := range exceptions {
				if Tint(ch) == was {
					SetTint(ch, *in.Tint)
				}
			}
		}
	}
	if in.Reminder != nil {
		SetReminder(comp, *in.Reminder, in.Title)
	}
	if in.Invite {
		SetAttendees(comp, in.Organizer, in.Attendees)
	}
	comp.Props.Del(ical.PropDuration)
	if in.AllDay {
		comp.Props.SetDate(ical.PropDateTimeStart, in.Start)
		end := in.End
		if !end.After(in.Start) {
			end = in.Start.AddDate(0, 0, 1)
		}
		comp.Props.SetDate(ical.PropDateTimeEnd, end)
	} else {
		comp.Props.SetDateTime(ical.PropDateTimeStart, in.Start.In(loc))
		comp.Props.SetDateTime(ical.PropDateTimeEnd, in.End.In(loc))
	}
	if !one && comp.Props.Get(ical.PropRecurrenceID) == nil && (in.Repeat != "custom" || in.Rule != nil) {
		comp.Props.Del(ical.PropRecurrenceRule)
		if in.Repeat == "custom" {
			setRule(comp, in.Rule.option(in.Start, in.AllDay, loc), in.AllDay)
		} else if f, ok := freqs[in.Repeat]; ok {
			comp.Props.SetRecurrenceRule(&rrule.ROption{Freq: f})
		}
	}
	switch {
	case in.Href != "" && comp.Props.Get(ical.PropOrganizer) != nil && !in.Invite:
		// What only I see changed, such as its colour: the number is the
		// organizer's, and theirs would look older than mine.
	case in.Href != "":
		bump(comp)
	default:
		sp := ical.NewProp(ical.PropSequence)
		sp.Value = "0"
		comp.Props.Set(sp)
	}
	addZones(calData)
	if _, err := c.c.PutCalendarObject(ctx, href, calData); err != nil {
		return Saved{}, err
	}
	if later {
		if err := c.DeleteOccurrence(ctx, in.Href, in.Occurrence, ScopeFollowing); err != nil {
			_ = c.Delete(ctx, href) // or they'd be there twice
			return Saved{}, err
		}
	}
	return Saved{Href: href, Before: before}, nil
}

// bump counts a change, so invitees' calendars take the newest. An event
// without a count is at 0, and one a server stored with another value type
// (SEQUENCE;VALUE=TEXT:3) still counts: starting over would make the change
// look older than what the invitees have.
func bump(comp *ical.Component) {
	sp := ical.NewProp(ical.PropSequence)
	sp.Value = strconv.Itoa(sequence(comp) + 1)
	comp.Props.Set(sp)
}

func sequence(comp *ical.Component) int {
	seq := 0
	if p := comp.Props.Get(ical.PropSequence); p != nil {
		seq, _ = strconv.Atoi(strings.TrimSpace(p.Value))
	}
	return max(seq, 0)
}

func setOptional(comp *ical.Component, name, value string) {
	if value == "" {
		comp.Props.Del(name)
	} else {
		comp.Props.SetText(name, value)
	}
}

// Delete removes an event, all of its occurrences.
func (c *Client) Delete(ctx context.Context, href string) error {
	return c.c.RemoveAll(ctx, href)
}

// PutRaw stores a calendar object as it is, such as an accepted
// invitation.
func (c *Client) PutRaw(ctx context.Context, calendar string, data *ical.Calendar) (string, error) {
	uid := ""
	for _, ch := range data.Children {
		if ch.Name == ical.CompEvent {
			uid, _ = ch.Props.Text(ical.PropUID)
		}
	}
	if uid == "" {
		uid = newUID()
	}
	href := strings.TrimSuffix(calendar, "/") + "/" + url.PathEscape(strings.ReplaceAll(uid, "/", "_")) + ".ics"
	_, err := c.c.PutCalendarObject(ctx, href, data)
	return href, err
}

// Encode writes iCalendar data.
func Encode(c *ical.Calendar) ([]byte, error) {
	var b bytes.Buffer
	err := ical.NewEncoder(&b).Encode(c)
	return b.Bytes(), err
}
