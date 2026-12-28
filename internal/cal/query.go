package cal

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/emersion/go-ical"
)

// object is one resource of a calendar: an event with its exceptions, or a
// to-do.
type object struct {
	path string
	data *ical.Calendar
}

// query asks a calendar for its events or to-dos (component), those between
// from and to if given. go-webdav's own query gives up on the whole
// calendar when one object in it can't be read; this one leaves out that
// object only.
func (c *Client) query(ctx context.Context, calendar, component string, from, to time.Time) ([]object, error) {
	span := ""
	if !from.IsZero() {
		const utc = "20060102T150405Z"
		span = fmt.Sprintf(`<C:time-range start="%s" end="%s"/>`, from.UTC().Format(utc), to.UTC().Format(utc))
	}
	body := `<?xml version="1.0" encoding="utf-8"?><C:calendar-query xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav"><D:prop><C:calendar-data/></D:prop>` +
		`<C:filter><C:comp-filter name="VCALENDAR"><C:comp-filter name="` + component + `">` + span + `</C:comp-filter></C:comp-filter></C:filter></C:calendar-query>`
	u, err := c.url(calendar)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "REPORT", u, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	req.Header.Set("Depth", "1")
	res, err := c.raw.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusMultiStatus {
		return nil, fmt.Errorf("cal: %s", res.Status)
	}
	var ms struct {
		Responses []struct {
			Href  string `xml:"DAV: href"`
			Props []struct {
				Prop struct {
					Data string `xml:"urn:ietf:params:xml:ns:caldav calendar-data"`
				} `xml:"DAV: prop"`
			} `xml:"DAV: propstat"`
		} `xml:"DAV: response"`
	}
	if err := xml.NewDecoder(io.LimitReader(res.Body, 128<<20)).Decode(&ms); err != nil {
		return nil, err
	}
	out := []object{}
	for _, r := range ms.Responses {
		href, err := url.Parse(strings.TrimSpace(r.Href))
		if err != nil {
			continue
		}
		for _, p := range r.Props {
			if strings.TrimSpace(p.Prop.Data) == "" {
				continue
			}
			if data, err := Decode([]byte(p.Prop.Data)); err == nil {
				out = append(out, object{href.Path, data})
			}
		}
	}
	return out, nil
}

// get reads one object of a calendar.
func (c *Client) get(ctx context.Context, href string) (*ical.Calendar, error) {
	obj, err := c.c.GetCalendarObject(ctx, href)
	if err != nil {
		return nil, err
	}
	fixZones(obj.Data)
	return obj.Data, nil
}

// Decode reads iCalendar data.
func Decode(data []byte) (*ical.Calendar, error) {
	out, err := ical.NewDecoder(bytes.NewReader(data)).Decode()
	if err != nil {
		return nil, err
	}
	fixZones(out)
	return out, nil
}
