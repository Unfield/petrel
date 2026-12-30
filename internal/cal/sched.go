package cal

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-vcard"
	"github.com/emersion/go-webdav/carddav"
)

// SetAttendees makes the event a meeting of organizer with attendees, or
// a plain event again when attendees is empty. Attendees already on the
// event keep their answer; new ones are asked (NEEDS-ACTION, RSVP).
func SetAttendees(comp *ical.Component, organizer Person, attendees []Person) {
	old := map[string]ical.Prop{}
	for _, p := range comp.Props[ical.PropAttendee] {
		old[person(&p).Email] = p
	}
	comp.Props.Del(ical.PropAttendee)
	if len(attendees) == 0 {
		comp.Props.Del(ical.PropOrganizer)
		return
	}
	if comp.Props.Get(ical.PropOrganizer) == nil && organizer.Email != "" {
		p := ical.NewProp(ical.PropOrganizer)
		p.Value = "mailto:" + organizer.Email
		if organizer.Name != "" {
			p.Params.Set(ical.ParamCommonName, organizer.Name)
		}
		comp.Props.Set(p)
	}
	seen := map[string]bool{}
	for _, a := range attendees {
		email := strings.ToLower(strings.TrimSpace(a.Email))
		if email == "" || seen[email] {
			continue
		}
		seen[email] = true
		p, ok := old[email]
		if !ok {
			p = *ical.NewProp(ical.PropAttendee)
			p.Value = "mailto:" + email
			p.Params.Set(ical.ParamParticipationStatus, "NEEDS-ACTION")
			p.Params.Set(ical.ParamRSVP, "TRUE")
			p.Params.Set("ROLE", "REQ-PARTICIPANT")
		}
		if a.Name != "" {
			p.Params.Set(ical.ParamCommonName, a.Name)
		}
		switch a.Kind {
		case "room":
			p.Params.Set(ical.ParamCalendarUserType, "ROOM")
		case "resource":
			p.Params.Set(ical.ParamCalendarUserType, "RESOURCE")
		}
		comp.Props.Add(&p)
	}
	if len(comp.Props[ical.PropAttendee]) == 0 {
		comp.Props.Del(ical.PropOrganizer)
	}
}

// Busy is a busy time of someone's calendars.
type Busy struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// ErrNoFreeBusy: the server does not answer free/busy requests.
var ErrNoFreeBusy = errors.New("cal: the server does not tell free/busy times")

// Invites reports whether the server sends invitations by itself when an
// event with attendees is saved (RFC 6638).
func (c *Client) Invites(ctx context.Context) bool {
	_, err := c.principalHref(ctx, "urn:ietf:params:xml:ns:caldav", "schedule-outbox-URL")
	return err == nil
}

// FreeBusy asks the server for the busy times of people between from and
// to (RFC 6638 §5). People the server doesn't know are left out.
func (c *Client) FreeBusy(ctx context.Context, organizer string, emails []string, from, to time.Time) (map[string][]Busy, error) {
	outbox, err := c.principalHref(ctx, "urn:ietf:params:xml:ns:caldav", "schedule-outbox-URL")
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Petrel//Petrel//EN\r\nMETHOD:REQUEST\r\nBEGIN:VFREEBUSY\r\n")
	fmt.Fprintf(&b, "UID:%s\r\nDTSTAMP:%s\r\nDTSTART:%s\r\nDTEND:%s\r\nORGANIZER:mailto:%s\r\n", newUID(),
		time.Now().UTC().Format("20060102T150405Z"), from.UTC().Format("20060102T150405Z"), to.UTC().Format("20060102T150405Z"), clean(organizer))
	for _, e := range emails {
		fmt.Fprintf(&b, "ATTENDEE:mailto:%s\r\n", clean(e))
	}
	b.WriteString("END:VFREEBUSY\r\nEND:VCALENDAR\r\n")
	body, status, err := c.do(ctx, http.MethodPost, outbox, "", "text/calendar; charset=utf-8", []byte(b.String()))
	if err != nil {
		return nil, err
	}
	if status >= 300 {
		return nil, ErrNoFreeBusy
	}
	var res struct {
		Responses []struct {
			Recipient string `xml:"recipient>href"`
			Status    string `xml:"request-status"`
			Data      string `xml:"calendar-data"`
		} `xml:"response"`
	}
	if err := xml.Unmarshal(body, &res); err != nil {
		return nil, err
	}
	out := map[string][]Busy{}
	for _, r := range res.Responses {
		if !strings.HasPrefix(r.Status, "2.") {
			continue
		}
		data, err := ical.NewDecoder(strings.NewReader(r.Data)).Decode()
		if err != nil {
			continue
		}
		busy := []Busy{}
		for _, ch := range data.Children {
			if ch.Name != ical.CompFreeBusy {
				continue
			}
			for _, p := range ch.Props["FREEBUSY"] {
				if t := strings.ToUpper(p.Params.Get("FBTYPE")); t == "FREE" {
					continue
				}
				for _, period := range strings.Split(p.Value, ",") {
					a, z, ok := strings.Cut(period, "/")
					if !ok {
						continue
					}
					s, err := time.Parse("20060102T150405Z", a)
					if err != nil {
						continue
					}
					var e time.Time
					if strings.HasPrefix(z, "P") {
						d, err := (&ical.Prop{Name: ical.PropDuration, Value: z}).Duration()
						if err != nil {
							continue
						}
						e = s.Add(d)
					} else if e, err = time.Parse("20060102T150405Z", z); err != nil {
						continue
					}
					busy = append(busy, Busy{Start: s, End: e})
				}
			}
		}
		sort.Slice(busy, func(i, j int) bool { return busy[i].Start.Before(busy[j].Start) })
		out[person(&ical.Prop{Value: r.Recipient}).Email] = busy
	}
	return out, nil
}

