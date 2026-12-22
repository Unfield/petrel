package mail

import (
	"strings"
	"testing"
)

func TestVote(t *testing.T) {
	c := ParseVote(" Ja; Nein ;; Vielleicht")
	if len(c) != 3 || c[1] != "Nein" {
		t.Fatalf("ParseVote: %q", c)
	}
	if ParseVote("Ja") != nil {
		t.Error("one choice is no vote")
	}
	for reply, want := range map[string]string{
		"Ja: Grillen am Samstag?":             "Ja",
		"AW: nein:  grillen am samstag?":      "Nein",
		"Re: Vielleicht: Grillen am Samstag?": "Vielleicht",
		"Re: Grillen am Samstag?":             "",
		"Ja: Grillen am Sonntag?":             "",
	} {
		if got := VoteOf(reply, "Grillen am Samstag?", c); got != want {
			t.Errorf("VoteOf(%q) = %q, want %q", reply, got, want)
		}
	}
	h, txt := VoteLinks("Abstimmen:", "", "me@x.test", "Grillen am Samstag?", c)
	if !strings.Contains(h, "mailto:me@x.test?subject=Ja:%20Grillen%20am%20Samstag%3F") || !strings.Contains(txt, "Nein: Grillen am Samstag?") {
		t.Errorf("VoteLinks: %s / %s", h, txt)
	}
	if got := StripVoteLinks("<p>Hi</p>" + h + "<p>Bye</p>"); got != "<p>Hi</p><p>Bye</p>" {
		t.Errorf("StripVoteLinks: %q", got)
	}
}
