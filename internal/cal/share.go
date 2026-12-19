package cal

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Share is one person a calendar is shared with (CalendarServer sharing,
// as keel-mail serves it).
type Share struct {
	Email string `json:"email"`
	Name  string `json:"name,omitempty"`
	// Write: may add and change events; else read only.
	Write bool `json:"write"`
}

// ErrNoSharing: the server does not list or take shares for this calendar.
var ErrNoSharing = errors.New("cal: the server does not share this calendar")

// IsShared reports whether a calendar path is someone else's calendar
// shared with this account (keel-mail names them shared-<id>).
func IsShared(path string) bool {
	return strings.Contains(path, "/shared-")
}

func (c *Client) url(path string) (string, error) {
	b, err := url.Parse(c.base)
	if err != nil {
		return "", err
	}
	return b.ResolveReference(&url.URL{Path: path}).String(), nil
}

func (c *Client) send(ctx context.Context, method, path string, depth string, body []byte) ([]byte, int, error) {
	u, err := c.url(path)
	if err != nil {
		return nil, 0, err
	}
	req, err := http.NewRequestWithContext(ctx, method, u, bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	if depth != "" {
		req.Header.Set("Depth", depth)
	}
	res, err := c.raw.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	return b, res.StatusCode, err
}

// Shares lists who the calendar at path is shared with.
func (c *Client) Shares(ctx context.Context, path string) ([]Share, error) {
	body, st, err := c.send(ctx, "PROPFIND", path, "0", []byte(`<?xml version="1.0" encoding="utf-8"?>
<D:propfind xmlns:D="DAV:" xmlns:CS="http://calendarserver.org/ns/"><D:prop><CS:invite/></D:prop></D:propfind>`))
	if err != nil {
		return nil, err
	}
	if st != http.StatusMultiStatus {
		return nil, fmt.Errorf("cal: list shares: %d", st)
	}
	var ms struct {
		Responses []struct {
			Propstats []struct {
				Status string `xml:"DAV: status"`
				Prop   struct {
					Invite *struct {
						Users []struct {
							Href   string `xml:"DAV: href"`
							Name   string `xml:"http://calendarserver.org/ns/ common-name"`
							Access struct {
								ReadWrite *struct{} `xml:"http://calendarserver.org/ns/ read-write"`
							} `xml:"http://calendarserver.org/ns/ access"`
						} `xml:"http://calendarserver.org/ns/ user"`
					} `xml:"http://calendarserver.org/ns/ invite"`
				} `xml:"DAV: prop"`
			} `xml:"DAV: propstat"`
		} `xml:"DAV: response"`
	}
	if err := xml.Unmarshal(body, &ms); err != nil {
		return nil, err
	}
	for _, r := range ms.Responses {
		for _, ps := range r.Propstats {
			if ps.Prop.Invite == nil || !strings.Contains(ps.Status, " 200 ") {
				continue
			}
			out := []Share{}
			for _, u := range ps.Prop.Invite.Users {
				out = append(out, Share{Email: strings.TrimPrefix(strings.ToLower(u.Href), "mailto:"), Name: u.Name, Write: u.Access.ReadWrite != nil})
			}
			return out, nil
		}
	}
	return nil, ErrNoSharing
}

// SetShare shares the calendar at path with email (write or read only),
// or ends the share when remove is set.
func (c *Client) SetShare(ctx context.Context, path, email string, write, remove bool) error {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?><CS:share xmlns:D="DAV:" xmlns:CS="http://calendarserver.org/ns/">`)
	href := "mailto:" + strings.TrimSpace(email)
	var esc bytes.Buffer
	_ = xml.EscapeText(&esc, []byte(href))
	switch {
	case remove:
		b.WriteString(`<CS:remove><D:href>` + esc.String() + `</D:href></CS:remove>`)
	case write:
		b.WriteString(`<CS:set><D:href>` + esc.String() + `</D:href><CS:read-write/></CS:set>`)
	default:
		b.WriteString(`<CS:set><D:href>` + esc.String() + `</D:href><CS:read/></CS:set>`)
	}
	b.WriteString(`</CS:share>`)
	body, st, err := c.send(ctx, http.MethodPost, path, "", []byte(b.String()))
	if err != nil {
		return err
	}
	switch {
	case st < 300:
		return nil
	case st == http.StatusBadRequest:
		return &ShareError{Msg: strings.TrimSpace(string(body))}
	case st == http.StatusForbidden:
		return ErrNoSharing
	}
	return fmt.Errorf("cal: share: %d", st)
}

// ShareError is a share the server refused, such as an address outside
// the workspace.
type ShareError struct{ Msg string }

func (e *ShareError) Error() string { return e.Msg }
