package mail

import (
	"bytes"
	"strings"
	"testing"
)

func TestReactionRoundTrip(t *testing.T) {
	m := Outgoing{From: Address{Email: "a@x.test"}, To: []Address{{Email: "b@x.test"}}, Subject: "Re: s", Text: "A reacted with 👍", HTML: "<p>A reacted with 👍</p>", InReplyTo: "<1@x.test>", Reaction: "👍"}
	raw, _, err := build(m, "x.test")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), ReactionType) {
		t.Fatalf("no reaction part:\n%s", raw)
	}
	p, err := parse(bytes.NewReader(raw), false)
	if err != nil {
		t.Fatal(err)
	}
	if p.reaction != "👍" || len(p.attachments) != 0 || !strings.Contains(p.text, "reacted") {
		t.Fatalf("reaction %q, attachments %v, text %q", p.reaction, p.attachments, p.text)
	}
}

func TestReactionOnlyEmoji(t *testing.T) {
	for s, want := range map[string]string{"👍": "👍", "❤️": "❤️", "👍🏽": "👍🏽", "👨‍👩‍👧": "👨‍👩‍👧", "ok": "", "1": "", "👍 x": "", "": "", "<b>": ""} {
		if got := Reaction(s); got != want {
			t.Errorf("Reaction(%q) = %q, want %q", s, got, want)
		}
	}
}
