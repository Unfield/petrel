package mail

import (
	"bytes"
	"strings"
	"testing"
)

// A message forwarded as an attachment goes as message/rfc822 in 8bit, as
// RFC 2046 wants, so mail programs show it as a message.
func TestForwardAsAttachment(t *testing.T) {
	orig := "From: Lena <lena@example.com>\r\nSubject: Wochenende in Hamburg?\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nHast du Lust? Grüße\r\n"
	raw, _, err := build(Outgoing{
		From: Address{Email: "sam@petrel.test"}, Subject: "Fwd: Wochenende in Hamburg?", Text: "see below",
		Attachments: []File{{Name: "Wochenende in Hamburg.eml", Type: "message/rfc822", Data: []byte(orig)}},
	}, "petrel.test")
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	i := strings.Index(s, "Content-Type: message/rfc822")
	if i < 0 {
		t.Fatalf("no message/rfc822 part:\n%s", s)
	}
	part := s[i:]
	head := s[strings.LastIndex(s[:i], "--"):i]
	if !strings.Contains(head, "Content-Transfer-Encoding: 8bit") {
		t.Fatalf("not 8bit:\n%s", head)
	}
	if !strings.Contains(part, "Hast du Lust? Grüße") {
		t.Fatalf("message not inside as it was:\n%s", part)
	}
	if got := attachmentEncoding("message/rfc822", []byte("Subject: x\r\n\r\nhi\r\n")); got != "7bit" {
		t.Fatalf("ascii message: %s", got)
	}
	if got := attachmentEncoding("message/rfc822", append([]byte("Subject: x\r\n\r\n"), bytes.Repeat([]byte("a"), 1200)...)); got != "base64" {
		t.Fatalf("long line: %s", got)
	}
	if got := attachmentEncoding("application/pdf", []byte("%PDF")); got != "base64" {
		t.Fatalf("pdf: %s", got)
	}
}
