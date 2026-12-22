package mail

import (
	"strings"
	"testing"
)

func TestImportantOf(t *testing.T) {
	for _, c := range []struct {
		imp, xp, p string
		want       bool
	}{
		{"high", "", "", true},
		{"High", "", "", true},
		{"normal", "3 (Normal)", "", false},
		{"", "1 (Highest)", "", true},
		{"", "2", "", true},
		{"", "5 (Lowest)", "", false},
		{"", "", "urgent", true},
		{"", "", "", false},
	} {
		if got := importantOf(c.imp, c.xp, c.p); got != c.want {
			t.Errorf("importantOf(%q, %q, %q) = %v", c.imp, c.xp, c.p, got)
		}
	}
	raw, _, err := build(Outgoing{From: Address{Email: "a@x.test"}, To: []Address{{Email: "b@x.test"}}, Subject: "s", Text: "t", Headers: ImportantHeaders}, "x.test")
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"Importance: high", "X-Priority: 1 (Highest)"} {
		if !strings.Contains(string(raw), h) {
			t.Errorf("sent message lacks %q", h)
		}
	}
}

func TestReceiptOf(t *testing.T) {
	for in, want := range map[string]string{
		"Lena Fischer <lena@x.test>": "lena@x.test",
		"<a@x.test>, <b@x.test>":     "a@x.test",
		"":                           "",
		"not an address":             "",
	} {
		if got := receiptOf(in); got != want {
			t.Errorf("receiptOf(%q) = %q, want %q", in, got, want)
		}
	}
}
