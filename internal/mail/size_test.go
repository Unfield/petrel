package mail

import (
	"bytes"
	"testing"
)

// A message with a large file is built in a buffer of its size, not one
// that doubled until it fit.
func TestSizeOf(t *testing.T) {
	m := Outgoing{From: Address{Email: "sam@petrel.test"}, Subject: "Photos", HTML: "<p>Here</p>",
		Attachments: []File{{Name: "a.jpg", Type: "image/jpeg", Data: bytes.Repeat([]byte{0xff, 0xd8, 0x13}, 1<<20)}, {Name: "b.zip", Data: make([]byte, 1000)}}}
	raw, _, err := build(m, "petrel.test")
	if err != nil {
		t.Fatal(err)
	}
	if n := sizeOf(m); n < len(raw) || n > len(raw)+len(raw)/50 {
		t.Errorf("sizeOf %d, built %d", n, len(raw))
	}
}
