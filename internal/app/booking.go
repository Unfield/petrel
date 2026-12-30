package app

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base32"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/cal"
	"petrel/internal/mail"
)

// Booking pages, as Google Calendar's appointment schedules and Microsoft
// Bookings: whoever has the address picks a time that is free in the
// owner's calendars, and is invited to it. Nobody has to sign in, so a page
// tells no more than when there is time, and booking is limited.

// DayHours are the hours of a weekday times are offered in, in minutes
// after midnight.
type DayHours struct {
	On   bool `json:"on"`
	From int  `json:"from"`
	To   int  `json:"to"`
}

// BookingPage is a page as its owner edits it.
type BookingPage struct {
	ID       int64  `json:"id"`
	Slug     string `json:"slug"`
	Active   bool   `json:"active"`
	Title    string `json:"title"`
	Note     string `json:"note"`
	Calendar string `json:"calendar"` // where bookings go: account~path
	Minutes  int    `json:"minutes"`
	// Hours are those of Sunday to Saturday, in Zone.
	Hours []DayHours `json:"hours"`
	Zone  string     `json:"zone"`
	// Buffer is how many minutes stay free around other events, Notice how
	// many hours ahead a time must be booked, Horizon how many days ahead
	// there are times.
	Buffer   int    `json:"buffer"`
	Notice   int    `json:"notice"`
	Horizon  int    `json:"horizon"`
	Location string `json:"location"`
	// Video: every booking gets a video call in keel Chat.
	Video bool `json:"video"`
}

// bookingData is what is kept of a page beside its columns.
type bookingData struct {
	BookingPage
	// Lang is the owner's language, for the mail about a booking.
	Lang string `json:"lang"`
	// Accounts had calendars when the page was saved: while one of them
	// can't be read, nobody knows what is free.
	Accounts []int64 `json:"accounts"`

	owner int64
}

const maxBookingPages = 20

var slugs = base32.NewEncoding("abcdefghijkmnpqrstuvwxyz23456789").WithPadding(base32.NoPadding)

// secret is an address nobody guesses, of n random bytes.
func secret(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // never fails
	return slugs.EncodeToString(b)
}

func (m *MailAccounts) scanBooking(row interface{ Scan(...any) error }) (*bookingData, error) {
	var d bookingData
	var data string
	var id, owner int64
	var slug string
	var active bool
	if err := row.Scan(&id, &owner, &slug, &active, &data); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(data), &d); err != nil {
		return nil, err
	}
	d.ID, d.owner, d.Slug, d.Active = id, owner, slug, active
	return &d, nil
}

const bookingColumns = `SELECT id, user_id, slug, active, data FROM booking_pages`

