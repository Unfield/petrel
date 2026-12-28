package mail

import (
	"bufio"
	"strings"
	"testing"
)

// A server's broken answer is an error, not a crash.
func TestSieveStrings(t *testing.T) {
	for in, want := range map[string]string{`"a\"b" ACTIVE`: `a"b`, "{3}\r\nabc\r\n": "abc", "{3": "", "{x}": "", `"open`: ""} {
		line, rest, _ := strings.Cut(in, "\r\n")
		sc := &sieveConn{r: bufio.NewReader(strings.NewReader(rest))}
		got, _, err := sc.str(line)
		if got != want || (want == "") != (err != nil) {
			t.Errorf("%q: %q, %v", in, got, err)
		}
	}
}