// Room is a room or piece of equipment from the account's address books
// (vCard KIND location or device).
type Room struct {
	Email string `json:"email"`
	Name  string `json:"name"`
	Kind  string `json:"kind"` // room or resource
}

// Rooms lists the rooms and equipment in the account's address books.
func (c *Client) Rooms(ctx context.Context) ([]Room, error) {
	cc, err := carddav.NewClient(c.raw, c.base)
	if err != nil {
		return nil, err
	}
	home, err := cc.FindAddressBookHomeSet(ctx, c.principal)
	if err != nil {
		return nil, err
	}
	books, err := cc.FindAddressBooks(ctx, home)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := []Room{}
	for _, book := range books {
		objs, err := cc.QueryAddressBook(ctx, book.Path, &carddav.AddressBookQuery{
			DataRequest: carddav.AddressDataRequest{Props: []string{vcard.FieldKind, vcard.FieldFormattedName, vcard.FieldEmail}},
			PropFilters: []carddav.PropFilter{{Name: vcard.FieldKind}},
		})
		if err != nil {
			continue
		}
		for _, o := range objs {
			kind := ""
			switch strings.ToLower(o.Card.Value(vcard.FieldKind)) {
			case "location":
				kind = "room"
			case "device":
				kind = "resource"
			default:
				continue
			}
			email := strings.ToLower(o.Card.Value(vcard.FieldEmail))
			if email == "" || seen[email] {
				continue
			}
			seen[email] = true
			name := o.Card.Value(vcard.FieldFormattedName)
			if name == "" {
				name = email
			}
			out = append(out, Room{Email: email, Name: name, Kind: kind})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// principalHref reads an href property of the user's principal.
func (c *Client) principalHref(ctx context.Context, ns, name string) (string, error) {
	body := fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?><D:propfind xmlns:D="DAV:" xmlns:X=%q><D:prop><X:%s/></D:prop></D:propfind>`, ns, name)
	b, status, err := c.do(ctx, "PROPFIND", c.principal, "0", "application/xml; charset=utf-8", []byte(body))
	if err != nil {
		return "", err
	}
	if status >= 300 {
		return "", ErrNoFreeBusy
	}
	dec := xml.NewDecoder(bytes.NewReader(b))
	in := false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Space == ns && t.Name.Local == name {
				in = true
			}
			if in && t.Name.Space == "DAV:" && t.Name.Local == "href" {
				var href string
				if dec.DecodeElement(&href, &t) == nil && strings.TrimSpace(href) != "" {
					return strings.TrimSpace(href), nil
				}
			}
		case xml.EndElement:
			if t.Name.Space == ns && t.Name.Local == name {
				in = false
			}
		}
	}
	return "", ErrNoFreeBusy
}

func (c *Client) do(ctx context.Context, method, path, depth, contentType string, body []byte) ([]byte, int, error) {
	u, err := c.url(path)
	if err != nil {
		return nil, 0, err
	}
	req, err := http.NewRequestWithContext(ctx, method, u, bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", contentType)
	if depth != "" {
		req.Header.Set("Depth", depth)
	}
	res, err := c.raw.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	return b, res.StatusCode, err
}

// clean keeps an address on one line.
func clean(s string) string {
	return strings.NewReplacer("\r", "", "\n", "", ",", "", ";", "", ":", "").Replace(strings.TrimSpace(s))
}

// People lists everyone with an email address in the account's address
// books (a team directory included), one entry per address. Rooms,
// equipment and groups are left out.
func (c *Client) People(ctx context.Context) ([]Person, error) {
	cc, err := carddav.NewClient(c.raw, c.base)
	if err != nil {
		return nil, err
	}
	home, err := cc.FindAddressBookHomeSet(ctx, c.principal)
	if err != nil {
		return nil, err
	}
	books, err := cc.FindAddressBooks(ctx, home)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := []Person{}
	for _, book := range books {
		objs, err := cc.QueryAddressBook(ctx, book.Path, &carddav.AddressBookQuery{
			DataRequest: carddav.AddressDataRequest{Props: []string{vcard.FieldKind, vcard.FieldFormattedName, vcard.FieldEmail}},
			PropFilters: []carddav.PropFilter{{Name: vcard.FieldEmail}},
		})
		if err != nil {
			continue
		}
		for _, o := range objs {
			switch strings.ToLower(o.Card.Value(vcard.FieldKind)) {
			case "location", "device", "group":
				continue
			}
			name := strings.TrimSpace(o.Card.Value(vcard.FieldFormattedName))
			for _, f := range o.Card[vcard.FieldEmail] {
				email := strings.ToLower(strings.TrimSpace(f.Value))
				if email == "" || !strings.Contains(email, "@") || seen[email] {
					continue
				}
				seen[email] = true
				out = append(out, Person{Name: name, Email: email})
				if len(out) == 5000 {
					return out, nil
				}
			}
		}
	}
	return out, nil
}
