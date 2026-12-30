package cal

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/emersion/go-ical"
)

// MaxImport is the most events one import takes.
const MaxImport = 3000

// ErrTooMany: a file has more events than one import takes.
var ErrTooMany = errors.New("cal: too many events in the file")

// Imported counts what became of a file's events, a series as one.
type Imported struct {
	Added int `json:"added"`
	// Known were in the calendar before, and stay as they are.
	Known int `json:"known"`
	// Failed the server didn't take.
	Failed int `json:"failed"`
}

// objects are the events of an iCalendar file as a calendar stores them:
// one object for each, with its changed occurrences and time zones. They
// lose their guests and organizer, as in Gmail: a server that schedules
// would write to all of them.
func objects(data []byte) (map[string]*ical.Calendar, []string, error) {
	out, order := map[string]*ical.Calendar{}, []string{}
	dec := ical.NewDecoder(bytes.NewReader(data))
	for {
		c, err := dec.Decode()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		fixZones(c)
		zones := map[string]*ical.Component{}
		for _, ch := range c.Children {
			if ch.Name == ical.CompTimezone {
				id, _ := ch.Props.Text(ical.PropTimezoneID)
				zones[id] = ch
			}
		}
		for _, ch := range c.Children {
			if ch.Name != ical.CompEvent || ch.Props.Get(ical.PropDateTimeStart) == nil {
				continue
			}
			uid, _ := ch.Props.Text(ical.PropUID)
			if uid == "" {
				uid = newUID()
				ch.Props.SetText(ical.PropUID, uid)
			}
			ch.Props.Del(ical.PropAttendee)
			ch.Props.Del(ical.PropOrganizer)
			if ch.Props.Get(ical.PropDateTimeStamp) == nil {
				ch.Props.SetDateTime(ical.PropDateTimeStamp, time.Now().UTC())
			}
			o := out[uid]
			if o == nil {
				o = ical.NewCalendar()
				o.Props.SetText(ical.PropVersion, "2.0")
				o.Props.SetText(ical.PropProductID, "-//Petrel//Petrel//EN")
				out[uid] = o
				order = append(order, uid)
			}
			for _, name := range []string{ical.PropDateTimeStart, ical.PropDateTimeEnd, ical.PropRecurrenceID} {
				if p := ch.Props.Get(name); p != nil {
					id := p.Params.Get(ical.PropTimezoneID)
					if z := zones[id]; z != nil && !hasZone(o, id) {
						o.Children = append([]*ical.Component{z}, o.Children...)
					}
				}
			}
			o.Children = append(o.Children, ch)
		}
	}
	if len(order) == 0 {
		return nil, nil, ErrNoCalendar
	}
	if len(order) > MaxImport {
		return nil, nil, ErrTooMany
	}
	for _, o := range out {
		addZones(o)
	}
	return out, order, nil
}

func hasZone(c *ical.Calendar, id string) bool {
	for _, ch := range c.Children {
		if ch.Name == ical.CompTimezone {
			if x, _ := ch.Props.Text(ical.PropTimezoneID); x == id {
				return true
			}
		}
	}
	return false
}

// Import adds the events of an iCalendar file to a calendar. Those it has
// already are left alone, so a file can be imported again.
func (c *Client) Import(ctx context.Context, calendar string, data []byte) (Imported, error) {
	var res Imported
	objs, order, err := objects(data)
	if err != nil {
		return res, err
	}
	there, err := c.query(ctx, calendar, ical.CompEvent, time.Time{}, time.Time{})
	if err != nil {
		return res, err
	}
	known := map[string]bool{}
	for _, o := range there {
		for _, ch := range o.data.Children {
			if uid, _ := ch.Props.Text(ical.PropUID); uid != "" {
				known[uid] = true
			}
		}
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, 6)
	var last error
	for _, uid := range order {
		if known[uid] {
			res.Known++
			continue
		}
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			_, err := c.PutRaw(ctx, calendar, objs[uid])
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				res.Failed++
				last = err
			} else {
				res.Added++
			}
		})
	}
	wg.Wait()
	if res.Added == 0 && last != nil {
		return res, last
	}
	return res, nil
}