// BookingPages lists the user's booking pages, oldest first.
func (m *MailAccounts) BookingPages(ctx context.Context, userID int64) ([]BookingPage, error) {
	rows, err := m.db.QueryContext(ctx, bookingColumns+` WHERE user_id = ? ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BookingPage{}
	for rows.Next() {
		d, err := m.scanBooking(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d.BookingPage)
	}
	return out, rows.Err()
}

// SaveBookingPage makes a page (ID 0) or changes one.
func (m *MailAccounts) SaveBookingPage(ctx context.Context, userID int64, lang string, p BookingPage) (BookingPage, error) {
	p.Title, p.Note, p.Location = strings.TrimSpace(p.Title), strings.TrimSpace(p.Note), strings.TrimSpace(p.Location)
	if p.Title == "" || len(p.Title) > 200 || len(p.Note) > 2000 || len(p.Location) > 500 {
		return p, kit.Error(http.StatusBadRequest, tr(ctx, "e.bookTitle"))
	}
	if _, err := time.LoadLocation(p.Zone); err != nil || p.Zone == "" || p.Zone == "Local" ||
		p.Minutes < 5 || p.Minutes > 480 || p.Buffer < 0 || p.Buffer > 240 || p.Notice < 0 || p.Notice > 24*30 || p.Horizon < 1 || p.Horizon > 180 || len(p.Hours) != 7 {
		return p, kit.Error(http.StatusBadRequest, tr(ctx, "e.bookHours"))
	}
	some := false
	for _, h := range p.Hours {
		if !h.On {
			continue
		}
		if h.From < 0 || h.To > 24*60 || h.To-h.From < p.Minutes {
			return p, kit.Error(http.StatusBadRequest, tr(ctx, "e.bookHours"))
		}
		some = true
	}
	if !some {
		return p, kit.Error(http.StatusBadRequest, tr(ctx, "e.bookHours"))
	}
	cals, err := m.Calendars(ctx, userID)
	if err != nil {
		return p, err
	}
	list, err := m.List(ctx, userID)
	if err != nil {
		return p, err
	}
	d := bookingData{BookingPage: p, Lang: lang, Accounts: []int64{}}
	found := false
	for _, c := range cals {
		if c.Shared || slices.ContainsFunc(list, func(a MailAccount) bool { return a.ID == c.Account && a.Shared != nil }) {
			continue // someone else's
		}
		if c.ID == p.Calendar {
			found = true
			d.Video = p.Video && c.Meetings
		}
		if !slices.Contains(d.Accounts, c.Account) {
			d.Accounts = append(d.Accounts, c.Account)
		}
	}
	if !found {
		return p, kit.Error(http.StatusBadRequest, tr(ctx, "e.bookCalendar"))
	}
	data, err := json.Marshal(d)
	if err != nil {
		return p, err
	}
	if p.ID > 0 {
		err := m.db.QueryRowContext(ctx, `UPDATE booking_pages SET data = ?, active = ? WHERE id = ? AND user_id = ? RETURNING slug`, data, p.Active, p.ID, userID).Scan(&d.Slug)
		if errors.Is(err, sql.ErrNoRows) {
			return p, kit.Error(http.StatusNotFound, tr(ctx, "e.bookGone"))
		}
		forgetBusy(p.ID)
		return d.BookingPage, err
	}
	var count int
	if err := m.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM booking_pages WHERE user_id = ?`, userID).Scan(&count); err != nil {
		return p, err
	}
	if count >= maxBookingPages {
		return p, kit.Error(http.StatusConflict, tr(ctx, "e.bookCount"))
	}
	d.Slug = secret(10)
	res, err := m.db.ExecContext(ctx, `INSERT INTO booking_pages (user_id, slug, active, data, created_at) VALUES (?, ?, ?, ?, ?)`, userID, d.Slug, p.Active, data, time.Now().UnixMilli())
	if err != nil {
		return p, err
	}
	d.ID, err = res.LastInsertId()
	return d.BookingPage, err
}

// DeleteBookingPage takes a page away. What was booked stays.
func (m *MailAccounts) DeleteBookingPage(ctx context.Context, userID, id int64) error {
	_, err := m.db.ExecContext(ctx, `DELETE FROM booking_pages WHERE id = ? AND user_id = ?`, id, userID)
	forgetBusy(id)
	return err
}

// slots are the times a page offers from now on, around the busy ones.
func (d *BookingPage) slots(busy []cal.Busy, now time.Time) []time.Time {
	loc, err := time.LoadLocation(d.Zone)
	if err != nil || len(d.Hours) != 7 {
		return nil
	}
	length, buffer := time.Duration(d.Minutes)*time.Minute, time.Duration(d.Buffer)*time.Minute
	step := min(d.Minutes, 30)
	first := now.Add(time.Duration(d.Notice) * time.Hour)
	out := []time.Time{}
	today := now.In(loc)
	for i := 0; i <= d.Horizon; i++ {
		// Noon is on the day whatever the clocks do.
		day := time.Date(today.Year(), today.Month(), today.Day()+i, 12, 0, 0, 0, loc)
		h := d.Hours[day.Weekday()]
		if !h.On {
			continue
		}
		for at := h.From; at+d.Minutes <= h.To; at += step {
			start := time.Date(day.Year(), day.Month(), day.Day(), at/60, at%60, 0, 0, loc)
			// An hour the clocks skip doesn't exist.
			if start.Hour()*60+start.Minute() != at || start.Before(first) {
				continue
			}
			end := start.Add(length)
			if !slices.ContainsFunc(busy, func(b cal.Busy) bool {
				return b.Start.Add(-buffer).Before(end) && b.End.Add(buffer).After(start)
			}) {
				out = append(out, start.UTC())
			}
		}
	}
	return out
}

