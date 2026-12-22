package mail

import (
	"html"
	"net/url"
	"regexp"
	"strings"
)

// VoteHeader carries the choices of a message that asks its recipients to
// vote, as Outlook's voting buttons: "Yes; No; Maybe". A vote is a reply
// whose subject is the choice, a colon and the message's subject, so mail
// programs without buttons vote with the links in the text.
const VoteHeader = "X-Petrel-Vote"

// MaxVote is how many choices a message may offer.
const MaxVote = 6

// ParseVote reads a VoteHeader.
func ParseVote(h string) []string {
	var out []string
	for _, c := range strings.Split(h, ";") {
		if c = strings.TrimSpace(c); c != "" && len(c) <= 60 && len(out) < MaxVote {
			out = append(out, c)
		}
	}
	if len(out) < 2 {
		return nil
	}
	return out
}

// VoteSubject is the subject of a reply that votes for choice.
func VoteSubject(choice, subject string) string {
	return choice + ": " + strings.TrimSpace(subject)
}

var replyPrefix = regexp.MustCompile(`(?i)^\s*((re|aw|antw|sv|vs|wg|fw|fwd)\s*(\[\d+\])?\s*:\s*)+`)

// VoteOf is the choice a reply's subject votes for, or "".
func VoteOf(reply, subject string, choices []string) string {
	reply = strings.TrimSpace(replyPrefix.ReplaceAllString(reply, ""))
	subject = strings.TrimSpace(replyPrefix.ReplaceAllString(subject, ""))
	for _, c := range choices {
		head := c + ":"
		if len(reply) > len(head) && strings.EqualFold(reply[:len(head)], head) && strings.EqualFold(strings.TrimSpace(reply[len(head):]), subject) {
			return c
		}
	}
	return ""
}

// voteBlock marks the links VoteLinks adds, so Petrel can show its own
// buttons instead.
var voteBlock = regexp.MustCompile(`(?s)<!--petrel-vote-->.*?<!--/petrel-vote-->`)

// StripVoteLinks takes out the links VoteLinks put in a message.
func StripVoteLinks(h string) string { return voteBlock.ReplaceAllString(h, "") }

// VoteLinks is the HTML and text that let any mail program vote: a link
// for each choice that starts the reply which votes for it.
func VoteLinks(label, hint, to, subject string, choices []string) (htm, text string) {
	var b, t strings.Builder
	b.WriteString(`<!--petrel-vote--><div style="margin:20px 0 0;padding:12px 0 0;border-top:1px solid #d0d5dd;font-family:sans-serif;font-size:14px;color:#475467">`)
	b.WriteString(html.EscapeString(label))
	t.WriteString("\n\n" + label + " " + hint + "\n")
	for _, c := range choices {
		u := "mailto:" + to + "?subject=" + url.PathEscape(VoteSubject(c, subject)) + "&body=" + url.QueryEscape(c)
		b.WriteString(` <a href="` + html.EscapeString(u) + `" style="display:inline-block;margin:6px 6px 0 0;padding:6px 16px;border:1px solid #2563eb;border-radius:16px;color:#2563eb;text-decoration:none;font-weight:600">` + html.EscapeString(c) + `</a>`)
		t.WriteString("  " + VoteSubject(c, subject) + "\n")
	}
	b.WriteString(`</div><!--/petrel-vote-->`)
	return b.String(), t.String()
}
