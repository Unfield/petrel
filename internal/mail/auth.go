package mail

import (
	"regexp"
	"strings"

	gomail "github.com/emersion/go-message/mail"
	"golang.org/x/net/publicsuffix"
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

// field is a header field as it stands in a message.
type field struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// fieldsOf lists a message's header fields, the topmost first.
func fieldsOf(h gomail.Header) []field {
	var out []field
	for f := h.Fields(); f.Next(); {
		out = append(out, field{f.Key(), f.Value()})
	}
	return out
}

// proven says whether the receiving server established that a message comes
// from the domain of its sender: DMARC passed, or DKIM or SPF did for that
// domain. Unlike Spoofed, which warns when something speaks against the
// sender, it needs something that speaks for them: enough to act on a
// message by itself.
//
// Anyone can write such a header into a message they send. Only one above
// every Received was surely added after the message arrived; servers that put
// theirs further down (Gmail does) can't be told from a sender who did.
func proven(fields []field, from []Address) bool {
	if len(from) != 1 {
		return false
	}
	at := strings.LastIndexByte(from[0].Email, '@')
	domain := strings.ToLower(from[0].Email[at+1:])
	if at < 0 || domain == "" {
		return false
	}
	auth, senders := "", 0
	received := false
	for _, f := range fields {
		switch strings.ToLower(f.Name) {
		case "received":
			received = true
		case "from":
			senders++
		case "authentication-results":
			if auth == "" && !received {
				auth = f.Value
			}
		}
	}
	if auth == "" || senders != 1 {
		return false
	}
	ok := false
	for _, res := range authResults(auth) {
		switch res.method {
		case "dmarc":
			if res.result == "fail" {
				return false
			}
			d, has := res.props["header.from"]
			ok = ok || res.result == "pass" && (!has || strings.EqualFold(d, domain))
		case "dkim":
			d := res.props["header.d"]
			if d == "" {
				d = res.props["header.i"]
			}
			ok = ok || res.result == "pass" && aligned(d, domain)
		case "spf":
			ok = ok || res.result == "pass" && aligned(res.props["smtp.mailfrom"], domain)
		}
	}
	return ok
}

// aligned says whether a checked domain, or the one of an address, belongs
// to the same organization as the sender's (RFC 7489, 3.1).
func aligned(d, domain string) bool {
	d = strings.ToLower(d[strings.LastIndexByte(d, '@')+1:])
	if d == "" {
		return false
	}
	if d == domain {
		return true
	}
	a, err := publicsuffix.EffectiveTLDPlusOne(d)
	if err != nil {
		return false
	}
	b, err := publicsuffix.EffectiveTLDPlusOne(domain)
	return err == nil && a == b
}

type authCheck struct {
	method, result string
	props          map[string]string
}

// authResults takes an Authentication-Results value apart. Comments are
// left out, and what is quoted can't pass for a result: senders choose parts
// of both. It is nil if the value isn't well-formed.
func authResults(v string) []authCheck {
	var b strings.Builder
	depth, quoted := 0, false
	for i := 0; i < len(v); i++ {
		c := v[i]
		switch {
		case c == '\\' && (quoted || depth > 0):
			i++
			if quoted {
				b.WriteByte('_')
			}
		case quoted:
			if c == '"' {
				quoted = false
			} else if strings.IndexByte("; =\t\r\n", c) >= 0 {
				b.WriteByte('_')
			} else {
				b.WriteByte(c)
			}
		case c == '(':
			depth++
			b.WriteByte(' ')
		case depth > 0:
			if c == ')' {
				depth--
			}
		case c == '"':
			quoted = true
		default:
			b.WriteByte(c)
		}
	}
	if depth != 0 || quoted {
		return nil
	}
	var out []authCheck
	for i, part := range strings.Split(b.String(), ";") {
		words := strings.Fields(aroundEquals.ReplaceAllString(part, "="))
		if i == 0 || len(words) == 0 { // the server's name
			continue
		}
		method, result, _ := strings.Cut(strings.ToLower(words[0]), "=")
		c := authCheck{method, result, map[string]string{}}
		for _, w := range words[1:] {
			k, val, _ := strings.Cut(w, "=")
			k = strings.ToLower(k)
			if _, twice := c.props[k]; twice {
				return nil
			}
			c.props[k] = val
		}
		out = append(out, c)
	}
	return out
}

var aroundEquals = regexp.MustCompile(`\s*=\s*`)
