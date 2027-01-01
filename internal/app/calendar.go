package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Unfield/Tern/kit"
	"github.com/emersion/go-ical"
	"github.com/emersion/go-webdav/caldav"

	"petrel/internal/cal"
	"petrel/internal/mail"
)

// Calendars come from the mail account's provider over CalDAV, signed in
// the same way as its mail.

// CalendarView is one calendar, of one account.
type CalendarView struct {
	ID      string `json:"id"` // global: account~path
	Account int64  `json:"account"`
	Email   string `json:"email"`
	Name    string `json:"name"`
	Color   string `json:"color"`
	// Shared: a colleague's calendar shared with this mailbox (keel).
	Shared bool `json:"shared,omitempty"`
	// Meetings: events can get a video call in keel Chat.
	Meetings bool `json:"meetings,omitempty"`
	// Kept: the colour is the server's own, not one Petrel picked.
	Kept bool `json:"kept,omitempty"`
}

// EventView is an event with global IDs.
type EventView struct {
	cal.Event
	ID       string `json:"id"`       // account~href
	Calendar string `json:"calendar"` // account~path
	Account  int64  `json:"account"`
	Color    string `json:"color"`
	// Locked: private, in someone else's calendar. Only its time is told.
	Locked bool `json:"locked,omitempty"`
}

var calColors = []string{"#3b6cf6", "#0f9d8f", "#e8590c", "#7c5cff", "#e64980", "#2f9e44", "#d6336c", "#1c7ed6"}

type calEntry struct {
	client    *cal.Client
	calendars []cal.Calendar
	err       error
	at        time.Time
}

var calCache = struct {
	sync.Mutex
	m map[int64]calEntry
	// forgotten counts how often each was: what was asked for before that is
	// old by the time it's there.
	forgotten map[int64]int
}{m: map[int64]calEntry{}, forgotten: map[int64]int{}}

// calCandidates are the addresses to look for an account's calendars at,
// most likely first.
func calCandidates(ctx context.Context, s mail.Settings, email string) []string {
	if s.CalDAV != "" {
		return []string{s.CalDAV}
	}
	var out []string
	add := func(u string) {
		for _, x := range out {
			if x == u {
				return
			}
		}
		out = append(out, u)
	}
	if s.JMAPURL != "" {
		if u, err := url.Parse(s.JMAPURL); err == nil {
			add(u.Scheme + "://" + u.Host + "/.well-known/caldav")
		}
	}
	domain := email[strings.LastIndexByte(email, '@')+1:]
	sctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	if u, err := caldav.DiscoverContextURL(sctx, domain); err == nil && u != "" {
		add(u)
	}
	cancel()
	add("https://" + domain + "/.well-known/caldav")
	if s.Incoming.Host != "" && !strings.EqualFold(s.Incoming.Host, domain) {
		add("https://" + s.Incoming.Host + "/.well-known/caldav")
	}
	return out
}

// calClient connects to an account's calendars, once every few minutes.
func (m *MailAccounts) calClient(ctx context.Context, userID, account int64) (*cal.Client, []cal.Calendar, error) {
	calCache.Lock()
	e, ok := calCache.m[account]
	turn := calCache.forgotten[account]
	calCache.Unlock()
	if ok && time.Since(e.at) < 10*time.Minute {
		return e.client, e.calendars, e.err
	}
	s, err := m.get(ctx, userID, account)
	if err != nil {
		return nil, nil, err
	}
	creds := s.creds
	opts := m.opts
	if isKeel(creds) {
		// keel's mailboxes share the user's grant; its calendars serve the
		// account Keel-Account names.
		if err := m.keelCreds(ctx, s.owner, &creds); err != nil {
			return nil, nil, err
		}
		opts.Refresh = m.keelRefresher(s.owner)
	}
	auth := func(r *http.Request) error {
		if isKeel(s.creds) && s.settings.AccountID != "" {
			r.Header.Set("Keel-Account", s.settings.AccountID)
		}
		if creds.OAuth != nil {
			tok, err := mail.AccessToken(r.Context(), &creds, opts)
			if err != nil {
				return err
			}
			r.Header.Set("Authorization", "Bearer "+tok)
			return nil
		}
		r.SetBasicAuth(creds.Username, creds.Password)
		return nil
	}
	// Also when the page is gone meanwhile: that it was reloaded would be
	// kept as the server not answering.
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	e = calEntry{at: time.Now()}
	e.client, _, e.err = cal.Connect(cctx, mail.HTTPClient(m.opts, 30*time.Second), auth, calCandidates(cctx, s.settings, s.Email))
	if e.err == nil {
		e.calendars, e.err = e.client.Calendars(cctx)
	}
	if e.err != nil {
		e.client = nil
		// Ask again sooner when it failed: the server may come back.
		e.at = time.Now().Add(-8 * time.Minute)
	}
	calCache.Lock()
	if calCache.forgotten[account] == turn {
		calCache.m[account] = e
	}
	calCache.Unlock()
	return e.client, e.calendars, e.err
}

