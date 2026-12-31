package mail

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// A mail from a phone: text, a photo, and more text below it.
func TestTextAfterAPhoto(t *testing.T) {
	part := func(h, body string) string { return "--b\r\nContent-Type: " + h + "\r\n\r\n" + body + "\r\n" }
	read := func(parts ...string) *parsed {
		p, err := parse(strings.NewReader("Content-Type: multipart/mixed; boundary=b\r\n\r\n"+strings.Join(parts, "")+"--b--\r\n"), false)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	photo := part("image/jpeg; name=IMG_1.jpeg\r\nContent-Disposition: inline; filename=IMG_1.jpeg", "x")
	p := read(part("text/plain", "Above"), photo, part("text/plain", "Below"))
	if !strings.Contains(p.text, "Above") || !strings.Contains(p.text, "Below") || p.html != "" || len(p.attachments) != 1 {
		t.Fatalf("plain: %q %q %v", p.text, p.html, p.attachments)
	}
	p = read(part("text/html", "<p>Above</p>"), photo, part("text/html", "<p>Below</p>"), part("text/plain", "a < b\nlist"))
	if p.html != "<p>Above</p><p>Below</p><div>a &lt; b<br>list</div>" {
		t.Fatalf("html: %q", p.html)
	}
	// What the HTML says already isn't said twice, and AMP is no file.
	p = read("--b\r\nContent-Type: multipart/alternative; boundary=c\r\n\r\n--c\r\nContent-Type: text/plain\r\n\r\nHi\r\n--c\r\nContent-Type: text/x-amp-html\r\n\r\n<html amp4email>\r\n--c\r\nContent-Type: text/html\r\n\r\n<p>Hi</p>\r\n--c--\r\n")
	if p.html != "<p>Hi</p>" || len(p.attachments) != 0 {
		t.Fatalf("alternative: %q %v", p.html, p.attachments)
	}
}

// JMAP counts a photo between two texts as text: it is listed all the same.
func TestJMAPPhotoInText(t *testing.T) {
	var e jmapEmail
	err := json.Unmarshal([]byte(`{"id":"m","hasAttachment":false,
		"textBody":[{"partId":"1","type":"text/plain"},{"partId":"2","type":"image/jpeg","name":"IMG_1.jpeg","disposition":"inline"},{"partId":"3","type":"text/plain"}],
		"htmlBody":[{"partId":"1","type":"text/plain"},{"partId":"2","type":"image/jpeg","name":"IMG_1.jpeg","disposition":"inline"},{"partId":"3","type":"text/plain"}],
		"attachments":[{"partId":"4","type":"application/pdf","name":"Plan.pdf","disposition":"inline","cid":"plan@x"},{"partId":"5","type":"image/png","name":"logo.png","disposition":"inline","cid":"logo@x"},{"partId":"6","type":"text/x-amp-html"}]}`), &e)
	if err != nil {
		t.Fatal(err)
	}
	s := e.summary()
	if want := []string{"IMG_1.jpeg", "Plan.pdf"}; !slices.Equal(s.Files, want) || !s.HasAttachment {
		t.Fatalf("files %q, attachment %v", s.Files, s.HasAttachment)
	}
	if n := len(e.files()); n != 3 {
		t.Fatalf("%d files, want 3", n)
	}
}
