package mail

import (
	"slices"
	"testing"
	"time"
)

func TestParseSearch(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.Local)
	s := ParseSearch(`from:ada an:bob@x.test betreff:"Q3 plan" has:attachment is:unread invoice "exact words" re: foo:bar newer_than:7d before:2026-12-20`, now)
	if !slices.Equal(s.From, []string{"ada"}) || !slices.Equal(s.To, []string{"bob@x.test"}) || !slices.Equal(s.Subject, []string{"Q3 plan"}) {
		t.Errorf("fields: %+v", s)
	}
	if !s.Attached || !s.Unread || s.Flagged {
		t.Errorf("flags: %+v", s)
	}
	if !slices.Equal(s.Text, []string{"invoice", "exact words", "re:", "foo:bar"}) {
		t.Errorf("text: %q", s.Text)
	}
	if !s.Since.Equal(now.AddDate(0, 0, -7)) || !s.Before.Equal(time.Date(2026, 12, 20, 0, 0, 0, 0, time.Local)) {
		t.Errorf("dates: %v %v", s.Since, s.Before)
	}
	if s := ParseSearch("is:markiert vor:1.12.2026 older_than:2x", now); !s.Flagged || s.Before.Day() != 1 || !slices.Equal(s.Text, []string{"older_than:2x"}) {
		t.Errorf("german: %+v", s)
	}

	q := Query{}
	ParseSearch("from:ada subject:plan to:carol", now).Apply(&q)
	msg := Summary{From: []Address{{Name: "Ada L", Email: "ada@x.test"}}, Cc: []Address{{Email: "carol@x.test"}}, Subject: "The Plan", Date: now}
	if !q.Matches(msg) {
		t.Error("should match")
	}
	msg.Subject = "Other"
	if q.Matches(msg) {
		t.Error("subject shouldn't match")
	}
}
