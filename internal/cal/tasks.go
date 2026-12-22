package cal

import (
	"context"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-webdav/caldav"
)

// Task is a to-do (VTODO) in a calendar, as Gmail's and Outlook's tasks
// made from a message: keel's calendars keep them beside the events, so
// the keel suite and any CalDAV app show the same list.
type Task struct {
	Href     string     `json:"href"`
	Calendar string     `json:"calendar"`
	UID      string     `json:"uid"`
	Title    string     `json:"title"`
	Note     string     `json:"note,omitempty"`
	Due      *time.Time `json:"due,omitempty"` // a date: midnight UTC
	Done     bool       `json:"done"`
	URL      string     `json:"url,omitempty"` // the message it came from
	Created  time.Time  `json:"created"`
}

// Tasks lists a calendar's to-dos.
func (c *Client) Tasks(ctx context.Context, calendar string) ([]Task, error) {
	objs, err := c.c.QueryCalendar(ctx, calendar, &caldav.CalendarQuery{
		CompRequest: caldav.CalendarCompRequest{Name: ical.CompCalendar, AllProps: true, AllComps: true},
		CompFilter:  caldav.CompFilter{Name: ical.CompCalendar, Comps: []caldav.CompFilter{{Name: ical.CompToDo}}},
	})
	if err != nil {
		return nil, err
	}
	out := []Task{}
	for _, o := range objs {
		for _, ch := range o.Data.Children {
			if ch.Name == ical.CompToDo {
				out = append(out, readTask(ch, o.Path, calendar))
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Created.After(out[j].Created) })
	return out, nil
}

func readTask(comp *ical.Component, href, calendar string) Task {
	t := Task{Href: href, Calendar: calendar}
	t.UID, _ = comp.Props.Text(ical.PropUID)
	t.Title, _ = comp.Props.Text(ical.PropSummary)
	t.Note, _ = comp.Props.Text(ical.PropDescription)
	if p := comp.Props.Get(ical.PropURL); p != nil {
		t.URL = p.Value
	}
	status, _ := comp.Props.Text(ical.PropStatus)
	t.Done = strings.EqualFold(status, "COMPLETED") || comp.Props.Get(ical.PropCompleted) != nil
	if p := comp.Props.Get(ical.PropDue); p != nil {
		if d, err := p.DateTime(time.UTC); err == nil {
			d = NearestDay(d)
			t.Due = &d
		}
	}
	if p := comp.Props.Get(ical.PropCreated); p != nil {
		t.Created, _ = p.DateTime(time.UTC)
	} else if p := comp.Props.Get(ical.PropDateTimeStamp); p != nil {
		t.Created, _ = p.DateTime(time.UTC)
	}
	return t
}

// TaskInput is a to-do to save.
type TaskInput struct {
	Href     string // "" for a new one
	Calendar string
	Title    string
	Note     string
	Due      *time.Time // a date; nil: none
	Done     bool
	URL      string // "" keeps the link it has
}

// SaveTask creates or changes a to-do, keeping what Petrel doesn't edit.
func (c *Client) SaveTask(ctx context.Context, in TaskInput) (string, error) {
	var data *ical.Calendar
	var comp *ical.Component
	href := in.Href
	if href != "" {
		obj, err := c.c.GetCalendarObject(ctx, href)
		if err != nil {
			return "", err
		}
		data = obj.Data
		for _, ch := range data.Children {
			if ch.Name == ical.CompToDo {
				comp = ch
			}
		}
	}
	now := time.Now().UTC()
	if comp == nil {
		data = ical.NewCalendar()
		data.Props.SetText(ical.PropVersion, "2.0")
		data.Props.SetText(ical.PropProductID, "-//Petrel//Petrel//EN")
		comp = ical.NewComponent(ical.CompToDo)
		uid := newUID()
		comp.Props.SetText(ical.PropUID, uid)
		comp.Props.SetDateTime(ical.PropCreated, now)
		data.Children = append(data.Children, comp)
		href = strings.TrimSuffix(in.Calendar, "/") + "/" + url.PathEscape(strings.ReplaceAll(uid, "/", "_")) + ".ics"
	}
	comp.Props.SetDateTime(ical.PropDateTimeStamp, now)
	comp.Props.SetDateTime(ical.PropLastModified, now)
	comp.Props.SetText(ical.PropSummary, in.Title)
	setOptional(comp, ical.PropDescription, in.Note)
	if in.URL != "" {
		p := ical.NewProp(ical.PropURL)
		p.SetValueType(ical.ValueURI)
		p.Value = in.URL
		comp.Props.Set(p)
	}
	comp.Props.Del(ical.PropDue)
	if in.Due != nil {
		comp.Props.SetDate(ical.PropDue, DayOf(*in.Due))
	}
	wasDone := comp.Props.Get(ical.PropCompleted) != nil
	if in.Done {
		comp.Props.SetText(ical.PropStatus, "COMPLETED")
		comp.Props.SetText(ical.PropPercentComplete, "100")
		if !wasDone {
			comp.Props.SetDateTime(ical.PropCompleted, now)
		}
	} else {
		comp.Props.SetText(ical.PropStatus, "NEEDS-ACTION")
		comp.Props.Del(ical.PropCompleted)
		comp.Props.Del(ical.PropPercentComplete)
	}
	if _, err := c.c.PutCalendarObject(ctx, href, data); err != nil {
		return "", err
	}
	return href, nil
}
