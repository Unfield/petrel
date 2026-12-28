package cal

import (
	"bytes"
	"sort"
	"sync"
	"time"

	"github.com/emersion/go-ical"
)

// Feed is a calendar published as an iCalendar file, such as a country's
// holidays or a club's matches. It is only read.
type Feed struct {
	Name  string // what it calls itself, or ""
	mu    sync.Mutex
	objs  map[string]*ical.Calendar
	order []string
}

// ReadFeed reads a published calendar. One without events is fine.
func ReadFeed(data []byte) (*Feed, error) {
	c, err := ical.NewDecoder(bytes.NewReader(data)).Decode()
	if err != nil {
		return nil, err
	}
	f := &Feed{}
	for _, name := range []string{"X-WR-CALNAME", "NAME"} {
		if p := c.Props.Get(name); p != nil && f.Name == "" {
			// By hand: TEXT is only assumed of properties it knows.
			q := *p
			q.SetValueType(ical.ValueText)
			f.Name, _ = q.Text()
		}
	}
	f.objs, f.order, err = objects(data)
	if err == ErrNoCalendar {
		return f, nil
	}
	return f, err
}

// Events lists the feed's events between from and to, as Client.Events does.
func (f *Feed) Events(from, to time.Time) []Event {
	f.mu.Lock() // reading a series tidies its dates
	defer f.mu.Unlock()
	out := []Event{}
	deadline := time.Now().Add(maxExpand)
	for _, uid := range f.order {
		out = append(out, expand(f.objs[uid], uid, "", from, to, deadline)...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
	return out
}
