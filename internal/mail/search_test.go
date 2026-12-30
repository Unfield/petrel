package mail

import (
	"slices"
	"strconv"
	"strings"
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

func TestSearchEither(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.Local)
	mail := func(from, subject string) Summary {
		return Summary{From: []Address{{Email: from}}, Subject: subject, Date: now}
	}
	ada, bob, eve := mail("ada@x.test", "Plan"), mail("bob@x.test", "Plan B"), mail("eve@x.test", "Lunch")
	for q, want := range map[string][3]bool{
		"from:ada OR from:bob":                     {true, true, false},
		"from:(ada OR eve)":                        {true, false, true},
		"from:{ada bob} subject:b":                 {false, true, false},
		"plan from:ada | from:eve":                 {true, false, false},
		"{from:eve (from:bob subject:plan)}":       {false, true, true},
		"-(from:ada OR from:bob)":                  {false, false, true},
		"-(from:bob subject:plan)":                 {true, false, true},
		"from: ada":                                {true, false, false},
		"von: (ada ODER eve)":                      {true, false, true},
		"“Plan B”":                                 {false, true, false},
		"subject:„Plan B“":                         {false, true, false},
		"plan OR":                                  {true, true, false},
		"(plan":                                    {true, true, false},
		"from:(ada OR":                             {true, false, false},
		"(from:ada OR from:eve) (plan OR nothing)": {true, false, false},
		`"OR"`:                      {false, false, false},
		"on:2026-12-29 from:ada":    {true, false, false},
		"after:heute from:bob":      {false, true, false},
		"before:2026/12/9":          {false, false, false},
		"before:yesterday OR lunch": {false, false, true},
	} {
		var qu Query
		ParseSearch(q, now).Apply(&qu)
		if got := [3]bool{qu.meets(ada), qu.meets(bob), qu.meets(eve)}; got != want {
			t.Errorf("%s: %v, want %v (%+v)", q, got, want, qu)
		}
	}
	if s := ParseSearch("|", now); !slices.Equal(s.Text, []string{"|"}) {
		t.Errorf("a sign alone: %+v", s)
	}
	s := ParseSearch("smile :) foo(bar) a:b", now)
	if !slices.Equal(s.Text, []string{"smile", ":)", "foo(bar)", "a:b"}) {
		t.Errorf("signs in words: %q", s.Text)
	}
}

func TestSearchKinds(t *testing.T) {
	for search, want := range map[string]string{
		"has:pdf": "Plan.PDF", "has:image": "me.jpeg", "has:tabelle": "sums.csv", "has:document OR has:pdf": "Plan.PDF pdf.docx",
		"has:attachment -has:pdf": "me.jpeg sums.csv pdf.docx", "hasattachments:no": "-", "hasattachments:yes has:image": "me.jpeg", "has:video": "",
	} {
		var q Query
		ParseSearch(search, time.Now()).Apply(&q)
		var got []string
		for _, f := range []string{"Plan.PDF", "me.jpeg", "sums.csv", "pdf.docx", "-"} {
			s := Summary{Files: []string{f}, HasAttachment: true}
			if f == "-" {
				s = Summary{}
			}
			if q.meets(s) {
				got = append(got, f)
			}
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: %v, want %s", search, got, want)
		}
	}
	for _, name := range []string{"snoozed", "zurückgestellt"} {
		box := Mailbox{Name: "Snoozed"}
		if _, ok := ParseSearch("in:"+name, time.Now()).InBox(box); !ok {
			t.Errorf("in:%s doesn't find it", name)
		}
		if _, ok := ParseSearch("-in:"+name, time.Now()).InBox(box); ok {
			t.Errorf("-in:%s finds it", name)
		}
	}
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.Local)
	if s := ParseSearch("received:yesterday has:nothing", now); s.Since.Day() != 21 || s.Before.Day() != 22 || !slices.Equal(s.Text, []string{"has:nothing"}) {
		t.Errorf("%+v", s)
	}
}

