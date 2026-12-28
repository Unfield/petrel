package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/cal"
	"petrel/internal/mail"
)

// Calendars subscribed to by address, as in Gmail and Outlook: holidays, a
// club's matches, a rota. They are fetched from here, never by the browser,
// with the same guard as mail servers, and only read.

const (
	maxFeeds    = 30
	maxFeedSize = 4 << 20
	feedFresh   = time.Hour
	feedRetry   = 5 * time.Minute
)

// FeedView is a calendar the user subscribed to.
type FeedView struct {
	ID    string `json:"id"` // feed:12
	Name  string `json:"name"`
	Color string `json:"color"`
	URL   string `json:"url"`
}

// FeedEvents are the events of the user's subscribed calendars, and the
// calendars that couldn't be fetched.
type FeedEvents struct {
	Events []EventView `json:"events"`
	Failed []string    `json:"failed"`
}

type feedEntry struct {
	mu   sync.Mutex
	feed *cal.Feed
	err  error
	next time.Time // when to ask again
	used time.Time // guarded by feedCache
}

var feedCache = struct {
	sync.Mutex
	m map[string]*feedEntry
}{m: map[string]*feedEntry{}}

// feedURL is an address as it is fetched: webcal is HTTPS by another name.
func (m *MailAccounts) feedURL(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.User != nil || len(s) > 2000 {
		return "", false
	}
	switch strings.ToLower(u.Scheme) {
	case "webcal", "webcals", "https":
		u.Scheme = "https"
	case "http":
		if !m.opts.AllowPrivate {
			u.Scheme = "https"
		}
	default:
		return "", false
	}
	u.Fragment = ""
	return u.String(), true
}

// feed gives a calendar at an address, fetched at most once an hour. While
// it can't be reached, the last one read is kept.
func (m *MailAccounts) feed(ctx context.Context, address string) (*cal.Feed, error) {
	feedCache.Lock()
	e := feedCache.m[address]
	if e == nil {
		e = &feedEntry{}
		feedCache.m[address] = e
	}
	e.used = time.Now()
	for len(feedCache.m) > 200 {
		oldest := ""
		for k, x := range feedCache.m {
			if oldest == "" || x.used.Before(feedCache.m[oldest].used) {
				oldest = k
			}
		}
		delete(feedCache.m, oldest)
	}
	feedCache.Unlock()
	e.mu.Lock()
	defer e.mu.Unlock()
	if time.Now().Before(e.next) {
		return e.feed, e.err
	}
	// For everyone who waits, also when this reader leaves.
	fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	f, err := m.fetchFeed(fctx, address)
	if err != nil {
		e.err, e.next = err, time.Now().Add(feedRetry)
		return e.feed, err
	}
	e.feed, e.err, e.next = f, nil, time.Now().Add(feedFresh)
	return f, nil
}

var errNotFeed = errors.New("app: no calendar at that address")

func (m *MailAccounts) fetchFeed(ctx context.Context, address string) (*cal.Feed, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, errNotFeed
	}
	req.Header.Set("Accept", "text/calendar, */*;q=0.5")
	req.Header.Set("User-Agent", "Petrel")
	client := mail.HTTPClient(m.opts, 20*time.Second)
	defer client.CloseIdleConnections()
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, errNotFeed
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxFeedSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFeedSize {
		return nil, cal.ErrTooMany
	}
	f, err := cal.ReadFeed(data)
	if err != nil && !errors.Is(err, cal.ErrTooMany) {
		return nil, errNotFeed
	}
	return f, err
}

