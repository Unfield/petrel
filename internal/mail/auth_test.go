package mail

import "testing"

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
