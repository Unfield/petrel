package app

import (
	"testing"

	"petrel/internal/mail"
)

func TestSeparately(t *testing.T) {
	m := mail.Outgoing{
		From:    mail.Address{Email: "me@x.test"},
		To:      []mail.Address{{Name: "Lena Fischer", Email: "lena@x.test"}, {Name: "Taylor, Karen", Email: "karen@x.test"}, {Email: "bob@x.test"}},
		Cc:      []mail.Address{{Email: "cc@x.test"}},
		Subject: "Hi @firstname",
		Text:    "Hallo @Vorname @nachname, write to info@name.de or @email. Not @email.com.",
		HTML:    "<p>Dear @fullname</p>",
	}
	out := Separately(m)
	if len(out) != 3 {
		t.Fatalf("got %d copies", len(out))
	}
	if out[0].Subject != "Hi Lena" || out[0].Text != "Hallo Lena Fischer, write to info@name.de or lena@x.test. Not @email.com." {
		t.Errorf("lena: %q / %q", out[0].Subject, out[0].Text)
	}
	if out[1].Subject != "Hi Karen" || out[1].HTML != "<p>Dear Taylor, Karen</p>" {
		t.Errorf("karen: %q / %q", out[1].Subject, out[1].HTML)
	}
	if out[2].Subject != "Hi " || len(out[2].To) != 1 || out[2].Cc != nil {
		t.Errorf("bob: %+v", out[2])
	}
	if !HasPlaceholders(m.Text) || HasPlaceholders("mail info@name.de") {
		t.Error("HasPlaceholders")
	}
	if got := merge("x @fullname", mail.Address{Name: "<b>"}, true); got != "x &lt;b&gt;" {
		t.Errorf("escape: %q", got)
	}
}