// Feeds lists the calendars the user subscribed to.
func (m *MailAccounts) Feeds(ctx context.Context, userID int64) ([]FeedView, error) {
	rows, err := m.db.QueryContext(ctx, `SELECT id, name, color, url FROM calendar_feeds WHERE user_id = ? ORDER BY name, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FeedView{}
	for rows.Next() {
		var f FeedView
		var id int64
		if err := rows.Scan(&id, &f.Name, &f.Color, &f.URL); err != nil {
			return nil, err
		}
		f.ID = "feed:" + strconv.FormatInt(id, 10)
		out = append(out, f)
	}
	return out, rows.Err()
}

// FeedInput subscribes to URL, or changes or ends the subscription ID.
type FeedInput struct {
	ID     string `json:"id" validate:"max=40"`
	URL    string `json:"url" validate:"max=2000"`
	Name   string `json:"name" validate:"max=100"`
	Color  string `json:"color" validate:"max=7"`
	Remove bool   `json:"remove"`
}

// SaveFeed subscribes to a calendar, changes how it looks, or leaves it.
func (m *MailAccounts) SaveFeed(ctx context.Context, userID int64, in FeedInput) error {
	name := strings.TrimSpace(in.Name)
	if in.Color != "" && !hexColor.MatchString(in.Color) {
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.feedURL"))
	}
	if in.ID != "" {
		id, err := strconv.ParseInt(strings.TrimPrefix(in.ID, "feed:"), 10, 64)
		if err != nil {
			return kit.NotFound()
		}
		if in.Remove {
			_, err = m.db.ExecContext(ctx, `DELETE FROM calendar_feeds WHERE id = ? AND user_id = ?`, id, userID)
			return err
		}
		_, err = m.db.ExecContext(ctx, `UPDATE calendar_feeds SET name = CASE WHEN ? = '' THEN name ELSE ? END, color = CASE WHEN ? = '' THEN color ELSE ? END WHERE id = ? AND user_id = ?`,
			name, name, in.Color, in.Color, id, userID)
		return err
	}
	address, ok := m.feedURL(in.URL)
	if !ok {
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.feedURL"))
	}
	have, err := m.Feeds(ctx, userID)
	if err != nil {
		return err
	}
	for _, f := range have {
		if f.URL == address {
			return kit.Error(http.StatusConflict, tr(ctx, "e.feedKnown", map[string]any{"x": f.Name}))
		}
	}
	if len(have) >= maxFeeds {
		return kit.Error(http.StatusConflict, tr(ctx, "e.feedMany", map[string]any{"n": maxFeeds}))
	}
	f, err := m.feed(ctx, address)
	switch {
	case errors.Is(err, cal.ErrTooMany):
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.feedBig"))
	case errors.Is(err, errNotFeed):
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.feedNone"))
	case err != nil:
		return kit.Error(http.StatusBadGateway, tr(ctx, "e.feedUnreachable"))
	}
	if name == "" {
		name = strings.TrimSpace(f.Name)
	}
	if name == "" {
		u, _ := url.Parse(address)
		name = u.Hostname()
	}
	if r := []rune(name); len(r) > 100 {
		name = string(r[:100])
	}
	if in.Color == "" {
		in.Color = calColors[0]
	}
	_, err = m.db.ExecContext(ctx, `INSERT INTO calendar_feeds (user_id, url, name, color, created_at) VALUES (?, ?, ?, ?, ?)`, userID, address, name, in.Color, time.Now().UnixMilli())
	return err
}

// FeedEvents lists what the user's subscribed calendars have between from
// and to.
func (m *MailAccounts) FeedEvents(ctx context.Context, userID int64, from, to time.Time) (FeedEvents, error) {
	out := FeedEvents{Events: []EventView{}, Failed: []string{}}
	if !to.After(from) || to.Sub(from) > 400*24*time.Hour {
		return out, kit.Error(http.StatusBadRequest, tr(ctx, "e.calRange"))
	}
	list, err := m.Feeds(ctx, userID)
	if err != nil {
		return out, err
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, v := range list {
		wg.Go(func() {
			f, err := m.feed(ctx, v.URL)
			var events []cal.Event
			if f != nil {
				events = f.Events(from, to)
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				out.Failed = append(out.Failed, v.ID)
			}
			for _, e := range events {
				out.Events = append(out.Events, EventView{Event: e, ID: v.ID + "~" + e.Href, Calendar: v.ID, Color: v.Color})
			}
		})
	}
	wg.Wait()
	return out, nil
}
