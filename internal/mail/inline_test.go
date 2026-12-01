package mail

import (
	"bytes"
	"strings"
	"testing"

	gomail "github.com/emersion/go-message/mail"
)

const pixel = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="

func TestInlineImagesBecomeRelatedParts(t *testing.T) {
	html := `<p>Hi</p><img src="data:image/png;base64,` + pixel + `" width="44"><img src='data:image/png;base64,` + pixel + `'><img src="https://example.com/a.png">`
	out, files := InlineImages(html, "sam@petrel.test")
	if len(files) != 1 {
		t.Fatalf("want one image for two uses of the same picture, got %d", len(files))
	}
	f := files[0]
	if f.Type != "image/png" || !strings.HasSuffix(f.CID, "@petrel.test") || len(f.Data) == 0 {
		t.Fatalf("bad file: %+v", f)
	}
	if strings.Contains(out, "data:") || strings.Count(out, "cid:"+f.CID) != 2 || !strings.Contains(out, `src="https://example.com/a.png"`) {
		t.Fatalf("html not rewritten as expected: %s", out)
	}

	m := Outgoing{From: Address{Email: "sam@petrel.test"}, To: []Address{{Email: "lena@example.com"}}, Subject: "Hi", HTML: out,
		Attachments: append([]File{{Name: "a.txt", Type: "text/plain", Data: []byte("hello")}}, files...)}
	raw, _, err := build(m, "petrel.test")
	if err != nil {
		t.Fatal(err)
	}
	r, err := gomail.CreateReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if ct, _, _ := r.Header.ContentType(); ct != "multipart/mixed" {
		t.Fatalf("top is %s", ct)
	}
	s := string(raw)
	for _, want := range []string{"multipart/related", "multipart/alternative", "Content-Id: <" + f.CID + ">", "Content-Disposition: inline", `filename=a.txt`, "Content-Disposition: attachment"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in\n%s", want, s)
		}
	}
	// Petrel reads its own message back: the image is inline, the file an attachment.
	p, err := parse(bytes.NewReader(raw), true)
	if err != nil {
		t.Fatal(err)
	}
	var inline, attached int
	for _, a := range p.attachments {
		if a.Inline {
			inline++
		} else {
			attached++
		}
	}
	if inline != 1 || attached != 1 {
		t.Errorf("want 1 inline and 1 attachment, got %d and %d: %+v", inline, attached, p.attachments)
	}
}

func TestBuildWithoutImagesStaysAlternative(t *testing.T) {
	raw, _, err := build(Outgoing{From: Address{Email: "sam@petrel.test"}, Subject: "x", HTML: "<p>x</p>"}, "petrel.test")
	if err != nil {
		t.Fatal(err)
	}
	r, err := gomail.CreateReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if ct, _, _ := r.Header.ContentType(); ct != "multipart/alternative" {
		t.Fatalf("top is %s", ct)
	}
}
