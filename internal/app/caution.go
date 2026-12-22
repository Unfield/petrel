package app

import (
	"context"
	"regexp"
	"strings"

	"petrel/internal/mail"
)

// CautionView warns about a sender, as Gmail's "Be careful with this
// message" and Outlook's first contact tip:
//
//   - impersonation: the name is one of the user's contacts, the address isn't
//   - nameEmail: the name holds another address than the one it came from
//   - lookalike: the domain looks like one the user writes to (kee1.run)
//   - first: the sender isn't known yet (Outlook's "You don't often get
//     email from")
type CautionView struct {
	Kind string `json:"kind"`
	// Known is the address the sender looks like, for the first three.
	Known string `json:"known,omitempty"`
}

// known contacts are saved ones and those the user wrote to or heard from
// a few times.
const knownSQL = `(saved = 1 OR uses >= 3)`

var nameAddress = regexp.MustCompile(`[\w.+-]+@[\w-]+(\.[\w-]+)+`)

// caution looks at a message's sender before it's remembered as a contact.
func (m *MailAccounts) caution(ctx context.Context, userID int64, msg *mail.Message, role string) *CautionView {
	if len(msg.From) == 0 || role == "sent" || role == "drafts" {
		return nil
	}
	from := msg.From[0]
	email := strings.ToLower(strings.TrimSpace(from.Email))
	at := strings.LastIndexByte(email, '@')
	if at < 1 {
		return nil
	}
	domain := email[at+1:]
	mine := map[string]bool{}
	var myDomains []string
	if ids, err := m.Identities(ctx, userID); err == nil {
		for _, i := range ids {
			e := strings.ToLower(i.Email)
			mine[e] = true
			if j := strings.LastIndexByte(e, '@'); j > 0 {
				myDomains = append(myDomains, e[j+1:])
			}
		}
	}
	if mine[email] {
		return nil
	}
	// An address in the name that isn't the sender's.
	if a := strings.ToLower(nameAddress.FindString(from.Name)); a != "" && a != email {
		return &CautionView{Kind: "nameEmail", Known: a}
	}
	var saved bool
	var uses int
	_ = m.db.QueryRowContext(ctx, `SELECT saved, uses FROM contacts WHERE user_id = ? AND email = ?`, userID, email).Scan(&saved, &uses)
	if saved || uses >= 3 {
		return nil
	}
	// The name of someone known, from an address they don't use.
	if name := strings.ToLower(strings.Join(strings.Fields(from.Name), " ")); len(name) >= 5 && strings.Contains(name, " ") {
		var other string
		if m.db.QueryRowContext(ctx, `SELECT email FROM contacts WHERE user_id = ? AND lower(name) = ? AND email <> ? AND `+knownSQL+` ORDER BY saved DESC, uses DESC LIMIT 1`, userID, name, email).Scan(&other) == nil {
			return &CautionView{Kind: "impersonation", Known: other}
		}
	}
	// A domain that looks like one the user knows.
	domains := map[string]bool{}
	for _, d := range myDomains {
		domains[d] = true
	}
	if rows, err := m.db.QueryContext(ctx, `SELECT DISTINCT lower(substr(email, instr(email, '@') + 1)) FROM contacts WHERE user_id = ? AND `+knownSQL+` LIMIT 2000`, userID); err == nil {
		for rows.Next() {
			var d string
			if rows.Scan(&d) == nil && d != "" {
				domains[d] = true
			}
		}
		rows.Close()
	}
	if !domains[domain] {
		for d := range domains {
			if Lookalike(domain, d) {
				return &CautionView{Kind: "lookalike", Known: d}
			}
		}
	}
	// Until they're known: opening one message a second time keeps it.
	if msg.Unsubscribe == nil {
		return &CautionView{Kind: "first"}
	}
	return nil
}

// skeleton folds the letters that look alike in a domain, so that
// paypa1.com, rnicrosoft.com and paypal.com come out the same.
var skeleton = strings.NewReplacer("rn", "m", "vv", "w", "0", "o", "1", "l", "i", "l", "5", "s", "-", "", "_", "")

// Lookalike reports whether domain d looks like known without being it: the
// same once lookalike letters are folded, or one letter apart in a name of
// six or more. Punycode (xn--) next to a known name counts too.
func Lookalike(d, known string) bool {
	if d == known || strings.HasSuffix(d, "."+known) || strings.HasSuffix(known, "."+d) {
		return false
	}
	name := func(s string) (string, string) {
		i := strings.IndexByte(s, '.')
		if i < 0 {
			return s, ""
		}
		return s[:i], s[i:]
	}
	dn, dt := name(d)
	kn, kt := name(known)
	if len(kn) < 4 {
		return false
	}
	if strings.HasPrefix(dn, "xn--") {
		return dt == kt
	}
	if dn != kn && skeleton.Replace(dn) == skeleton.Replace(kn) {
		return true
	}
	if dt == kt && len(kn) >= 6 && editDistance1(dn, kn) {
		return true
	}
	// The same name under another ending: keel.run and keel-run.com aren't,
	// but paypal.com and paypal.co are.
	return dn == kn && dt != kt && strings.HasPrefix(kt, dt)
}

// editDistance1 reports whether a and b are exactly one edit apart.
func editDistance1(a, b string) bool {
	if a == b {
		return false
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(b)-len(a) > 1 {
		return false
	}
	i := 0
	for i < len(a) && a[i] == b[i] {
		i++
	}
	if len(a) == len(b) {
		return a[i+1:] == b[i+1:] || (i+1 < len(a) && a[i] == b[i+1] && a[i+1] == b[i] && a[i+2:] == b[i+2:])
	}
	return a[i:] == b[i+1:]
}