func TestSearchOpposites(t *testing.T) {
	s := ParseSearch("-has:attachment -is:starred -label:work -cc:bob -filename:pdf -larger:1K filename:plan", time.Now())
	if !s.Unattached || !s.Unflagged || s.Smaller != 1025 || !slices.Equal(s.Not.Labels, []string{"work"}) || len(s.Text)+len(s.Not.Text) > 0 {
		t.Errorf("%+v", s)
	}
	var q Query
	s.Apply(&q)
	if !q.filesMatch(Summary{Files: []string{"Plan.docx"}}) || q.filesMatch(Summary{Files: []string{"Plan.pdf"}}) || q.filesMatch(Summary{}) {
		t.Error("names of files")
	}
}

func TestSearchMe(t *testing.T) {
	var q Query
	ParseSearch("from:me to:(mich OR lena@x.test) -cc:me", time.Now()).Apply(&q)
	got := q.Me("sam@x.test")
	if got.From[0] != "sam@x.test" || got.Any[0][0].To[0] != "sam@x.test" || got.Any[0][1].To[0] != "lena@x.test" || got.Not.Cc[0] != "sam@x.test" || q.From[0] != "me" {
		t.Errorf("%+v", got)
	}
	// With more than one address, any of them.
	got = q.Me("sam@x.test", "hi@x.test")
	for from, want := range map[string]bool{"sam@x.test": true, "hi@x.test": true, "eve@x.test": false} {
		m := Summary{From: []Address{{Email: from}}, To: []Address{{Email: "hi@x.test"}}}
		if got.meets(m) != want {
			t.Errorf("from %s: %v", from, !want)
		}
	}
}

func TestSearchFolders(t *testing.T) {
	boxes := []Mailbox{{ID: "I", Role: RoleInbox}, {ID: "S", Role: RoleSent}, {ID: "T", Role: RoleTrash}, {ID: "C", Name: "Clients", Path: "Work/Clients"}}
	for q, want := range map[string]string{
		"in:sent OR from:ada":            "I1 S0 C1",
		"in:trash OR from:ada":           "I1 S1 T0 C1",
		"(in:sent plan) OR (in:inbox x)": "I1 S1",
		"-in:sent plan":                  "I0 C0",
		"-(in:sent OR in:clients)":       "I0",
		"in:clients":                     "C0",
		`in:"work/clients" OR in:inbox`:  "I0 C0",
		"in:anywhere plan":               "I0 S0 T0 C0",
		"in:nowhere":                     "",
		"-in:sent OR plan":               "I0 S1 C0",
	} {
		s := ParseSearch(q, time.Now())
		if _, one := s.Role(); one {
			t.Errorf("%s: read as one folder", q)
		}
		var got []string
		for _, b := range boxes {
			if left, ok := s.InBox(b); ok {
				got = append(got, b.ID+strconv.Itoa(len(left.Any)))
			}
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: %v, want %s", q, got, want)
		}
	}
	if r, one := ParseSearch("in:sent (a OR b)", time.Now()).Role(); r != RoleSent || !one {
		t.Error("in:sent alone is that folder")
	}
}

// Keywords are ASCII, and the same as keywordOf in src/lib/mail/util.ts makes
// them (tests/list.spec.ts has both meet).
func TestLabelKeyword(t *testing.T) {
	for name, want := range map[string]string{
		"Project X": "project-x", "Büro": "buero", "Bu\u0308ro": "buero", " Größe/2 ": "groesse2", "Café": "caf_e9_", "☕": "_2615_", "Οδός": "_3bf__3b4__3cc__3c3_",
		"buero": "buero", "caf_e9_": "caf_e9_", "$Important": "important", "😀": "_1f600_",
	} {
		if got := LabelKeyword(name); got != want {
			t.Errorf("%q: %q, not %q", name, got, want)
		}
	}
	for name, want := range map[string]string{"$Important": "$Important", "$Büro": "buero", "Büro": "buero"} {
		if got := Keyword(name); got != want {
			t.Errorf("filter label %q: %q, not %q", name, got, want)
		}
	}
	if got := ServerKeyword("$forwarded") + " " + ServerKeyword("büro"); got != "$forwarded buero" {
		t.Error(got)
	}
}