// busyOf is when an event keeps its owner busy, if it does. An all-day one
// covers its days in the page's zone, and only if it says busy.
func busyOf(e *cal.Event, me map[string]bool, loc *time.Location) (cal.Busy, bool) {
	if e.Cancelled || !e.Away && (e.Show == cal.ShowFree || e.AllDay && e.Show != cal.ShowBusy) {
		return cal.Busy{}, false
	}
	for _, a := range e.Attendees {
		if me[strings.ToLower(a.Email)] && a.Status == "DECLINED" {
			return cal.Busy{}, false
		}
	}
	if e.AllDay {
		day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc) }
		return cal.Busy{Start: day(e.Start), End: day(e.End)}, true
	}
	return cal.Busy{Start: e.Start, End: e.End}, true
}

// declined reports whether everyone else at a booked event said no: then
// its time is free again.
func declined(attendees []cal.Person, me map[string]bool) bool {
	others := false
	for _, a := range attendees {
		if me[strings.ToLower(a.Email)] {
			continue
		}
		if a.Status != "DECLINED" {
			return false
		}
		others = true
	}
	return others
}

// bookedUIDs are the events guests booked with the user.
func (m *MailAccounts) bookedUIDs(ctx context.Context, userID int64) (map[string]bool, error) {
	rows, err := m.db.QueryContext(ctx, `SELECT uid FROM bookings WHERE user_id = ?`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var uid string
		if err := rows.Scan(&uid); err != nil {
			return nil, err
		}
		out[uid] = true
	}
	return out, rows.Err()
}

var errCalendarAway = errors.New("app: a calendar can't be read")

