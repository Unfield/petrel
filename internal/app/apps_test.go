package app

import "testing"

func TestParseApps(t *testing.T) {
	got := ParseApps(" Office=https://office.keel.run , keel.run=https://app.keel.run,bad=javascript:alert(1),=https://x.example,noeq")
	if len(got) != 2 || got[0] != (AppLink{Name: "Office", URL: "https://office.keel.run"}) || got[1].Name != "keel.run" {
		t.Fatalf("%+v", got)
	}
	if ParseApps("") != nil {
		t.Fatal("empty")
	}
}

// TestAppsWithIcons: symbols after a bar, Petrel's own place as a pair with
// no URL, unknown symbols generic; without a place Petrel comes first, and
// without other apps there's no switcher.
func TestAppsWithIcons(t *testing.T) {
	got := ParseApps("Dashboard|chart=https://app.keel.run, Office|file=https://office.keel.run,Mail=,Kalender|calendar=https://mail.keel.run/?view=calendar,Chat|rocket=https://chat.keel.run,Again=")
	want := []AppLink{
		{Name: "Dashboard", URL: "https://app.keel.run", Icon: "chart"},
		{Name: "Office", URL: "https://office.keel.run", Icon: "file"},
		{Name: "Mail", Self: true},
		{Name: "Kalender", URL: "https://mail.keel.run/?view=calendar", Icon: "calendar"},
		{Name: "Chat", URL: "https://chat.keel.run"},
	}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%d: %+v, want %+v", i, got[i], want[i])
		}
	}
	if s := Switcher(got); len(s) != 5 || !s[2].Self {
		t.Fatalf("own place kept: %+v", s)
	}
	s := Switcher(ParseApps("Office=https://office.keel.run"))
	if len(s) != 2 || !s[0].Self || s[0].Icon != "mail" || s[1].Name != "Office" {
		t.Fatalf("today's order: %+v", s)
	}
	if Switcher(ParseApps("Mail=")) != nil || Switcher(nil) != nil {
		t.Fatal("no other apps: no switcher")
	}
	// The file picker is never Petrel itself.
	if f := ParseFiles("Mail=,keel Office|file=https://office.keel.run/pick"); f == nil || f.Name != "keel Office" || f.Icon != "" {
		t.Fatalf("picker: %+v", f)
	}
}

func TestName(t *testing.T) {
	if n := nameFromEnv(); n != "Petrel" {
		t.Fatalf("default %q", n)
	}
	t.Setenv("PETREL_NAME", " Mail ")
	if n := nameFromEnv(); n != "Mail" {
		t.Fatalf("set %q", n)
	}
}

// TestFilesInvoices: the invoice button is only on when the operator says
// so, and only with a file picker.
func TestFilesInvoices(t *testing.T) {
	t.Setenv("PETREL_FILES", "keel Office=https://office.example/picker")
	if f := filesFromEnv(); f == nil || f.Invoices {
		t.Fatalf("default: %+v", f)
	}
	t.Setenv("PETREL_FILES_INVOICES", "true")
	if f := filesFromEnv(); f == nil || !f.Invoices || f.Name != "keel Office" {
		t.Fatalf("on: %+v", f)
	}
	t.Setenv("PETREL_FILES", "")
	if f := filesFromEnv(); f != nil {
		t.Fatalf("no picker: %+v", f)
	}
}
