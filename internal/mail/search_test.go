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

func TestSearchLabel(t *testing.T) {
	s := ParseSearch(`label:"Project X" report`, time.Now())
	if s.Label != "project-x" || len(s.Text) != 1 || s.Text[0] != "report" {
		t.Fatalf("got %+v", s)
	}
	var q Query
	s.Apply(&q)
	if q.Keyword != "project-x" {
		t.Fatalf("keyword %q", q.Keyword)
	}
	if !q.Matches(Summary{Keywords: []string{"project-x"}}) || q.Matches(Summary{Keywords: []string{"work"}}) {
		t.Fatal("Matches ignores the label")
	}
	if l := ParseSearch("l:Work", time.Now()).Label; l != "work" {
		t.Fatalf("l: gave %q", l)
	}
}

func TestSearchSize(t *testing.T) {
	now := time.Now()
	s := ParseSearch("larger:10M kleiner:1,5MB size:x invoice", now)
	if s.Larger != 10<<20 || s.Smaller != 3<<19 {
		t.Errorf("sizes: %d %d", s.Larger, s.Smaller)
	}
	if !slices.Equal(s.Text, []string{"size:x", "invoice"}) {
		t.Errorf("text: %q", s.Text)
	}
	if s := ParseSearch("größer:500K", now); s.Larger != 500<<10 {
		t.Errorf("german: %d", s.Larger)
	}
	q := Query{}
	ParseSearch("larger:2M", now).Apply(&q)
	if q.Larger != 2<<20 {
		t.Errorf("apply: %d", q.Larger)
	}
}

func TestSearchWithout(t *testing.T) {
	s := ParseSearch(`plan -draft -from:ada -betreff:"old news" -is:unread in:Gesendet - --x`, time.Now())
	if !slices.Equal(s.Not.Text, []string{"draft"}) || !slices.Equal(s.Not.From, []string{"ada"}) || !slices.Equal(s.Not.Subject, []string{"old news"}) {
		t.Errorf("without: %+v", s.Not)
	}
	if !s.Read || s.In != RoleSent || !slices.Equal(s.Text, []string{"plan", "-", "--x"}) {
		t.Errorf("rest: %+v", s)
	}
	var q Query
	ParseSearch("-from:ada -draft", time.Now()).Apply(&q)
	if q.Matches(Summary{From: []Address{{Email: "ada@x.test"}}}) || q.Matches(Summary{Subject: "A Draft"}) || !q.Matches(Summary{Subject: "Plan"}) {
		t.Error("Matches ignores what to leave out")
	}
}
