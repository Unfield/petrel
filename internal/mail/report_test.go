package mail

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"
)

// Reporting is one change over JMAP, the mark together with the move; a
// server that refuses the mark still gets the message out of the inbox.
func TestReportJMAP(t *testing.T) {
	for _, refuses := range []bool{false, true} {
		var sent []map[string]any
		rt := roundTrip(func(r *http.Request) (*http.Response, error) {
			answer := `{"apiUrl":"https://jmap.example.test/api","primaryAccounts":{"urn:ietf:params:jmap:mail":"a"},"accounts":{"a":{"name":"a","accountCapabilities":{"urn:ietf:params:jmap:mail":{}}}},"capabilities":{}}`
			if r.Method == http.MethodPost {
				var in struct{ MethodCalls [][]any }
				if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
					t.Fatal(err)
				}
				patch := in.MethodCalls[0][1].(map[string]any)["update"].(map[string]any)["m1"].(map[string]any)
				sent = append(sent, patch)
				answer = `{"methodResponses":[["Email/set",{"updated":{"m1":null}},"s"]]}`
				if _, mark := patch["keywords/$phishing"]; mark && refuses {
					answer = `{"methodResponses":[["Email/set",{"notUpdated":{"m1":{"type":"invalidProperties"}}},"s"]]}`
				}
			}
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(answer)), Request: r}, nil
		})
		p, err := Open(Settings{Protocol: JMAP, JMAPURL: "https://jmap.example.test/.well-known/jmap"}, Credentials{Username: "u", Password: "p"}, Options{AllowPrivate: true, Transport: rt})
		if err != nil {
			t.Fatal(err)
		}
		defer p.Close()
		_, marked, err := Report(context.Background(), p, "m1", "junk")
		if err != nil || marked == refuses {
			t.Errorf("refuses %v: marked %v, %v", refuses, marked, err)
		}
		if first := sent[0]; first["keywords/$phishing"] != true || first["mailboxIds"].(map[string]any)["junk"] != true {
			t.Errorf("not one change: %v", first)
		}
		if refuses && (len(sent) != 2 || len(sent[1]) != 1 || sent[1]["mailboxIds"] == nil) || !refuses && len(sent) != 1 {
			t.Errorf("refuses %v: %v", refuses, sent)
		}
	}
}

func TestKeeps(t *testing.T) {
	for _, c := range []struct {
		flags []imap.Flag
		want  bool
	}{
		{nil, true},
		{[]imap.Flag{imap.FlagSeen, imap.FlagWildcard}, true},
		{[]imap.Flag{imap.FlagSeen, "$Phishing"}, true},
		{[]imap.Flag{imap.FlagSeen, imap.FlagFlagged}, false},
	} {
		if got := keeps(c.flags, PhishingKeyword); got != c.want {
			t.Errorf("%v: %v", c.flags, got)
		}
	}
}
