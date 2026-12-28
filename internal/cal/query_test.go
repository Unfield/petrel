package cal_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"petrel/internal/cal"
	"petrel/internal/cal/caltest"
)

const outlookZone = `BEGIN:VTIMEZONE
TZID:%s
BEGIN:STANDARD
DTSTART:16010101T030000
TZOFFSETFROM:+0200
TZOFFSETTO:+0100
RRULE:FREQ=YEARLY;BYDAY=-1SU;BYMONTH=10
END:STANDARD
BEGIN:DAYLIGHT
DTSTART:16010101T020000
TZOFFSETFROM:+0100
TZOFFSETTO:+0200
RRULE:FREQ=YEARLY;BYDAY=-1SU;BYMONTH=3
END:DAYLIGHT
END:VTIMEZONE
`

// TestOthersEvents: what other calendars write in their own way is shown,
// and one event nobody can read doesn't take the others with it.
func TestOthersEvents(t *testing.T) {
	event := func(title, zone, lines string) string {
		return "BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:x\n" + zone + "BEGIN:VEVENT\nUID:" + title + "\nDTSTAMP:20270101T000000Z\nSUMMARY:" + title + "\n" + lines + "\nEND:VEVENT\nEND:VCALENDAR\n"
	}
	objects := []string{
		"BEGIN:VCALENDAR\nthis is no calendar",
		event("windows", "", "DTSTART;TZID=W. Europe Standard Time:20270705T100000\nDTEND;TZID=W. Europe Standard Time:20270705T110000"),
		event("quoted", "", "DTSTART;TZID=\"Tokyo Standard Time\":20270705T180000\nDURATION:PT30M"),
		event("path", "", "DTSTART;TZID=/mozilla.org/20050126_1/Europe/Berlin:20270705T110000\nDTEND;TZID=/mozilla.org/20050126_1/Europe/Berlin:20270705T120000"),
		event("made up", fmt.Sprintf(outlookZone, "Customized Time Zone"), "DTSTART;TZID=Customized Time Zone:20270705T120000\nDTEND;TZID=Customized Time Zone:20270705T130000"),
		event("nowhere", "", "DTSTART;TZID=Middle Earth:20270706T120000\nDTEND;TZID=Middle Earth:20270706T130000"),
		event("left out", "", "DTSTART;TZID=Romance Standard Time:20270705T130000\nDURATION:PT1H\nRRULE:FREQ=DAILY;COUNT=4\nEXDATE;TZID=Romance Standard Time:20270706T130000,20270707T130000,garbage"),
		event("added", "", "DTSTART:20270701T120000Z\nDURATION:PT1H\nRRULE:FREQ=DAILY;COUNT=1\nRDATE;VALUE=PERIOD:20270705T120000Z/PT1H,20270706T120000Z/PT1H"),
		event("bad rule", "", "DTSTART:20270705T130000Z\nDURATION:PT1H\nRRULE:FREQ=SOMETIMES"),
		event("bad rule elsewhere", "", "DTSTART:20250705T130000Z\nDURATION:PT1H\nRRULE:FREQ=SOMETIMES"),
	}
	dav := &caltest.Server{Password: "petrel", Calendars: []string{"Personal"}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "REPORT" {
			dav.ServeHTTP(w, r)
			return
		}
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `start="20270704T220000Z" end="20270711T220000Z"`) {
			t.Errorf("asked for %s", body)
		}
		w.WriteHeader(http.StatusMultiStatus)
		fmt.Fprint(w, `<?xml version="1.0"?><d:multistatus xmlns:d="DAV:" xmlns:cal="urn:ietf:params:xml:ns:caldav">`)
		for i, o := range objects {
			fmt.Fprintf(w, `<d:response><d:href>/dav/a%%20b/%d.ics</d:href><d:propstat><d:prop><cal:calendar-data>%s</cal:calendar-data></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`, i, strings.ReplaceAll(o, "\n", "&#13;\n"))
		}
		fmt.Fprint(w, `<d:response><d:href>/gone.ics</d:href><d:status>HTTP/1.1 404 Not Found</d:status></d:response></d:multistatus>`)
	}))
	defer srv.Close()
	auth := func(r *http.Request) error { r.SetBasicAuth("sam@petrel.test", "petrel"); return nil }
	c, _, err := cal.Connect(context.Background(), srv.Client(), auth, []string{srv.URL + "/dav/"})
	if err != nil {
		t.Fatal(err)
	}
	berlin, _ := time.LoadLocation("Europe/Berlin")
	from := time.Date(2027, 7, 5, 0, 0, 0, 0, berlin)
	events, err := c.Events(context.Background(), "/dav/a b/", from, from.AddDate(0, 0, 7))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{}
	for _, e := range events {
		if !strings.HasPrefix(e.Href, "/dav/a b/") {
			t.Errorf("href %q", e.Href)
		}
		got[e.Title] = append(got[e.Title], e.Start.In(berlin).Format("2. 15:04"))
	}
	for title, want := range map[string]string{
		"windows": "5. 10:00", "quoted": "5. 11:00", "path": "5. 11:00", "made up": "5. 12:00",
		"left out": "5. 13:00, 8. 13:00", "added": "5. 14:00, 6. 14:00", "bad rule": "5. 15:00", "bad rule elsewhere": "",
	} {
		if s := strings.Join(got[title], ", "); s != want {
			t.Errorf("%s: got %q, want %q", title, s, want)
		}
	}
	if len(got["nowhere"]) != 1 {
		t.Errorf("an event in an unknown zone: %v", got["nowhere"])
	}
}

