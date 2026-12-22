package mail

import (
	"regexp"
	"strings"
)

var authResult = regexp.MustCompile(`(?i)\b(spf|dkim|dmarc)\s*=\s*([a-z]+)`)

// Spoofed reads the receiving server's Authentication-Results (RFC 8601;
// the topmost header, as one further down may come from anyone) and says
// whether the sender may be forged: DMARC failed, or SPF failed outright
// and no DKIM signature passed. Softfail, none and temperror stay quiet,
// so forwarded and mailing-list mail isn't flagged.
func Spoofed(auth string) bool {
	if auth == "" {
		return false
	}
	var spfFail, dkimPass bool
	for _, m := range authResult.FindAllStringSubmatch(auth, -1) {
		v := strings.ToLower(m[2])
		switch strings.ToLower(m[1]) {
		case "dmarc":
			if v == "fail" {
				return true
			}
		case "spf":
			spfFail = spfFail || v == "fail"
		case "dkim":
			dkimPass = dkimPass || v == "pass"
		}
	}
	return spfFail && !dkimPass
}
