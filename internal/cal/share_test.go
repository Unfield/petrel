package cal

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestShares(t *testing.T) {
	var posted string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "PROPFIND":
			w.WriteHeader(http.StatusMultiStatus)
			io.WriteString(w, `<?xml version="1.0"?><multistatus xmlns="DAV:"><response><href>/dav/cal/a/calendars/default/</href>
<propstat><prop><invite xmlns="http://calendarserver.org/ns/"><user><href xmlns="DAV:">mailto:Bob@x.test</href><common-name>Bob</common-name>
<access><read-write/></access></user><user><href xmlns="DAV:">mailto:cy@x.test</href><access><read/></access></user></invite></prop>
<status>HTTP/1.1 200 OK</status></propstat></response></multistatus>`)
		case http.MethodPost:
			b, _ := io.ReadAll(r.Body)
			posted = string(b)
			if strings.Contains(posted, "eve@") {
				http.Error(w, "not a mailbox of this workspace: mailto:eve@z.test", http.StatusBadRequest)
			}
		}
	}))
	defer srv.Close()
	c := &Client{raw: authed{srv.Client(), func(*http.Request) error { return nil }}, base: srv.URL + "/dav/cal/"}
	ctx := context.Background()
	got, err := c.Shares(ctx, "/dav/cal/a/calendars/default/")
	if err != nil || len(got) != 2 || got[0] != (Share{Email: "bob@x.test", Name: "Bob", Write: true}) || got[1].Write {
		t.Fatalf("shares: %+v %v", got, err)
	}
	if err := c.SetShare(ctx, "/dav/cal/a/calendars/default/", "cy@x.test", true, false); err != nil || !strings.Contains(posted, "<CS:read-write/>") || !strings.Contains(posted, "mailto:cy@x.test") {
		t.Fatalf("set: %v %s", err, posted)
	}
	if err := c.SetShare(ctx, "/dav/cal/a/calendars/default/", "cy@x.test", false, true); err != nil || !strings.Contains(posted, "<CS:remove>") {
		t.Fatalf("remove: %v %s", err, posted)
	}
	var se *ShareError
	if err := c.SetShare(ctx, "/dav/cal/a/calendars/default/", "eve@z.test", false, false); err == nil || !asShareError(err, &se) {
		t.Fatalf("stranger: %v", err)
	}
	if !IsShared("/dav/cal/a/calendars/shared-dcol_1/") || IsShared("/dav/cal/a/calendars/default/") {
		t.Fatal("IsShared")
	}
}

func asShareError(err error, se **ShareError) bool {
	e, ok := err.(*ShareError)
	*se = e
	return ok
}
