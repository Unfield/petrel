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
