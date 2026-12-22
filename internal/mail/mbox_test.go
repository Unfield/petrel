package mail

import (
	"bytes"
	"io"
	"runtime"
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

// fill is an endless run of one byte, without line breaks.
type fill byte

func (f fill) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = byte(f)
	}
	return len(p), nil
}

// TestMboxHuge: a message without line breaks, far over the limit, is
// skipped as it's read (counted as failed) with bounded memory, and the
// file goes on with the next message.
func TestMboxHuge(t *testing.T) {
	huge := int64(300 << 20)
	file := io.MultiReader(
		strings.NewReader("From a@x.test Mon Dec 21 09:00:00 2026\nSubject: Huge\n\n"),
		io.LimitReader(fill('x'), huge),
		strings.NewReader("\nFrom b@x.test Mon Dec 21 09:00:00 2026\nSubject: After\n\nStill here\n"),
	)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	var got []string
	if err := SplitMbox(file, func(raw []byte) error {
		if raw == nil {
			got = append(got, "<too large>")
		} else {
			got = append(got, string(raw))
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	if len(got) != 2 || got[0] != "<too large>" || got[1] != "Subject: After\r\n\r\nStill here\r\n" {
		t.Fatalf("split: %.200q", got)
	}
	// One message's buffer (doubling up to the limit), not the whole line.
	if alloc := after.TotalAlloc - before.TotalAlloc; alloc > 3*MaxImportMessage {
		t.Errorf("allocated %d MiB for a %d MiB line", alloc>>20, huge>>20)
	}

	// An .eml without line breaks, over the limit: one failed message.
	got = nil
	_ = SplitMbox(io.LimitReader(fill('y'), MaxImportMessage+1), func(raw []byte) error { got = append(got, string(raw)); return nil })
	if len(got) != 1 || got[0] != "" {
		t.Fatalf("eml: %d messages", len(got))
	}

	// A CRLF split between two pieces stays one line end.
	long := strings.Repeat("a", 64<<10-1)
	got = nil
	_ = SplitMbox(strings.NewReader("Subject: Long\r\n\r\n"+long+"\r\nnext\r\n"), func(raw []byte) error { got = append(got, string(raw)); return nil })
	if len(got) != 1 || got[0] != "Subject: Long\r\n\r\n"+long+"\r\nnext\r\n" {
		t.Fatalf("split CRLF: %d messages, ends %q", len(got), got[0][len(got[0])-12:])
	}
}