func forgetCalendars(account int64) {
	calCache.Lock()
	delete(calCache.m, account)
	calCache.forgotten[account]++
	calCache.Unlock()
}

// Calendars lists the calendars of all the user's accounts that have them.
func (m *MailAccounts) Calendars(ctx context.Context, userID int64) ([]CalendarView, error) {
	list, err := m.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	looks := m.looks(ctx, userID)
	out := make([][]CalendarView, len(list))
	var wg sync.WaitGroup
	for i, a := range list {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, cals, err := m.calClient(ctx, userID, a.ID)
			if err != nil {
				return
			}
			meet := false
			if s, err := m.get(ctx, userID, a.ID); err == nil {
				meet = m.meetings(s)
			}
			for j, c := range cals {
				v := CalendarView{ID: GlobalID(a.ID, c.ID), Account: a.ID, Email: a.Email, Name: c.Name, Color: calColors[(i*3+j)%len(calColors)],
					Shared: cal.IsShared(c.ID), Meetings: meet && !cal.IsShared(c.ID)}
				if c.Color != "" {
					v.Color, v.Kept = c.Color, true
				}
				looks[v.ID].on(&v)
				out[i] = append(out[i], v)
			}
		}()
	}
	wg.Wait()
	all := []CalendarView{}
	for _, l := range out {
		all = append(all, l...)
	}
	return all, nil
}

