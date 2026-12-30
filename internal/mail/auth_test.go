package mail

import (
	"strings"
	"testing"
)

func TestSpoofed(t *testing.T) {
	for auth, want := range map[string]bool{
		"": false,
		"mx.test; spf=pass smtp.mailfrom=a.test; dkim=pass header.d=a.test; dmarc=pass": false,
		"mx.test; spf=pass; dkim=pass; dmarc=fail (p=reject) header.from=a.test":        true,
		"mx.test; SPF=Fail smtp.mailfrom=a.test":                                        true,
		"mx.test; spf=fail; dkim=pass header.d=a.test":                                  false,
		"mx.test; spf=softfail; dkim=none":                                              false,
		"mx.test; dmarc=none; spf=none":                                                 false,
		"mx.test; arc=pass; dkim=fail; spf=fail":                                        true,
	} {
		if got := Spoofed(auth); got != want {
			t.Errorf("Spoofed(%q) = %v, want %v", auth, got, want)
		}
	}
}

func TestProven(t *testing.T) {
	from := []Address{{Email: "mia@mail.a.test"}}
	fields := func(auth string) []field {
		return []field{{"X-Spam", "0"}, {"Authentication-Results", auth}, {"Received", "by mx.test"}, {"From", "mia@mail.a.test"}}
	}
	for auth, want := range map[string]bool{
		"":              false,
		"mx.test; none": false,
		"mx.test; dmarc=none; spf=softfail smtp.mailfrom=a.test; dkim=none":       false,
		"mx.test; dkim=pass header.d=evil.test; spf=pass smtp.mailfrom=evil.test": false,
		"mx.test; dmarc=pass (p=reject dis=none) header.from=mail.a.test":         true,
		"mx.test; dmarc=pass":                                                                         true,
		"mx.test; dmarc=pass header.from=evil.test":                                                   false,
		"mx.test; dmarc=bestguesspass header.from=mail.a.test":                                        false,
		"mx.test;\r\n\tdkim=pass header.d=a.test;\r\n\tdmarc=none":                                    true,
		"mx.test; DKIM = Pass header.i=@A.test":                                                       true,
		"mx.test; dkim=pass header.d=a.test; dmarc=fail header.from=mail.a.test":                      false,
		"mx.test; dkim=pass header.d=evil.test; dkim=pass header.d=mail.a.test":                       true,
		"mx.test; dkim=fail header.d=a.test; spf=pass smtp.mailfrom=bounce@a.test":                    true,
		"mx.test; spf=pass smtp.helo=a.test":                                                          false,
		"mx.test; dkim=pass header.d=test":                                                            false,
		"mx.test; dkim=pass header.d=nota.test":                                                       false,
		`mx.test; spf=pass smtp.mailfrom="x; dmarc=pass y"@evil.test`:                                 false,
		"mx.test; spf=none (says dkim=pass; dmarc=pass header.from=mail.a.test) smtp.mailfrom=e.test": false,
		"mx.test; spf=none (open; dmarc=pass":                                                         false,
		"mx.test; spf=pass smtp.mailfrom=evil.test smtp.mailfrom=a.test":                              false,
		"dmarc=pass": false,
	} {
		if got := proven(fields(auth), from); got != want {
			t.Errorf("proven(%q) = %v, want %v", auth, got, want)
		}
	}
	good := field{"Authentication-Results", "mx.test; dmarc=pass header.from=mail.a.test"}
	rec, sender := field{"Received", "by mx.test"}, field{"From", "mia@mail.a.test"}
	for name, f := range map[string][]field{
		"sent along by the sender": {rec, good, sender},
		"two senders":              {good, rec, sender, sender},
		"below another":            {{"Authentication-Results", "mx.test; none"}, good, rec, sender},
	} {
		if proven(f, from) {
			t.Error("proven though", name)
		}
	}
	if proven([]field{good, rec, sender}, nil) || proven([]field{good, rec, sender}, []Address{{Email: "mia"}}) {
		t.Error("proven without a sender")
	}
	// As it is read from a message, topmost first.
	pr, err := parse(strings.NewReader("Authentication-Results: mx.test;\r\n dmarc=pass header.from=mail.a.test\r\nReceived: by mx.test\r\nFrom: mia@mail.a.test\r\n\r\nHi"), false)
	if err != nil || !proven(fieldsOf(pr.header), addresses(pr.header, "From")) {
		t.Error("not proven from a message", err)
	}
	pr, _ = parse(strings.NewReader("Received: by mx.test\r\nAuthentication-Results: mx.test; dmarc=pass\r\nFrom: mia@mail.a.test\r\n\r\nHi"), false)
	if proven(fieldsOf(pr.header), addresses(pr.header, "From")) {
		t.Error("proven below Received")
	}
}