// TestOutlookInvite: an invitation from Outlook has its time, and an event
// with its zones can be changed.
func TestOutlookInvite(t *testing.T) {
	ics := strings.ReplaceAll("BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:Microsoft Exchange Server 2010\nMETHOD:REQUEST\n"+fmt.Sprintf(outlookZone, "W. Europe Standard Time")+
		"BEGIN:VEVENT\nUID:040000008200E0\nDTSTAMP:20270101T000000Z\nSUMMARY:Jour fixe\nDTSTART;TZID=W. Europe Standard Time:20270705T100000\nDTEND;TZID=W. Europe Standard Time:20270705T110000\nRRULE:FREQ=WEEKLY;COUNT=3\nEND:VEVENT\nEND:VCALENDAR\n", "\n", "\r\n")
	inv, data, err := cal.ParseInvite([]byte(ics))
	if err != nil {
		t.Fatal(err)
	}
	first := time.Date(2027, 7, 5, 8, 0, 0, 0, time.UTC)
	if !inv.Event.Start.Equal(first) || !inv.Event.End.Equal(first.Add(time.Hour)) {
		t.Errorf("the invitation is at %v to %v", inv.Event.Start, inv.Event.End)
	}
	ctx := context.Background()
	c, home := connect(t)
	href, err := c.PutRaw(ctx, home, data)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteOccurrence(ctx, href, first.AddDate(0, 0, 7), cal.ScopeThis); err != nil {
		t.Fatal(err)
	}
	events, err := c.Events(ctx, home, first.AddDate(0, 0, -1), first.AddDate(0, 1, 0))
	if err != nil || len(events) != 2 || !events[1].Start.Equal(first.AddDate(0, 0, 14)) {
		t.Fatalf("after leaving out the second: %+v, %v", events, err)
	}
	stored, _, err := c.Object(ctx, href)
	if err != nil {
		t.Fatal(err)
	}
	out, err := cal.Encode(stored)
	if err != nil {
		t.Fatal(err)
	}
	if s := string(out); strings.Contains(s, "Standard Time") || strings.Count(s, "BEGIN:VTIMEZONE") != 1 || !strings.Contains(s, "TZID:Europe/Berlin") {
		t.Errorf("zones as stored:\n%s", s)
	}
}