// Events lists the events between from and to in the given calendars, or
// in all of them.
func (m *MailAccounts) Events(ctx context.Context, userID int64, from, to time.Time, only []string) ([]EventView, error) {
	if to.Sub(from) > 400*24*time.Hour || !to.After(from) {
		return nil, kit.Error(http.StatusBadRequest, tr(ctx, "e.calRange"))
	}
	cals, err := m.Calendars(ctx, userID)
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, id := range only {
		want[id] = true
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	out := []EventView{}
	for _, c := range cals {
		if len(want) > 0 && !want[c.ID] {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			client, _, err := m.calClient(ctx, userID, c.Account)
			if err != nil {
				return
			}
			_, path, _ := SplitID(c.ID)
			events, err := client.Events(ctx, path, from, to)
			if err != nil {
				return
			}
			mu.Lock()
			for _, e := range events {
				locked := e.Private && cal.IsShared(path)
				if locked {
					e.Veil(tr(ctx, "cal.private"))
				}
				out = append(out, EventView{Event: e, ID: GlobalID(c.Account, e.Href), Calendar: c.ID, Account: c.Account, Color: c.Color, Locked: locked})
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
	return out, nil
}

// EventInput is an event to save, with global IDs.
type EventInput struct {
	ID          string    `json:"id"` // "" for a new event
	Calendar    string    `json:"calendar" validate:"required"`
	Title       string    `json:"title" validate:"max=500"`
	Start       time.Time `json:"start"`
	End         time.Time `json:"end"`
	AllDay      bool      `json:"allDay"`
	Location    string    `json:"location" validate:"max=500"`
	Description string    `json:"description" validate:"max=10000"`
	Repeat      string    `json:"repeat" validate:"omitempty,oneof=daily|weekly|monthly|yearly|custom"`
	// Rule goes with a custom repeat; left out, the event keeps its rule.
	Rule *cal.Rule `json:"rule" validate:"omitempty"`
	Away bool      `json:"away"`
	// Show and Private: left out, the event keeps what it has.
	Show    string `json:"show" validate:"omitempty,oneof=busy|free"`
	Private *bool  `json:"private"`
	// Tint is the event's own colour, by its CSS name ("" for the
	// calendar's); left out, it keeps what it has.
	Tint *string `json:"tint"`
	// Focus: notifications of new mail wait during the event; left out, the
	// event keeps what it has.
	Focus *bool `json:"focus"`
	// Place says where I work that day; left out, the event keeps it.
	Place *string `json:"place" validate:"omitempty,oneof=office|home|other"`
	// Reminder is minutes before the start (up to a week), -1 for none;
	// left out, the event keeps its reminder.
	Reminder *int `json:"reminder" validate:"omitempty,min=-1,max=10080"`
	// UID of a new event (so its video call can be made before saving).
	UID string `json:"uid" validate:"max=255"`
	// URL is the event's link, such as its video call.
	URL string `json:"url" validate:"omitempty,url,max=2000"`
	// Files the event links to; left out, it keeps them. Files inside the
	// event always stay.
	Files []cal.File `json:"files" validate:"max=100,dive"`
	// Invite sets the attendees (I become the organizer); without it the
	// attendees stay as they are.
	Invite    bool         `json:"invite"`
	Attendees []cal.Person `json:"attendees" validate:"max=100,dive"`
	// Occurrence is the one of a series that was edited, as its event says;
	// Scope is "this" to change only that one, "following" for it and the
	// later ones.
	Occurrence *time.Time `json:"occurrence"`
	Scope      string     `json:"scope" validate:"omitempty,oneof=this following"`
	// Zone is the user's time zone, which a series keeps its time in.
	Zone string `json:"zone" validate:"max=64"`
}

func calError(ctx context.Context, err error) error {
	var ke *kit.HTTPError
	if errors.As(err, &ke) {
		return err
	}
	for sentinel, key := range map[error]string{cal.ErrSeries: "e.calCounterSeries", cal.ErrGone: "e.calGone", cal.ErrTooMany: "e.calImportMany", cal.ErrPrivate: "e.calPrivate"} {
		if errors.Is(err, sentinel) {
			return kit.Error(http.StatusBadRequest, tr(ctx, key, map[string]any{"n": cal.MaxImport}))
		}
	}
	if errors.Is(err, cal.ErrRule) {
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.calRule"))
	}
	var ne net.Error
	if errors.As(err, &ne) || errors.Is(err, mail.ErrBlocked) {
		return kit.Error(http.StatusBadGateway, tr(ctx, "e.calUnreachable"))
	}
	return kit.Error(http.StatusBadGateway, tr(ctx, "e.calServer", map[string]any{"error": err.Error()}))
}

// SavedEvent is an event's ID after saving, and for a series what it was
// like before, for RestoreEvent.
type SavedEvent struct {
	ID     string `json:"id"`
	Before string `json:"before,omitempty"`
}

// maxBefore is the largest series that can be put back.
const maxBefore = 500_000

// RestoreEvent undoes a change of a series: id as it was before, and away
// with the series split off from it, if there is one.
func (m *MailAccounts) RestoreEvent(ctx context.Context, userID int64, id, before, split string) error {
	account, href, ok := SplitID(id)
	if !ok {
		return kit.NotFound()
	}
	other := ""
	if split != "" {
		a, h, ok := SplitID(split)
		if !ok || a != account {
			return kit.NotFound()
		}
		other = h
	}
	client, _, err := m.calClient(ctx, userID, account)
	if err != nil {
		return calError(ctx, err)
	}
	if err := client.Restore(ctx, href, []byte(before), other); err != nil {
		return calError(ctx, err)
	}
	return nil
}

// SaveEvent creates or changes an event.
func (m *MailAccounts) SaveEvent(ctx context.Context, userID int64, in EventInput) (out SavedEvent, err error) {
	account, path, ok := SplitID(in.Calendar)
	if !ok {
		return out, kit.NotFound()
	}
	href := ""
	if in.ID != "" {
		a, h, ok := SplitID(in.ID)
		if !ok || a != account {
			return out, kit.Error(http.StatusBadRequest, tr(ctx, "e.crossAccount"))
		}
		href = h
	}
	if in.Start.IsZero() || in.End.Before(in.Start) {
		return out, kit.Error(http.StatusBadRequest, tr(ctx, "e.calTimes"))
	}
	if strings.TrimSpace(in.Title) == "" {
		in.Title = tr(ctx, "cal.untitled")
	}
	client, _, err := m.calClient(ctx, userID, account)
	if err != nil {
		return out, calError(ctx, err)
	}
	ci := cal.Input{Href: href, Calendar: path, Title: in.Title, Start: in.Start, End: in.End, AllDay: in.AllDay,
		Location: in.Location, Description: in.Description, Repeat: in.Repeat, Rule: in.Rule, Away: in.Away, UID: in.UID, URL: in.URL, Reminder: in.Reminder,
		Scope: in.Scope, Zone: in.Zone, Show: in.Show, Private: in.Private, Focus: in.Focus, Place: in.Place, Files: in.Files, Tint: in.Tint}
	if in.Away {
		ci.Show = cal.ShowBusy
	}
	if cal.IsShared(path) {
		ci.Private = nil // it would be hidden from whoever made it
	}
	if in.Occurrence != nil {
		ci.Occurrence = *in.Occurrence
	}
	if in.Invite {
		// Someone else's shared calendar: no invitations in its owner's name.
		if cal.IsShared(path) && len(in.Attendees) > 0 {
			return out, kit.Error(http.StatusBadRequest, tr(ctx, "e.calInviteShared"))
		}
		s, err := m.get(ctx, userID, account)
		if err != nil {
			return out, err
		}
		ci.Invite, ci.Attendees = true, in.Attendees
		ci.Organizer = cal.Person{Email: strings.ToLower(s.Email), Name: s.DisplayName}
	}
	saved, err := client.SaveKeep(ctx, ci)
	if err != nil {
		return out, calError(ctx, err)
	}
	out.ID = GlobalID(account, saved.Href)
	if len(saved.Before) <= maxBefore {
		out.Before = string(saved.Before)
	}
	return out, nil
}

// EventFile sends a file that is inside an event.
func (m *MailAccounts) EventFile(ctx *kit.Ctx, userID int64, event, file string) error {
	account, href, ok := SplitID(event)
	if !ok || file == "" {
		return kit.NotFound()
	}
	client, _, err := m.calClient(ctx, userID, account)
	if err != nil {
		return calError(ctx, err)
	}
	f, data, err := client.File(ctx, href, file)
	if err != nil {
		return calError(ctx, err)
	}
	if f.Name == "" {
		f.Name = "file"
	}
	return ServeFile(ctx, f.Name, f.Type, bytes.NewReader(data))
}

// DeleteEvent deletes an event: every occurrence of it, only the one named,
// or that one and the later ones (scope, as in package cal).
func (m *MailAccounts) DeleteEvent(ctx context.Context, userID int64, id string, at *time.Time, scope string) error {
	account, href, ok := SplitID(id)
	if !ok {
		return kit.NotFound()
	}
	client, _, err := m.calClient(ctx, userID, account)
	if err != nil {
		return calError(ctx, err)
	}
	if at == nil {
		at, scope = &time.Time{}, cal.ScopeAll
	}
	if err := client.DeleteOccurrence(ctx, href, *at, scope); err != nil {
		return calError(ctx, err)
	}
	return nil
}

// InviteView is an invitation in a message.
type InviteView struct {
	cal.Invite
	Part string `json:"part"`
	// Status is my answer so far, from the invitation.
	Status string `json:"status,omitempty"`
	// Checked tells whether my calendars could be read; Conflicts are the
	// titles of my events at the same time (requests only).
	Checked   bool     `json:"checked,omitempty"`
	Conflicts []string `json:"conflicts,omitempty"`
	// Held: a cancelled event that is still in my calendar.
	Held bool `json:"held,omitempty"`
	// Revised: a later version of the event, not the first invitation.
	Revised bool `json:"revised,omitempty"`
	// Change compares it with the event in my calendar: "new" when the
	// organizer changed it since, "old" when this invitation is out of
	// date. Was is the event as the calendar has it.
	Change string   `json:"change,omitempty"`
	Was    *WasView `json:"was,omitempty"`
	// Trusted: it surely comes from the organizer, so the calendar takes a
	// change over by itself, as in Gmail and Outlook.
	Trusted bool `json:"trusted,omitempty"`
	// Guests of my event, with their answers so far, when this is one of
	// them. Was is the event then.
	Guests []cal.Person `json:"guests,omitempty"`

	raw *ical.Calendar
}

// WasView is what of an event people are told when it changes.
type WasView struct {
	Title    string    `json:"title"`
	Location string    `json:"location"`
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	AllDay   bool      `json:"allDay"`
}

// conflicts fills in which of my events overlap an invitation. Untitled
// events count; all-day events (holidays, birthdays) and the invitation's
// own event do not. A slow or missing calendar leaves Checked false.
func (m *MailAccounts) conflicts(ctx context.Context, userID int64, v *InviteView) {
	ev := v.Event
	if (v.Method != "REQUEST" && v.Method != "COUNTER") || ev.Start.IsZero() || ev.AllDay {
		return
	}
	end := ev.End
	if !end.After(ev.Start) {
		end = ev.Start.Add(time.Hour)
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	events, err := m.Events(ctx, userID, ev.Start, end, nil)
	if err != nil || ctx.Err() != nil {
		return
	}
	v.Checked = true
	// A proposed time that is the event's by now has been taken.
	if v.Method == "COUNTER" && slices.ContainsFunc(events, func(e EventView) bool { return e.UID == ev.UID && e.Start.Equal(ev.Start) && e.End.Equal(ev.End) }) {
		v.Status = "ACCEPTED"
	}
	v.Conflicts = overlapping(events, ev.UID, ev.Start, end, tr(ctx, "cal.untitled"))
}

// overlapping are the titles of the timed events that overlap start–end,
// other than the event with uid.
func overlapping(events []EventView, uid string, start, end time.Time, untitled string) []string {
	var out []string
	for _, e := range events {
		if _, path, _ := SplitID(e.Calendar); cal.IsShared(path) {
			continue // someone else's day
		}
		if e.AllDay || e.Cancelled || e.Show == cal.ShowFree || (uid != "" && e.UID == uid) || !e.Start.Before(end) || !e.End.After(start) {
			continue
		}
		title := e.Title
		if title == "" {
			title = untitled
		}
		if !slices.Contains(out, title) {
			out = append(out, title)
		}
	}
	return out
}

// answeredInvite puts the answer I gave in Petrel over the one the
// invitation was sent with.
func (m *MailAccounts) answeredInvite(ctx context.Context, userID, account int64, msg *mail.Message, v *InviteView) {
	var status string
	if m.db.QueryRowContext(ctx, `SELECT status FROM invite_answers WHERE user_id = ? AND account_id = ? AND message_id = ?`, userID, account, receiptKey(msg)).Scan(&status) == nil {
		v.Status = status
	}
}

// invite finds an invitation among a message's attachments.
func (m *MailAccounts) invite(ctx context.Context, p mail.Provider, id string, atts []mail.Attachment, me []string) *InviteView {
	for _, a := range atts {
		t := strings.ToLower(a.Type)
		if t != "text/calendar" && t != "application/ics" && !strings.HasSuffix(strings.ToLower(a.Name), ".ics") {
			continue
		}
		_, body, err := p.Attachment(ctx, id, a.ID)
		if err != nil {
			continue
		}
		data, _ := io.ReadAll(io.LimitReader(body, 1<<20))
		body.Close()
		inv, raw, err := cal.ParseInvite(data)
		if err != nil {
			continue
		}
		v := &InviteView{Invite: *inv, Part: a.ID, Revised: inv.Method == "REQUEST" && cal.Revised(raw), raw: raw}
		for _, at := range inv.Event.Attendees {
			for _, e := range me {
				if strings.EqualFold(at.Email, e) {
					v.Status = at.Status
				}
			}
		}
		return v
	}
	return nil
}

// Proposal is another time for an event, as an answer to its invitation.
type Proposal struct {
	Start time.Time `json:"start" validate:"required"`
	End   time.Time `json:"end" validate:"required"`
	Note  string    `json:"note" validate:"max=2000"`
	// When is the time in words, on the clock of whoever proposes it.
	When string `json:"when" validate:"max=200"`
}

// calendarPart reads the iCalendar data attached to a message.
func calendarPart(ctx context.Context, p mail.Provider, id, part string) ([]byte, error) {
	_, body, err := p.Attachment(ctx, id, part)
	if err != nil {
		return nil, MailError(ctx, err)
	}
	defer body.Close()
	return io.ReadAll(io.LimitReader(body, 10<<20))
}

// ImportEvents adds the events of an iCalendar file to a calendar: data,
// or else the file attached to a message.
func (m *MailAccounts) ImportEvents(ctx context.Context, userID int64, calendar string, data []byte, message, part string) (cal.Imported, error) {
	var none cal.Imported
	account, path, ok := SplitID(calendar)
	if !ok {
		return none, kit.NotFound()
	}
	if message != "" {
		from, id, ok := SplitID(message)
		if !ok {
			return none, kit.NotFound()
		}
		p, _, err := m.Provider(ctx, userID, from)
		if err != nil {
			return none, MailError(ctx, err)
		}
		if data, err = calendarPart(ctx, p, id, part); err != nil {
			return none, err
		}
	}
	if _, _, err := cal.ParseInvite(data); err != nil {
		return none, kit.Error(http.StatusBadRequest, tr(ctx, "e.calImportFile"))
	}
	client, _, err := m.calClient(ctx, userID, account)
	if err != nil {
		return none, calError(ctx, err)
	}
	res, err := client.Import(ctx, path, data)
	if err != nil {
		return res, calError(ctx, err)
	}
	return res, nil
}

// TakeProposal moves a meeting of mine to the time a guest proposed.
func (m *MailAccounts) TakeProposal(ctx context.Context, userID int64, message, part string) error {
	account, id, ok := SplitID(message)
	if !ok {
		return kit.NotFound()
	}
	p, acc, err := m.Provider(ctx, userID, account)
	if err != nil {
		return MailError(ctx, err)
	}
	data, err := calendarPart(ctx, p, id, part)
	if err != nil {
		return err
	}
	inv, raw, err := cal.ParseInvite(data)
	if err != nil || inv.Method != "COUNTER" || inv.Event.UID == "" || inv.Event.Organizer == nil || inv.Event.AllDay {
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.calNotProposal"))
	}
	mine := strings.EqualFold(acc.Email, inv.Event.Organizer.Email)
	if ids, err := m.Identities(ctx, userID); err == nil {
		mine = mine || slices.ContainsFunc(ids, func(i Identity) bool {
			return i.AccountID == account && strings.EqualFold(i.Email, inv.Event.Organizer.Email)
		})
	}
	if !mine {
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.calNotProposal"))
	}
	client, cals, err := m.calClient(ctx, userID, account)
	if err != nil {
		return calError(ctx, err)
	}
	held, err := client.Held(ctx, cals, raw)
	if err != nil {
		return calError(ctx, err)
	}
	if held.Other(raw) != "" {
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.calNotProposal"))
	}
	if err := client.Move(ctx, cals, inv.Event.UID, inv.Event.Start, inv.Event.End); err != nil {
		return calError(ctx, err)
	}
	return nil
}

// inviteAnswer is the mail that tells an event's organizer my answer, or
// the other time I propose, which makes status a maybe.
func inviteAnswer(ctx context.Context, raw *ical.Calendar, ev *cal.Event, me, name string, status *string, note string, other *Proposal) (mail.Outgoing, error) {
	var none mail.Outgoing
	method := "REPLY"
	word := map[string]string{"ACCEPTED": "cal.accepted", "TENTATIVE": "cal.tentative", "DECLINED": "cal.declined"}[*status]
	said := map[string]any{"name": firstNonEmpty(name, me), "title": ev.Title}
	subject, text := tr(ctx, word), tr(ctx, word+"Text", said)
	reply, err := cal.Reply(raw, me, name, *status, note)
	if err != nil {
		return none, kit.Error(http.StatusBadRequest, tr(ctx, "e.calNotInvite"))
	}
	if other != nil {
		if !other.End.After(other.Start) || ev.AllDay {
			return none, kit.Error(http.StatusBadRequest, tr(ctx, "e.calTimes"))
		}
		*status, method = "TENTATIVE", "COUNTER"
		if reply, err = cal.Counter(raw, me, name, other.Start, other.End, other.Note); err != nil {
			return none, calError(ctx, err)
		}
		said["when"] = firstNonEmpty(other.When, other.Start.UTC().Format("2006-01-02 15:04 MST"))
		subject, text = tr(ctx, "cal.proposed"), tr(ctx, "cal.proposedText", said)
		if other.Note != "" {
			text += "\n\n" + other.Note
		}
	}
	if other == nil && note != "" {
		text += "\n\n" + note
	}
	ics, err := cal.Encode(reply)
	if err != nil {
		return none, err
	}
	return mail.Outgoing{From: mail.Address{Name: name, Email: me}, To: []mail.Address{{Name: ev.Organizer.Name, Email: ev.Organizer.Email}},
		Subject: subject + ": " + ev.Title, Text: text, Calendar: ics, CalendarMethod: method}, nil
}

// RespondInvite answers an invitation: by mail to the organizer, and in
// the first calendar of the account it came to, unless declined. An answer
// that proposes another time is a maybe until the organizer decides. A note
// goes along with it, by mail: a calendar server has no place for one.
func (m *MailAccounts) RespondInvite(ctx context.Context, userID int64, message, part, status, note string, other *Proposal) error {
	status = strings.ToUpper(status)
	if !cal.Answers[status] {
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.calAnswer"))
	}
	account, id, ok := SplitID(message)
	if !ok {
		return kit.NotFound()
	}
	p, acc, err := m.Provider(ctx, userID, account)
	if err != nil {
		return MailError(ctx, err)
	}
	_, body, err := p.Attachment(ctx, id, part)
	if err != nil {
		return MailError(ctx, err)
	}
	data, _ := io.ReadAll(io.LimitReader(body, 1<<20))
	body.Close()
	inv, raw, err := cal.ParseInvite(data)
	if err != nil || inv.Method != "REQUEST" || inv.Event.Organizer == nil {
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.calNotInvite"))
	}
	// Answer as whichever of my addresses was invited.
	me, name := m.invited(ctx, userID, account, acc, inv)
	msg, err := inviteAnswer(ctx, raw, &inv.Event, me, name, &status, strings.TrimSpace(note), other)
	if err != nil {
		return err
	}
	// Where my calendar has the event, its server may tell the organizer.
	client, cals, calErr := m.calClient(ctx, userID, account)
	var held cal.Held
	if calErr == nil && len(cals) > 0 {
		held, calErr = client.Held(ctx, cals, raw)
	}
	// Someone else's event with the same ID: theirs doesn't take its place,
	// and my no isn't one to the other.
	theirs := held.Other(raw)
	if theirs != "" && status != "DECLINED" {
		return kit.Error(http.StatusConflict, tr(ctx, "e.calOther", map[string]any{"email": theirs}))
	}
	byServer := calErr == nil && theirs == "" && other == nil && strings.TrimSpace(note) == "" && strings.EqualFold(me, acc.Email) && client.Replies(ctx, held, raw, me, status)
	if byServer {
		if err := client.TakeInto(ctx, cals, held, raw, me, name, status); err != nil {
			return calError(ctx, err)
		}
	} else if err := p.Send(ctx, msg); err != nil {
		return MailError(ctx, err)
	}
	if msg, err := p.Get(ctx, id); err == nil {
		_, _ = m.db.ExecContext(ctx, `INSERT OR REPLACE INTO invite_answers (user_id, account_id, message_id, status, created_at) VALUES (?, ?, ?, ?, ?)`,
			userID, account, receiptKey(msg), status, time.Now().Unix())
	}
	if byServer || theirs != "" || client == nil || len(cals) == 0 {
		return nil // answered, and in the calendar if there is one
	}
	if calErr != nil {
		return calError(ctx, calErr)
	}
	if err := client.TakeInto(cal.Answered(ctx), cals, held, raw, me, name, status); err != nil {
		return calError(ctx, err)
	}
	return nil
}

// heldCancelled tells whether what a cancellation calls off is still in my
// calendars: not every server takes it out.
func (m *MailAccounts) heldCancelled(ctx context.Context, userID, account int64, v *InviteView) {
	if v.Method != "CANCEL" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	client, cals, err := m.calClient(ctx, userID, account)
	if err != nil {
		return
	}
	v.Held, _ = client.HasCancelled(ctx, cals, v.raw)
}

// answersSoFar adds to a guest's answer how the others answered.
func (m *MailAccounts) answersSoFar(ctx context.Context, userID, account int64, msg *mail.Message, role string, me []string, v *InviteView) {
	if v.Method != "REPLY" || v.Event.Organizer == nil || !slices.ContainsFunc(me, func(e string) bool { return strings.EqualFold(e, v.Event.Organizer.Email) }) {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	client, cals, err := m.calClient(ctx, userID, account)
	if err != nil {
		return
	}
	held, err := client.Held(ctx, cals, v.raw)
	if err != nil {
		return
	}
	ev, fresh := held.Answered(v.raw)
	if ev == nil || len(ev.Attendees) == 0 {
		return
	}
	v.Guests = ev.Attendees
	if guest := v.Event.Attendees; fresh && len(guest) == 1 {
		v.Change, v.Trusted = "new", surely(msg, role, guest[0].Email)
	}
	v.Was = &WasView{Title: ev.Title, Location: ev.Location, Start: ev.Start, End: ev.End, AllDay: ev.AllDay}
}

// changedInvite compares an invitation with the event in my calendar.
func (m *MailAccounts) changedInvite(ctx context.Context, userID, account int64, msg *mail.Message, role string, v *InviteView) {
	if v.Method != "REQUEST" || v.Event.Organizer == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	client, cals, err := m.calClient(ctx, userID, account)
	if err != nil {
		return
	}
	held, err := client.Held(ctx, cals, v.raw)
	if err != nil {
		return
	}
	ch := held.Changed(v.raw)
	if ch == nil {
		return
	}
	v.Change = "old"
	if ch.Newer {
		v.Change = "new"
	}
	v.Was = &WasView{Title: ch.Was.Title, Location: ch.Was.Location, Start: ch.Was.Start, End: ch.Was.End, AllDay: ch.Was.AllDay}
	v.Trusted = surely(msg, role, v.Event.Organizer.Email)
}

// surely tells whether a message is proven to be from email: enough to change
// the calendar without asking. Guests know an event's ID, so any of them could
// write as the organizer.
func surely(msg *mail.Message, role, email string) bool {
	return msg.Proven && !msg.Spoofed && role != "spam" && role != "trash" && len(msg.From) == 1 && strings.EqualFold(msg.From[0].Email, email)
}

// TakeUpdate brings an event in my calendar up to date with a later
// invitation to it, or with a guest's answer. Nobody is told: it is no answer. It returns my answer as
// the calendar has it then.
func (m *MailAccounts) TakeUpdate(ctx context.Context, userID int64, message, part string) (string, error) {
	account, id, ok := SplitID(message)
	if !ok {
		return "", kit.NotFound()
	}
	p, acc, err := m.Provider(ctx, userID, account)
	if err != nil {
		return "", MailError(ctx, err)
	}
	data, err := calendarPart(ctx, p, id, part)
	if err != nil {
		return "", err
	}
	inv, raw, err := cal.ParseInvite(data)
	if err != nil || inv.Method != "REQUEST" && inv.Method != "REPLY" || inv.Event.Organizer == nil {
		return "", kit.Error(http.StatusBadRequest, tr(ctx, "e.calNotInvite"))
	}
	me, name := m.invited(ctx, userID, account, acc, inv)
	client, cals, err := m.calClient(ctx, userID, account)
	if err != nil {
		return "", calError(ctx, err)
	}
	held, err := client.Held(ctx, cals, raw)
	if err != nil {
		return "", calError(ctx, err)
	}
	if inv.Method == "REPLY" {
		if err := client.TakeAnswer(cal.Answered(ctx), held, raw); err != nil {
			return "", calError(ctx, err)
		}
		return "", nil
	}
	ch := held.Changed(raw)
	if ch == nil || !ch.Newer {
		return held.StatusOf(me), nil // done before, or out of date by now
	}
	status := held.StatusAfter(ch, raw, me)
	if err := client.TakeInto(cal.Answered(ctx), cals, held, raw, me, name, status); err != nil {
		return "", calError(ctx, err)
	}
	return status, nil
}

// invited is which of my addresses in an account an invitation is for.
func (m *MailAccounts) invited(ctx context.Context, userID, account int64, acc *MailAccount, inv *cal.Invite) (me, name string) {
	me, name = acc.Email, acc.DisplayName
	if ids, err := m.Identities(ctx, userID); err == nil {
		for _, at := range inv.Event.Attendees {
			for _, i := range ids {
				if i.AccountID == account && strings.EqualFold(i.Email, at.Email) {
					me, name = i.Email, i.Name
				}
			}
		}
	}
	return me, name
}

// DropCancelled takes an event called off in a message out of the calendar.
func (m *MailAccounts) DropCancelled(ctx context.Context, userID int64, message, part string) error {
	account, id, ok := SplitID(message)
	if !ok {
		return kit.NotFound()
	}
	p, _, err := m.Provider(ctx, userID, account)
	if err != nil {
		return MailError(ctx, err)
	}
	data, err := calendarPart(ctx, p, id, part)
	if err != nil {
		return err
	}
	inv, raw, err := cal.ParseInvite(data)
	if err != nil || inv.Method != "CANCEL" {
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.calNotInvite"))
	}
	client, cals, err := m.calClient(ctx, userID, account)
	if err != nil {
		return calError(ctx, err)
	}
	if err := client.DropCancelled(ctx, cals, raw); err != nil && !errors.Is(err, cal.ErrGone) {
		return calError(ctx, err)
	}
	return nil
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}

// CalendarShares lists who one of my calendars is shared with.
func (m *MailAccounts) CalendarShares(ctx context.Context, userID int64, id string) ([]cal.Share, error) {
	account, path, ok := SplitID(id)
	if !ok || cal.IsShared(path) {
		return nil, kit.NotFound()
	}
	client, _, err := m.calClient(ctx, userID, account)
	if err != nil {
		return nil, calError(ctx, err)
	}
	shares, err := client.Shares(ctx, path)
	if errors.Is(err, cal.ErrNoSharing) {
		return nil, kit.Error(http.StatusConflict, tr(ctx, "e.calNoSharing"))
	}
	if err != nil {
		return nil, calError(ctx, err)
	}
	return shares, nil
}

// ShareCalendar shares one of my calendars with a colleague, changes
// what they may do, or ends the share.
func (m *MailAccounts) ShareCalendar(ctx context.Context, userID int64, id, email string, write, remove bool) error {
	account, path, ok := SplitID(id)
	if !ok || cal.IsShared(path) {
		return kit.NotFound()
	}
	client, _, err := m.calClient(ctx, userID, account)
	if err != nil {
		return calError(ctx, err)
	}
	err = client.SetShare(ctx, path, email, write, remove)
	var se *cal.ShareError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, cal.ErrNoSharing):
		return kit.Error(http.StatusConflict, tr(ctx, "e.calNoSharing"))
	case errors.As(err, &se):
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.calShareWho", map[string]any{"email": email}))
	}
	return calError(ctx, err)
}

// FreeBusy tells when colleagues (and rooms) are busy, for planning a
// meeting from account; people the server doesn't know are left out.
func (m *MailAccounts) FreeBusy(ctx context.Context, userID int64, calendar string, emails []string, from, to time.Time) (map[string][]cal.Busy, error) {
	account, _, ok := SplitID(calendar)
	if !ok {
		return nil, kit.NotFound()
	}
	s, err := m.get(ctx, userID, account)
	if err != nil {
		return nil, err
	}
	client, _, err := m.calClient(ctx, userID, account)
	if err != nil {
		return nil, calError(ctx, err)
	}
	busy, err := client.FreeBusy(ctx, s.Email, emails, from, to)
	if errors.Is(err, cal.ErrNoFreeBusy) {
		return map[string][]cal.Busy{}, nil
	}
	if err != nil {
		return nil, calError(ctx, err)
	}
	return busy, nil
}

// Rooms lists the rooms and equipment an account can book.
func (m *MailAccounts) Rooms(ctx context.Context, userID int64, calendar string) ([]cal.Room, error) {
	account, _, ok := SplitID(calendar)
	if !ok {
		return nil, kit.NotFound()
	}
	client, _, err := m.calClient(ctx, userID, account)
	if err != nil {
		return nil, calError(ctx, err)
	}
	rooms, err := client.Rooms(ctx)
	if err != nil {
		// No address books: nothing to offer, not an error.
		return []cal.Room{}, nil
	}
	return rooms, nil
}

// AnswerEvent answers an invitation already in my calendar, as Outlook's
// Accept, Tentative and Decline do: the organizer gets my answer by mail
// and the event keeps it.
func (m *MailAccounts) AnswerEvent(ctx context.Context, userID int64, id, status, note string, other *Proposal) error {
	status = strings.ToUpper(status)
	if !cal.Answers[status] {
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.calAnswer"))
	}
	account, href, ok := SplitID(id)
	if !ok {
		return kit.NotFound()
	}
	client, _, err := m.calClient(ctx, userID, account)
	if err != nil {
		return calError(ctx, err)
	}
	raw, ev, err := client.Object(ctx, href)
	if err != nil {
		return calError(ctx, err)
	}
	p, acc, err := m.Provider(ctx, userID, account)
	if err != nil {
		return MailError(ctx, err)
	}
	// Answer as whichever of my addresses was invited.
	mine := map[string]string{strings.ToLower(acc.Email): acc.DisplayName}
	if ids, err := m.Identities(ctx, userID); err == nil {
		for _, i := range ids {
			if i.AccountID == account {
				mine[strings.ToLower(i.Email)] = i.Name
			}
		}
	}
	me, name := "", ""
	for _, a := range ev.Attendees {
		if n, ok := mine[strings.ToLower(a.Email)]; ok {
			me, name = a.Email, firstNonEmpty(n, acc.DisplayName)
			break
		}
	}
	if me == "" || ev.Organizer == nil {
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.calNotInvite"))
	}
	_, organizing := mine[strings.ToLower(ev.Organizer.Email)]
	if organizing && other != nil {
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.calNotInvite"))
	}
	// The calendar's server may tell the organizer when it is changed there.
	if !organizing && (other != nil || strings.TrimSpace(note) != "" || !strings.EqualFold(me, acc.Email) || !client.RepliesTo(ctx, href, raw, me, status)) {
		msg, err := inviteAnswer(ctx, raw, ev, me, name, &status, strings.TrimSpace(note), other)
		if err != nil {
			return err
		}
		err = p.Send(ctx, msg)
		if err != nil {
			return MailError(ctx, err)
		}
		ctx = cal.Answered(ctx)
	}
	if err := client.PutAt(ctx, href, cal.Accepted(raw, me, name, status)); err != nil {
		return calError(ctx, err)
	}
	return nil
}
