package app

import "testing"

func TestParseApps(t *testing.T) {
	got := ParseApps(" Office=https://office.keel.run , keel.run=https://app.keel.run,bad=javascript:alert(1),=https://x.example,noeq")
	if len(got) != 2 || got[0] != (AppLink{"Office", "https://office.keel.run"}) || got[1].Name != "keel.run" {
		t.Fatalf("%+v", got)
	}
	if ParseApps("") != nil {
		t.Fatal("empty")
	}
}
