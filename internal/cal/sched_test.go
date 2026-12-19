package cal

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-ical"
)

func TestSetAttendees(t *testing.T) {
	comp := ical.NewComponent(ical.CompEvent)
	me := Person{Email: "ada@x.test", Name: "Ada"}
	SetAttendees(comp, me, []Person{{Email: "Bob@x.test", Name: "Bob"}, {Email: "raum@x.test", Name: "Elbe", Kind: "room"}, {Email: "bob@x.test"}})
	if o := comp.Props.Get(ical.PropOrganizer); o == nil || o.Value != "mailto:ada@x.test" {
		t.Fatalf("organizer: %+v", o)
	}
	atts := comp.Props[ical.PropAttendee]
	if len(atts) != 2 || atts[0].Value != "mailto:bob@x.test" || atts[0].Params.Get(ical.ParamParticipationStatus) != "NEEDS-ACTION" ||
		atts[1].Params.Get(ical.ParamCalendarUserType) != "ROOM" {
		t.Fatalf("attendees: %+v", atts)
	}
	// Bob accepted; keeping him keeps his answer, removing the room drops it.
	comp.Props[ical.PropAttendee][0].Params.Set(ical.ParamParticipationStatus, "ACCEPTED")
	SetAttendees(comp, me, []Person{{Email: "bob@x.test", Name: "Bob"}, {Email: "cy@y.test"}})
	atts = comp.Props[ical.PropAttendee]
	if len(atts) != 2 || atts[0].Params.Get(ical.ParamParticipationStatus) != "ACCEPTED" || atts[1].Value != "mailto:cy@y.test" {
		t.Fatalf("after change: %+v", atts)
	}
	SetAttendees(comp, me, nil)
	if comp.Props.Get(ical.PropOrganizer) != nil || len(comp.Props[ical.PropAttendee]) != 0 {
		t.Fatal("not a plain event again")
	}
}

func TestFreeBusy(t *testing.T) {
	var posted string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "PROPFIND":
			w.WriteHeader(http.StatusMultiStatus)
			io.WriteString(w, `<?xml version="1.0"?><multistatus xmlns="DAV:"><response><href>/dav/cal/a/</href><propstat><prop>
<schedule-outbox-URL xmlns="urn:ietf:params:xml:ns:caldav"><href xmlns="DAV:">/dav/cal/a/outbox/</href></schedule-outbox-URL>
</prop><status>HTTP/1.1 200 OK</status></propstat></response></multistatus>`)
		case http.MethodPost:
			if r.URL.Path != "/dav/cal/a/outbox/" {
				http.NotFound(w, r)
				return
			}
			b, _ := io.ReadAll(r.Body)
			posted = string(b)
			io.WriteString(w, `<?xml version="1.0"?><C:schedule-response xmlns:C="urn:ietf:params:xml:ns:caldav" xmlns:D="DAV:">
<C:response><C:recipient><D:href>mailto:bob@x.test</D:href></C:recipient><C:request-status>2.0;Success</C:request-status>
<C:calendar-data>BEGIN:VCALENDAR&#13;
VERSION:2.0&#13;
METHOD:REPLY&#13;
BEGIN:VFREEBUSY&#13;
UID:1&#13;
DTSTAMP:20261201T000000Z&#13;
FREEBUSY:20261221T090000Z/20261221T100000Z,20261221T140000Z/PT30M&#13;
END:VFREEBUSY&#13;
END:VCALENDAR&#13;
</C:calendar-data></C:response>
<C:response><C:recipient><D:href>mailto:eve@z.test</D:href></C:recipient><C:request-status>3.7;Invalid calendar user</C:request-status></C:response>
</C:schedule-response>`)
		}
	}))
	defer srv.Close()
	c := &Client{raw: authed{srv.Client(), func(*http.Request) error { return nil }}, base: srv.URL + "/dav/cal/", principal: "/dav/cal/a/"}
	from := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	got, err := c.FreeBusy(context.Background(), "ada@x.test", []string{"bob@x.test", "eve@z.test"}, from, from.Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(posted, "METHOD:REQUEST") || !strings.Contains(posted, "ATTENDEE:mailto:eve@z.test") {
		t.Fatalf("request: %s", posted)
	}
	b := got["bob@x.test"]
	if len(got) != 1 || len(b) != 2 || b[0].End.Sub(b[0].Start) != time.Hour || b[1].End.Sub(b[1].Start) != 30*time.Minute {
		t.Fatalf("busy: %+v", got)
	}
}
