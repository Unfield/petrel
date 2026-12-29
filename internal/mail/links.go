package mail

import (
	"regexp"
	"strings"
)

var (
	reHref = regexp.MustCompile(`(?i)(<a\b[^>]*?\shref=")(https?://[^"]*)"`)
	// What advertisers and newsletter services add to a link to tell who
	// followed it, and from where. No page needs these to open.
	reCounting = regexp.MustCompile(`(?i)^(?:utm_[a-z_]+|fbclid|gclid|dclid|gbraid|wbraid|msclkid|yclid|twclid|ttclid|igshid|li_fat_id|mc_cid|mc_eid|_hsenc|_hsmi|__hs[a-z]{2,3}|vero_id|vero_conv|oly_anon_id|oly_enc_id|ml_subscriber|ml_subscriber_hash|_openstat|wickedid)$`)
	// Links left as they are: the ones that need to know who follows them,
	// and those whose signature covers the whole address.
	reNeedsAll = regexp.MustCompile(`(?i)unsub|opt-?out|abmeld|abbestell|preferenc|[?&;](?:sig|signature|hmac|x-amz-signature|x-goog-signature)=`)
)

// cleanLinks takes the parameters that only count from the links of a body.
func cleanLinks(s string) string {
	return reHref.ReplaceAllStringFunc(s, func(tag string) string {
		m := reHref.FindStringSubmatch(tag)
		return m[1] + cleanURL(m[2]) + `"`
	})
}

// cleanURL does so for one address, written as in HTML. Everything else in
// it stays exactly as it was.
func cleanURL(u string) string {
	at := strings.IndexByte(u, '?')
	if at < 0 || reNeedsAll.MatchString(u) {
		return u
	}
	base, query, hash := u[:at], u[at+1:], ""
	if i := fragmentAt(query); i >= 0 {
		query, hash = query[:i], query[i:]
	}
	sep := "&"
	if strings.Contains(query, "&amp;") {
		sep = "&amp;"
	}
	var keep []string
	all := strings.Split(query, sep)
	for _, p := range all {
		name, _, _ := strings.Cut(p, "=")
		if !reCounting.MatchString(name) {
			keep = append(keep, p)
		}
	}
	if len(keep) == len(all) {
		return u
	}
	if len(keep) == 0 {
		return base + hash
	}
	return base + "?" + strings.Join(keep, sep) + hash
}

// fragmentAt is where an address's fragment begins; the # of an HTML
// entity such as &#39; isn't one.
func fragmentAt(s string) int {
	for i := range len(s) {
		if s[i] == '#' && (i == 0 || s[i-1] != '&') {
			return i
		}
	}
	return -1
}
