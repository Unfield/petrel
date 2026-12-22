package app

import "testing"

func TestLookalike(t *testing.T) {
	for _, c := range []struct {
		d, known string
		want     bool
	}{
		{"paypa1.com", "paypal.com", true},
		{"rnicrosoft.com", "microsoft.com", true},
		{"kee1.run", "keel.run", true},
		{"keell.run", "keel.run", false}, // short names: one letter is too common
		{"examp1e.org", "example.org", true},
		{"exmaple.org", "example.org", true},
		{"exampel.org", "example.org", true},
		{"examples.org", "example.org", true},
		{"example.org", "example.org", false},
		{"mail.example.org", "example.org", false},
		{"paypal.co", "paypal.com", true},
		{"xn--pypal-4ve.com", "paypal.com", true},
		{"gmail.com", "gmx.com", false},
		{"web.de", "gmx.de", false},
		{"apple.com", "google.com", false},
		{"google.de", "google.com", false},
	} {
		if got := Lookalike(c.d, c.known); got != c.want {
			t.Errorf("Lookalike(%q, %q) = %v", c.d, c.known, got)
		}
	}
}