// find is the object in a calendar that holds the event uid.
func (c *Client) find(ctx context.Context, calendar, uid string) (*object, error) {
	// Where Petrel puts the events it makes and takes.
	href := strings.TrimSuffix(calendar, "/") + "/" + url.PathEscape(strings.ReplaceAll(uid, "/", "_")) + ".ics"
	if data, err := c.get(ctx, href); err == nil {
		if master, _ := split(data); master != nil {
			if id, _ := master.Props.Text(ical.PropUID); id == uid {
				return &object{href, data}, nil
			}
		}
	}
	list, err := c.query(ctx, calendar, ical.CompEvent, time.Time{}, time.Time{})
	if err != nil {
		return nil, err
	}
	for _, o := range list {
		if master, _ := split(o.data); master != nil {
			if id, _ := master.Props.Text(ical.PropUID); id == uid {
				return &o, nil
			}
		}
	}
	return nil, nil
}

// ErrSeries: a new time can't be taken for a whole series.
var ErrSeries = errors.New("cal: a series can't take a proposed time")

// ErrGone: no calendar has the event any more.
var ErrGone = errors.New("cal: the event isn't in the calendars")

// Counter is an answer to an invitation that proposes another time
// (RFC 5546, 3.2.7), from me, for the organizer.
func Counter(inv *ical.Calendar, me, name string, start, end time.Time, note string) (*ical.Calendar, error) {
	master, exceptions := split(inv)
	if master == nil || len(exceptions) > 0 || master.Props.Get(ical.PropRecurrenceRule) != nil {
		return nil, ErrSeries
	}
	out, err := Reply(inv, me, name, "TENTATIVE")
	if err != nil {
		return nil, err
	}
	out.Props.SetText(ical.PropMethod, "COUNTER")
	for _, ev := range out.Children {
		ev.Props.SetDateTime(ical.PropDateTimeStart, start.UTC())
		ev.Props.SetDateTime(ical.PropDateTimeEnd, end.UTC())
		setOptional(ev, ical.PropComment, note)
	}
	return out, nil
}

// Lookup is the event uid, in whichever of the calendars has it, or ErrGone.
func (c *Client) Lookup(ctx context.Context, calendars []Calendar, uid string) (*Event, error) {
	for _, k := range calendars {
		if IsShared(k.ID) {
			continue
		}
		o, err := c.find(ctx, k.ID, uid)
		if err != nil {
			return nil, err
		}
		if o == nil {
			continue
		}
		master, _ := split(o.data)
		e := read(master)
		e.Href, e.Calendar = o.path, k.ID
		return &e, nil
	}
	return nil, ErrGone
}

// Move puts a meeting of mine at another time, in whichever of the
// calendars has it, and asks its guests anew.
func (c *Client) Move(ctx context.Context, calendars []Calendar, uid string, start, end time.Time) error {
	for _, k := range calendars {
		if IsShared(k.ID) {
			continue
		}
		o, err := c.find(ctx, k.ID, uid)
		if err != nil {
			return err
		}
		if o == nil {
			continue
		}
		master, exceptions := split(o.data)
		if len(exceptions) > 0 || master.Props.Get(ical.PropRecurrenceRule) != nil {
			return ErrSeries
		}
		loc := zoneOf(master, "")
		master.Props.Set(timeProp(ical.PropDateTimeStart, start, false, loc))
		master.Props.Set(timeProp(ical.PropDateTimeEnd, end, false, loc))
		master.Props.Del(ical.PropDuration)
		organizer := ""
		if p := master.Props.Get(ical.PropOrganizer); p != nil {
			organizer = person(p).Email
		}
		for i, p := range master.Props[ical.PropAttendee] {
			if person(&p).Email != organizer {
				master.Props[ical.PropAttendee][i].Params.Set(ical.ParamParticipationStatus, "NEEDS-ACTION")
				master.Props[ical.PropAttendee][i].Params.Set(ical.ParamRSVP, "TRUE")
			}
		}
		bump(master)
		addZones(o.data)
		if _, err := c.c.PutCalendarObject(ctx, o.path, o.data); err != nil {
			return fmt.Errorf("cal: %w", err)
		}
		return nil
	}
	return ErrGone
}
