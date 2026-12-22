package mail

import (
	"bytes"
	"strings"
	"testing"
)

func TestMbox(t *testing.T) {
	a := "From: Lena <lena@x.test>\r\nSubject: One\r\nDate: Mon, 21 Dec 2026 10:00:00 +0100\r\n\r\nHi\r\nFrom here on, it's fine.\r\n"
	b := "From: Karen <karen@x.test>\r\nSubject: Two\r\n\r\n>From the start\r\n"
	var file bytes.Buffer
	if err := WriteMbox(&file, []byte(a)); err != nil {
		t.Fatal(err)
	}
	_ = WriteMbox(&file, []byte(b))
	if !strings.HasPrefix(file.String(), "From lena@x.test Mon Dec 21 09:00:00 2026\n") || !strings.Contains(file.String(), "\n>From here on") || !strings.Contains(file.String(), "\n>>From the start") {
		t.Fatalf("mbox:\n%s", file.String())
	}
	var got []string
	if err := SplitMbox(&file, func(raw []byte) error { got = append(got, string(raw)); return nil }); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != a || got[1] != b {
		t.Fatalf("split: %q", got)
	}
	// An .eml is one message.
	got = nil
	_ = SplitMbox(strings.NewReader("Subject: Solo\n\nBody\n"), func(raw []byte) error { got = append(got, string(raw)); return nil })
	if len(got) != 1 || got[0] != "Subject: Solo\r\n\r\nBody\r\n" {
		t.Fatalf("eml: %q", got)
	}
	if d := DateOf([]byte(a)); d.Year() != 2026 {
		t.Errorf("DateOf: %v", d)
	}
}