// busyFor reads when the owner of a page is busy in all their own
// calendars. Unlike Events it fails if one of them can't be read: a time
// must not look free only because its calendar is away. The event except
// (a UID) doesn't count: it is about to move.
func (m *MailAccounts) busyFor(ctx context.Context, d *bookingData, now time.Time, except string) ([]cal.Busy, error) {
	loc, err := time.LoadLocation(d.Zone)
	if err != nil {
		return nil, err
	}
	list, err := m.List(ctx, d.owner)
	if err != nil {
		return nil, err
	}
	me := map[string]bool{}
	for _, a := range list {
		me[strings.ToLower(a.Email)] = true
	}
	booked, err := m.bookedUIDs(ctx, d.owner)
	if err != nil {
		return nil, err
	}
	from, to := now.Add(-24*time.Hour), now.AddDate(0, 0, d.Horizon+2)
	var mu sync.Mutex
	var wg sync.WaitGroup
	var failed error
	busy := []cal.Busy{}
	fail := func(err error) {
		mu.Lock()
		defer mu.Unlock()
		if failed == nil {
			failed = err
		}
	}
	there := false
	for _, a := range list {
		if a.Shared != nil {
			continue // a team's mailbox: its calendar isn't mine
		}
		wg.Go(func() {
			client, cals, err := m.calClient(ctx, d.owner, a.ID)
			if err != nil {
				if slices.Contains(d.Accounts, a.ID) {
					fail(err)
				}
				return
			}
			for _, c := range cals {
				if cal.IsShared(c.ID) {
					continue
				}
				if GlobalID(a.ID, c.ID) == d.Calendar {
					mu.Lock()
					there = true
					mu.Unlock()
				}
				events, err := client.Events(ctx, c.ID, from, to)
				if err != nil {
					fail(err)
					return
				}
				mu.Lock()
				for i := range events {
					if uid := events[i].UID; uid == except && except != "" || booked[uid] && declined(events[i].Attendees, me) {
						continue
					}
					if b, ok := busyOf(&events[i], me, loc); ok {
						busy = append(busy, b)
					}
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if failed == nil && !there {
		failed = errCalendarAway // deleted, or its mailbox disconnected
	}
	return busy, failed
}

// The busy times of a page are kept for a moment, so that visitors don't
// each make its owner's calendar server work. Booking reads them afresh.
var busyCache = struct {
	sync.Mutex
	m map[int64]busyEntry
}{m: map[int64]busyEntry{}}

type busyEntry struct {
	busy []cal.Busy
	at   time.Time
}

const busyKept = 30 * time.Second

func forgetBusy(id int64) {
	busyCache.Lock()
	defer busyCache.Unlock()
	delete(busyCache.m, id)
}

func (m *MailAccounts) busyKept(ctx context.Context, d *bookingData, now time.Time) ([]cal.Busy, error) {
	busyCache.Lock()
	e, ok := busyCache.m[d.ID]
	busyCache.Unlock()
	if ok && now.Sub(e.at) < busyKept {
		return e.busy, nil
	}
	busy, err := m.busyFor(ctx, d, now, "")
	if err != nil {
		return nil, err
	}
	busyCache.Lock()
	defer busyCache.Unlock()
	for id, e := range busyCache.m {
		if now.Sub(e.at) >= busyKept {
			delete(busyCache.m, id)
		}
	}
	busyCache.m[d.ID] = busyEntry{busy, now}
	return busy, nil
}

// KeepBusyForTest makes a page's calendars look read just now, and forgets
// who tried to book.
func KeepBusyForTest(page int64, busy []cal.Busy) {
	busyCache.Lock()
	defer busyCache.Unlock()
	busyCache.m[page] = busyEntry{busy, time.Now()}
	bookLimits.try = newWindow(bookLimits.try.max, bookLimits.try.span)
}

// booking finds the page at an address, if it is open. Who has booked
// (token) still gets in to cancel after it closed.
func (m *MailAccounts) booking(ctx context.Context, slug, token string) (*bookingData, error) {
	d, err := m.scanBooking(m.db.QueryRowContext(ctx, bookingColumns+` WHERE slug = ? AND (active = 1 OR ? <> '' AND id = (SELECT page_id FROM bookings WHERE token = ?))`, slug, token, token))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, kit.NotFound()
	}
	return d, err
}

// ownerName is who a page books time with: the name the mailbox sends
// with, or the user's.
func (m *MailAccounts) ownerName(ctx context.Context, d *bookingData) string {
	account, _, _ := SplitID(d.Calendar)
	if s, err := m.get(ctx, d.owner, account); err == nil && s.DisplayName != "" {
		return s.DisplayName
	}
	var name string
	_ = m.db.QueryRowContext(ctx, `SELECT name FROM tern_users WHERE id = ?`, d.owner).Scan(&name)
	return name
}

// BookingView is a page as visitors see it.
type BookingView struct {
	Slug     string `json:"slug"`
	Title    string `json:"title"`
	Note     string `json:"note"`
	Owner    string `json:"owner"`
	Minutes  int    `json:"minutes"`
	Zone     string `json:"zone"`
	Location string `json:"location"`
	Video    bool   `json:"video"`
	// Slots are the times to pick from; Failed says they aren't known now.
	Slots  []time.Time `json:"slots"`
	Failed bool        `json:"failed"`
	// Booking is the visitor's own, if they came by its link.
	Booking *GuestBooking `json:"booking"`
}

// GuestBooking is what a guest booked, as the calendar has it now.
type GuestBooking struct {
	Token string    `json:"token"`
	Email string    `json:"email"`
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
	// Gone: it was cancelled, or taken out of the calendar. Past: it can't
	// be changed any more.
	Gone bool `json:"gone"`
	Past bool `json:"past"`
}

var bookLimits = struct {
	look, try, client, guest, page, change *window
}{
	look:   newWindow(120, 10*time.Minute), // page views, per client
	try:    newWindow(30, 10*time.Minute),  // attempts to book, per client
	client: newWindow(10, time.Hour),       // bookings, per client
	guest:  newWindow(5, 24*time.Hour),     // bookings, per guest's address
	page:   newWindow(60, 24*time.Hour),    // bookings, per page
	change: newWindow(20, time.Hour),       // moved or cancelled, per client
}

// BookingView shows an open page, with token ("" for none) to change what
// was booked.
func (m *MailAccounts) BookingView(ctx *kit.Ctx, slug, token string) (BookingView, error) {
	if wait := bookLimits.look.Take(kit.ClientIP(ctx.Request)); wait > 0 {
		return BookingView{}, tooMany(ctx, wait)
	}
	d, err := m.booking(ctx, slug, token)
	if err != nil {
		return BookingView{}, err
	}
	v := BookingView{Slug: d.Slug, Title: d.Title, Note: d.Note, Owner: m.ownerName(ctx, d), Minutes: d.Minutes, Zone: d.Zone, Location: d.Location, Video: d.Video, Slots: []time.Time{}}
	now := time.Now()
	tctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var busy []cal.Busy
	if token != "" {
		b, err := m.guestBooking(tctx, token)
		if err != nil {
			return BookingView{}, err
		}
		ev, err := m.bookedEvent(tctx, b)
		v.Booking = &GuestBooking{Token: token, Email: b.email, Gone: errors.Is(err, cal.ErrGone)}
		if v.Booking.Gone {
			v.Booking = &GuestBooking{Gone: true, Email: b.email}
		} else if err != nil {
			m.logger.Warn("booking: event unread", "page", d.ID, "error", err)
			v.Booking, v.Failed = nil, true
			return v, nil
		} else {
			v.Booking.Start, v.Booking.End, v.Booking.Past = ev.Start.UTC(), ev.End.UTC(), ev.Start.Before(now)
			v.Title = firstNonEmpty(d.Title, ev.Title)
			// Its own time doesn't stand in the way.
			busy, err = m.busyFor(tctx, d, now, b.uid)
			if err != nil {
				v.Failed = true
				return v, nil
			}
			if d.Active {
				v.Slots = slices.DeleteFunc(d.slots(busy, now), ev.Start.Equal)
			}
			return v, nil
		}
	}
	busy, err = m.busyKept(tctx, d, now)
	if err != nil {
		m.logger.Warn("booking page: calendars unread", "page", d.ID, "error", err)
		v.Failed = true
		return v, nil
	}
	v.Slots = d.slots(busy, now)
	return v, nil
}

// BookingInput books a time.
type BookingInput struct {
	Slug  string    `json:"slug" validate:"required,max=64"`
	Start time.Time `json:"start"`
	Name  string    `json:"name" validate:"required,max=100"`
	Email string    `json:"email" validate:"required,email,max=254"`
	Note  string    `json:"note" validate:"max=1000"`
	// Zone is the guest's, for the mail to them.
	Zone string `json:"zone" validate:"max=64"`
}

// Booked is what became of it. Invited says that an invitation is on its
// way to the guest.
type Booked struct {
	Start   time.Time `json:"start"`
	End     time.Time `json:"end"`
	Invited bool      `json:"invited"`
	// Token is for the guest, to change it.
	Token string `json:"token"`
}

// One booking at a time per owner, so that no two take the same time.
var bookLocks sync.Map

func (m *MailAccounts) lockBookings(owner int64) (unlock func()) {
	l, _ := bookLocks.LoadOrStore(owner, &sync.Mutex{})
	lock := l.(*sync.Mutex)
	lock.Lock()
	return lock.Unlock
}

// guestName is a guest's name on one line. It goes into an invitation sent
// in the owner's name to whatever address was entered, so it can't carry a
// link: the page must not be of use for sending spam.
func guestName(s string) (string, bool) {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	low := strings.ToLower(s)
	return s, s != "" && !strings.Contains(low, "://") && !strings.Contains(low, "www.") && !strings.ContainsAny(s, "/@")
}

// Book books a time on a page for a guest: an event in the owner's
// calendar, with the guest invited, and a mail that tells the owner.
func (m *MailAccounts) Book(ctx *kit.Ctx, in BookingInput) (Booked, error) {
	var none Booked
	// Every attempt counts, also for a time that isn't offered.
	if wait := bookLimits.try.Take(kit.ClientIP(ctx.Request)); wait > 0 {
		return none, tooMany(ctx, wait)
	}
	name, ok := guestName(in.Name)
	if !ok {
		return none, kit.Error(http.StatusBadRequest, tr(ctx, "e.bookName"))
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	d, err := m.booking(ctx, in.Slug, "")
	if err != nil {
		return none, err
	}
	keys := []struct {
		w   *window
		key string
	}{{bookLimits.client, kit.ClientIP(ctx.Request)}, {bookLimits.guest, email}, {bookLimits.page, strconv.FormatInt(d.ID, 10)}}
	allowed := func() error {
		for _, k := range keys {
			if wait := k.w.Blocked(k.key); wait > 0 {
				return tooMany(ctx, wait)
			}
		}
		return nil
	}
	if err := allowed(); err != nil {
		return none, err
	}
	free := func(busy []cal.Busy) bool { return slices.ContainsFunc(d.slots(busy, time.Now()), in.Start.Equal) }
	taken := kit.Error(http.StatusConflict, tr(ctx, "e.bookTaken"))
	away := func(err error) error {
		m.logger.Warn("booking: calendars unread", "page", d.ID, "error", err)
		return kit.Error(http.StatusBadGateway, tr(ctx, "e.bookAway"))
	}
	// A time the page doesn't offer needs no look at the calendars, and one
	// it just showed as taken no fresh one: those keep other guests waiting.
	if !free(nil) {
		return none, taken
	}
	tctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if busy, err := m.busyKept(tctx, d, time.Now()); err != nil {
		return none, away(err)
	} else if !free(busy) {
		return none, taken
	}
	defer m.lockBookings(d.owner)()
	// Others may have booked while this one waited.
	if err := allowed(); err != nil {
		return none, err
	}
	now := time.Now()
	busy, err := m.busyFor(tctx, d, now, "")
	if err != nil {
		return none, away(err)
	}
	if !free(busy) {
		forgetBusy(d.ID)
		return none, taken
	}
	for _, k := range keys {
		k.w.Add(k.key)
	}

	account, _, _ := SplitID(d.Calendar)
	out := Booked{Start: in.Start.UTC(), End: in.Start.UTC().Add(time.Duration(d.Minutes) * time.Minute), Token: secret(20)}
	ev := EventInput{Calendar: d.Calendar, Title: d.Title + ": " + name, Start: out.Start, End: out.End, Location: d.Location, Description: d.Note,
		Show: cal.ShowBusy, Zone: d.Zone, UID: cal.NewUID(), Invite: true, Attendees: []cal.Person{{Email: email, Name: name}}}
	if d.Video {
		// Without the call the time is still booked; the owner can add one.
		if call, err := m.Meeting(ctx, d.owner, MeetingInput{Calendar: d.Calendar, UID: ev.UID, Title: ev.Title, Start: out.Start, End: out.End, Attendees: []string{email}}); err == nil {
			ev.URL = call.CallURL
			ev.Description = strings.TrimSpace(ev.Description + "\n\n" + tr(ctx, "cal.videoCall") + ": " + call.CallURL)
		} else {
			m.logger.Warn("booking: no video call", "page", d.ID, "error", err)
		}
	}
	if link := d.link(out.Token); link != "" {
		ev.Description = strings.TrimSpace(ev.Description + "\n\n" + tr(ctx, "book.change") + ": " + link)
	}
	// Kept first: a booking nobody can cancel would be worse than a row for
	// an event that wasn't made.
	if _, err := m.db.ExecContext(ctx, `DELETE FROM bookings WHERE ends_at < ?`, now.Add(-bookingKept).UnixMilli()); err != nil {
		return none, err
	}
	if _, err := m.db.ExecContext(ctx, `INSERT INTO bookings (user_id, page_id, token, account_id, uid, name, email, ends_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		d.owner, d.ID, out.Token, account, ev.UID, name, email, out.End.UnixMilli()); err != nil {
		return none, err
	}
	saved, err := m.SaveEvent(ctx, d.owner, ev)
	if err != nil {
		_, _ = m.db.ExecContext(ctx, `DELETE FROM bookings WHERE token = ?`, out.Token)
		m.logger.Warn("booking: not saved", "page", d.ID, "error", err)
		return none, kit.Error(http.StatusBadGateway, tr(ctx, "e.bookAway"))
	}
	forgetBusy(d.ID)

	p, acc, err := m.Provider(ctx, d.owner, account)
	if err != nil {
		m.logger.Warn("booking: no mail about it", "page", d.ID, "error", err)
	}
	client, _, cerr := m.calClient(ctx, d.owner, account)
	if cerr == nil && client.Invites(ctx) {
		out.Invited = true // by the calendar server
	} else if err == nil && cerr == nil {
		_, href, _ := SplitID(saved.ID)
		out.Invited = m.inviteGuest(ctx, p, acc, client, href, d, in.Zone, name, email, out)
	}
	if err == nil {
		m.tellOwner(ctx, p, acc, d, "owner", in.Note, name, email, out)
	}
	return out, nil
}

// bookedAt writes a booked time out, in a zone.
func bookedAt(b Booked, zone string) string {
	loc, err := time.LoadLocation(zone)
	if err != nil || zone == "" || zone == "Local" {
		loc = time.UTC
	}
	return b.Start.In(loc).Format("2006-01-02, 15:04") + "–" + b.End.In(loc).Format("15:04") + " (" + loc.String() + ")"
}

// inviteGuest mails the guest their invitation, where the calendar server
// doesn't send any.
func (m *MailAccounts) inviteGuest(ctx *kit.Ctx, p mail.Provider, acc *MailAccount, client *cal.Client, href string, d *bookingData, zone, name, email string, b Booked) bool {
	owner := m.ownerName(ctx, d)
	raw, _, err := client.Object(ctx, href)
	if err == nil {
		raw.Props.SetText("METHOD", "REQUEST")
		var ics []byte
		if ics, err = cal.Encode(raw); err == nil {
			text := tr(ctx, "book.mail.guest", map[string]any{"title": d.Title, "owner": firstNonEmpty(owner, acc.Email), "when": bookedAt(b, firstNonEmpty(zone, d.Zone))})
			if link := d.link(b.Token); link != "" {
				text += "\n\n" + tr(ctx, "book.change") + ": " + link
			}
			err = p.Send(ctx, mail.Outgoing{From: mail.Address{Name: owner, Email: acc.Email}, To: []mail.Address{{Name: name, Email: email}},
				Subject: tr(ctx, "book.mail.guestSubject", map[string]any{"title": d.Title}), Text: text, Calendar: ics, CalendarMethod: "REQUEST"})
		}
	}
	if err != nil {
		m.logger.Warn("booking: guest not invited", "page", d.ID, "error", err)
	}
	return err == nil
}

// tellOwner mails the owner who booked what, in their language, with the
// guest's note, or who moved or cancelled it (what: owner, moved, off). The
// note goes to no one else.
func (m *MailAccounts) tellOwner(ctx *kit.Ctx, p mail.Provider, acc *MailAccount, d *bookingData, what, note, name, email string, b Booked) {
	theirs := ctx.Locale()
	ctx.SetLocale(d.Lang)
	said := map[string]any{"title": d.Title, "name": name, "email": email, "when": bookedAt(b, d.Zone)}
	msg := mail.Outgoing{From: mail.Address{Name: acc.DisplayName, Email: acc.Email}, To: []mail.Address{{Name: acc.DisplayName, Email: acc.Email}},
		ReplyTo: []mail.Address{{Name: name, Email: email}}, Subject: tr(ctx, "book.mail."+what+"Subject", said), Text: tr(ctx, "book.mail."+what, said)}
	if note = strings.TrimSpace(note); note != "" {
		msg.Text += "\n\n" + tr(ctx, "book.mail.note") + "\n" + note
	}
	ctx.SetLocale(theirs)
	go func() {
		bg, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := p.Send(bg, msg); err != nil {
			m.logger.Warn("booking: owner not told", "page", d.ID, "error", err)
		}
	}()
}

// How long after its end a booking's link still says what became of it.
const bookingKept = 90 * 24 * time.Hour

// link is where a guest changes their booking, or "" if Petrel doesn't know
// its own address. What the request says it is can't be trusted in a mail.
func (d *bookingData) link(token string) string {
	base := strings.TrimSuffix(os.Getenv("BASE_URL"), "/")
	if base == "" {
		return ""
	}
	return base + "/book/" + d.Slug + "?booking=" + token
}

type guestBooking struct {
	id, owner, page, account int64
	uid, name, email         string
}

func (m *MailAccounts) guestBooking(ctx context.Context, token string) (*guestBooking, error) {
	var b guestBooking
	err := m.db.QueryRowContext(ctx, `SELECT id, user_id, page_id, account_id, uid, name, email FROM bookings WHERE token = ?`, token).
		Scan(&b.id, &b.owner, &b.page, &b.account, &b.uid, &b.name, &b.email)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, kit.NotFound()
	}
	return &b, err
}

// bookedEvent is the event of a booking as it is now. Once the owner took
// the guest off it, or made a series of it, it is not theirs to change.
func (m *MailAccounts) bookedEvent(ctx context.Context, b *guestBooking) (*cal.Event, error) {
	client, cals, err := m.calClient(ctx, b.owner, b.account)
	if err != nil {
		return nil, err
	}
	ev, err := client.Lookup(ctx, cals, b.uid)
	if err != nil {
		return nil, err
	}
	if ev.Repeat != "" || !slices.ContainsFunc(ev.Attendees, func(a cal.Person) bool { return strings.EqualFold(a.Email, b.email) }) {
		return nil, cal.ErrGone
	}
	return ev, nil
}

// ChangeInput moves a guest's booking to Start, or cancels it.
type ChangeInput struct {
	Slug   string    `json:"slug" validate:"required,max=64"`
	Token  string    `json:"token" validate:"required,max=64"`
	Start  time.Time `json:"start"`
	Cancel bool      `json:"cancel"`
	Zone   string    `json:"zone" validate:"max=64"`
}

// ChangeBooking lets a guest move or cancel what they booked. The owner
// gets a mail either way.
func (m *MailAccounts) ChangeBooking(ctx *kit.Ctx, in ChangeInput) (Booked, error) {
	var none Booked
	client := kit.ClientIP(ctx.Request)
	if wait := bookLimits.change.Take(client); wait > 0 {
		return none, tooMany(ctx, wait)
	}
	b, err := m.guestBooking(ctx, in.Token)
	if err != nil {
		return none, err
	}
	d, err := m.booking(ctx, in.Slug, in.Token)
	if err != nil {
		return none, err
	}
	if d.ID != b.page {
		return none, kit.NotFound()
	}
	defer m.lockBookings(d.owner)()
	now := time.Now()
	tctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	away := func(err error) error {
		m.logger.Warn("booking: not changed", "page", d.ID, "error", err)
		return kit.Error(http.StatusBadGateway, tr(ctx, "e.bookAway"))
	}
	ev, err := m.bookedEvent(tctx, b)
	if errors.Is(err, cal.ErrGone) {
		return none, kit.Error(http.StatusGone, tr(ctx, "e.bookOff"))
	}
	if err != nil {
		return none, away(err)
	}
	if ev.Start.Before(now) {
		return none, kit.Error(http.StatusConflict, tr(ctx, "e.bookPast"))
	}
	c, cals, err := m.calClient(tctx, d.owner, b.account)
	if err != nil {
		return none, away(err)
	}
	out := Booked{Start: ev.Start.UTC(), End: ev.End.UTC(), Token: in.Token}
	what := "off"
	if in.Cancel {
		if err := c.Delete(tctx, ev.Href); err != nil {
			return none, away(err)
		}
	} else {
		if !d.Active {
			return none, kit.Error(http.StatusConflict, tr(ctx, "e.bookTaken"))
		}
		busy, err := m.busyFor(tctx, d, now, b.uid)
		if err != nil {
			return none, away(err)
		}
		if !slices.ContainsFunc(d.slots(busy, now), in.Start.Equal) {
			forgetBusy(d.ID)
			return none, kit.Error(http.StatusConflict, tr(ctx, "e.bookTaken"))
		}
		what = "moved"
		out.Start, out.End = in.Start.UTC(), in.Start.UTC().Add(time.Duration(d.Minutes)*time.Minute)
		if err := c.Move(tctx, cals, b.uid, out.Start, out.End); err != nil {
			return none, away(err)
		}
		if _, err := m.db.ExecContext(ctx, `UPDATE bookings SET ends_at = ? WHERE id = ?`, out.End.UnixMilli(), b.id); err != nil {
			m.logger.Warn("booking: end not kept", "page", d.ID, "error", err)
		}
		if ev.URL != "" && d.Video { // the call moves along; it works either way
			_, _ = m.Meeting(ctx, d.owner, MeetingInput{Calendar: GlobalID(b.account, ev.Calendar), UID: b.uid, Title: ev.Title, Start: out.Start, End: out.End, Attendees: []string{b.email}})
		}
	}
	forgetBusy(d.ID)
	p, acc, err := m.Provider(ctx, d.owner, b.account)
	if err != nil {
		m.logger.Warn("booking: no mail about it", "page", d.ID, "error", err)
		return out, nil
	}
	if !in.Cancel {
		out.Invited = c.Invites(ctx) || m.inviteGuest(ctx, p, acc, c, ev.Href, d, in.Zone, b.name, b.email, out)
	}
	m.tellOwner(ctx, p, acc, d, what, "", b.name, b.email, out)
	return out, nil
}
