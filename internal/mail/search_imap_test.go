package mail

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
)

// The server understands what a search becomes.
func TestSearchOnServer(t *testing.T) {
	s, c, u := testServer(t)
	add := func(from, cc, subject, body, file string, flags ...imap.Flag) {
		raw := "From: " + from + "\r\nTo: ada@example.test\r\nCc: " + cc + "\r\nSubject: " + subject + "\r\nMIME-Version: 1.0\r\n"
		if file == "" {
			raw += "Content-Type: text/plain\r\n\r\n" + body + "\r\n"
		} else {
			raw += "Content-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nContent-Type: text/plain\r\n\r\n" + body + "\r\n--b\r\nContent-Type: application/pdf; name=\"" + file + "\"\r\nContent-Disposition: attachment; filename=\"" + file + "\"\r\n\r\nx\r\n--b--\r\n"
		}
		if _, err := u.Append("INBOX", strings.NewReader(raw), &imap.AppendOptions{Flags: flags, Time: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	add("bob@x.test", "eve@x.test", "A", "the plan", "Plan.pdf", imap.FlagFlagged)
	add("eve@x.test", "", "B", "lunch", "")
	add("tom@x.test", "", "C", "the plan and lunch", "Menu.pdf", "work")
	p, err := Open(s, c, Options{AllowPrivate: true})
	if err != nil {
		t.Fatal(err)
	}
	inbox := ""
	boxes, err := p.Mailboxes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range boxes {
		if b.Role == RoleInbox {
			inbox = b.ID
		}
	}
	for search, want := range map[string]string{
		"from:(bob OR eve)":                  "AB",
		"from:bob OR lunch":                  "ABC",
		"plan {from:tom from:eve}":           "C",
		"-(from:bob OR from:eve)":            "C",
		"-has:attachment":                    "B",
		"has:attachment OR from:eve":         "ABC",
		"-has:attachment OR is:starred":      "AB",
		"-is:starred":                        "BC",
		"-label:work":                        "AB",
		"cc:eve":                             "A",
		"-cc:eve":                            "BC",
		"filename:plan":                      "A",
		"filename:.pdf -filename:menu":       "A",
		"has:pdf":                            "AC",
		"has:pdf from:tom":                   "C",
		"has:image":                          "",
		"has:pdf OR from:eve":                "ABC",
		"on:today subject:b":                 "B",
		"(from:bob plan) OR (from:eve plan)": "A",
	} {
		q := Query{MailboxID: inbox, Limit: 10}
		ParseSearch(search, time.Now()).Apply(&q)
		page, err := p.Query(context.Background(), q)
		if err != nil {
			t.Errorf("%s: %v", search, err)
			continue
		}
		var got []string
		for _, m := range page.Messages {
			got = append(got, m.Subject)
		}
		slices.Sort(got)
		if strings.Join(got, "") != want {
			t.Errorf("%s: %v, want %s", search, got, want)
		}
	}
}

func TestSearchJMAP(t *testing.T) {
	for search, want := range map[string]string{
		"from:(ada OR bob)":              `[{"conditions":[{"conditions":[{"from":"ada"}],"operator":"AND"},{"conditions":[{"from":"bob"}],"operator":"AND"}],"operator":"OR"}]`,
		"-label:work cc:bob -is:starred": `[{"conditions":[{"hasKeyword":"work"}],"operator":"NOT"},{"cc":"bob"},{"notKeyword":"$flagged"}]`,
		"-has:attachment":                `[{"hasAttachment":false}]`,
		"filename:pdf":                   `[{"hasAttachment":true}]`,
	} {
		var q Query
		ParseSearch(search, time.Now()).Apply(&q)
		got, _ := json.Marshal(jmapConditions(q))
		if string(got) != want {
			t.Errorf("%s: %s", search, got)
		}
	}
}
