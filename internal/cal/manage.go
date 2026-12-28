package cal

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// ErrNotOffered: the server has no way to do this to its calendars.
var ErrNotOffered = errors.New("cal: the server doesn't offer this")

func escapeXML(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// CreateCalendar adds a calendar for events and tasks and returns its path.
func (c *Client) CreateCalendar(ctx context.Context, name string) (string, error) {
	path := strings.TrimSuffix(c.home, "/") + "/" + strings.ToLower(strings.NewReplacer("@", "-", ".", "-").Replace(newUID())) + "/"
	props := `<D:displayname>` + escapeXML(name) + `</D:displayname><C:supported-calendar-component-set><C:comp name="VEVENT"/><C:comp name="VTODO"/></C:supported-calendar-component-set>`
	const ns = ` xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav"`
	// CalDAV's own way first, then the extended MKCOL (RFC 5689), which
	// some servers have instead.
	for _, try := range []struct{ method, body string }{
		{"MKCALENDAR", `<?xml version="1.0" encoding="utf-8"?><C:mkcalendar` + ns + `><D:set><D:prop>` + props + `</D:prop></D:set></C:mkcalendar>`},
		{"MKCOL", `<?xml version="1.0" encoding="utf-8"?><D:mkcol` + ns + `><D:set><D:prop><D:resourcetype><D:collection/><C:calendar/></D:resourcetype>` + props + `</D:prop></D:set></D:mkcol>`},
	} {
		_, st, err := c.send(ctx, try.method, path, "", []byte(try.body))
		switch {
		case err != nil:
			return "", err
		case st >= 200 && st < 300:
			return path, nil
		case !notOffered(st):
			return "", fmt.Errorf("cal: %s: %d", try.method, st)
		}
	}
	return "", ErrNotOffered
}

func notOffered(status int) bool {
	switch status {
	case http.StatusForbidden, http.StatusMethodNotAllowed, http.StatusNotImplemented, http.StatusBadRequest, http.StatusUnsupportedMediaType:
		return true
	}
	return false
}

// RenameCalendar gives a calendar another name on the server.
func (c *Client) RenameCalendar(ctx context.Context, path, name string) error {
	return c.setProp(ctx, path, `<D:displayname>`+escapeXML(name)+`</D:displayname>`)
}

// ColorCalendar gives a calendar a colour on the server, where Apple's
// Calendar and other apps look for it too.
func (c *Client) ColorCalendar(ctx context.Context, path, color string) error {
	return c.setProp(ctx, path, `<A:calendar-color xmlns:A="http://apple.com/ns/ical/">`+escapeXML(color)+`</A:calendar-color>`)
}

var serverColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}([0-9a-fA-F]{2})?$`)

// colors are the colours the server keeps, by path without its last slash.
// Many servers keep none: that is no error.
func (c *Client) colors(ctx context.Context) map[string]string {
	body, st, err := c.send(ctx, "PROPFIND", c.home, "1", []byte(`<?xml version="1.0" encoding="utf-8"?><D:propfind xmlns:D="DAV:" xmlns:A="http://apple.com/ns/ical/"><D:prop><A:calendar-color/></D:prop></D:propfind>`))
	if err != nil || st != http.StatusMultiStatus {
		return nil
	}
	var ms struct {
		Responses []struct {
			Href   string   `xml:"DAV: href"`
			Colors []string `xml:"propstat>prop>calendar-color"` // in Apple's namespace
		} `xml:"DAV: response"`
	}
	if xml.Unmarshal(body, &ms) != nil {
		return nil
	}
	out := map[string]string{}
	for _, r := range ms.Responses {
		u, err := url.Parse(strings.TrimSpace(r.Href))
		if err != nil {
			continue
		}
		for _, color := range r.Colors {
			if color = strings.TrimSpace(color); serverColor.MatchString(color) {
				out[strings.TrimSuffix(u.Path, "/")] = strings.ToLower(color[:7])
			}
		}
	}
	return out
}

// setProp sets a property of a calendar.
func (c *Client) setProp(ctx context.Context, path, prop string) error {
	body, st, err := c.send(ctx, "PROPPATCH", path, "", []byte(`<?xml version="1.0" encoding="utf-8"?><D:propertyupdate xmlns:D="DAV:"><D:set><D:prop>`+prop+`</D:prop></D:set></D:propertyupdate>`))
	if err != nil {
		return err
	}
	if notOffered(st) {
		return ErrNotOffered
	}
	if st < 200 || st >= 300 {
		return fmt.Errorf("cal: PROPPATCH: %d", st)
	}
	if st == http.StatusMultiStatus {
		// The request went through; whether the property did is inside.
		var ms struct {
			Status []string `xml:"DAV: response>propstat>status"`
		}
		if err := xml.Unmarshal(body, &ms); err != nil {
			return err
		}
		for _, s := range ms.Status {
			if !strings.Contains(s, " 200") {
				return ErrNotOffered
			}
		}
	}
	return nil
}

// DeleteCalendar removes a calendar with everything in it.
func (c *Client) DeleteCalendar(ctx context.Context, path string) error {
	_, st, err := c.send(ctx, http.MethodDelete, path, "", nil)
	if err != nil {
		return err
	}
	if notOffered(st) {
		return ErrNotOffered
	}
	if (st < 200 || st >= 300) && st != http.StatusNotFound {
		return fmt.Errorf("cal: DELETE: %d", st)
	}
	return nil
}
