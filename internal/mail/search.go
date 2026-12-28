package mail

import (
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Search is a search box's text read the way Gmail reads it: words to find
// anywhere, and operators such as from:ada, to:bob, subject:"Q3 plan",
// has:attachment, is:unread, is:starred, before:2026-12-01, after:…,
// newer_than:7d, older_than:1m, larger:10M and smaller:500K. German names work too (von:, an:,
// betreff:, is:ungelesen, has:anhang, größer: …). Quotes keep a phrase together,
// a minus leaves out (-word, -from:ada), in:sent looks in one folder.
type Search struct {
	Text     []string // words and phrases to find anywhere
	From     []string
	To       []string
	Subject  []string
	Unread   bool
	Flagged  bool
	Attached bool
	Since    time.Time // after this
	Before   time.Time // before this
	Label    string    // a label's keyword, as the web app makes it
	Category string    // category:newsletters and the like
	Larger   int64     // bytes the message is bigger than, larger:10M
	Smaller  int64     // bytes it is smaller than
	Read     bool
	Not      Without // -word, -from:ada
	In       string  // a folder's role, in:sent
}

// searchSize reads 10M, 500K, 2MB, 1G or plain bytes, as Gmail's larger:.
func searchSize(s string) (int64, bool) {
	s = strings.ToUpper(strings.TrimSuffix(strings.ToUpper(s), "B"))
	mult := int64(1)
	switch {
	case strings.HasSuffix(s, "K"):
		mult, s = 1<<10, s[:len(s)-1]
	case strings.HasSuffix(s, "M"):
		mult, s = 1<<20, s[:len(s)-1]
	case strings.HasSuffix(s, "G"):
		mult, s = 1<<30, s[:len(s)-1]
	}
	f, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", "."), 64)
	if err != nil || f <= 0 || f > 100*(1<<30)/float64(mult) {
		return 0, false
	}
	return int64(f * float64(mult)), true
}

// tokens splits on spaces, keeping quoted phrases, also after an operator
// (subject:"a b").
func tokens(s string) []string {
	var out []string
	var b strings.Builder
	quoted := false
	flush := func() {
		if b.Len() > 0 {
			out = append(out, b.String())
			b.Reset()
		}
	}
	for _, r := range s {
		switch {
		case r == '"':
			quoted = !quoted
		case unicode.IsSpace(r) && !quoted:
			flush()
		default:
			b.WriteRune(r)
		}
	}
	flush()
	return out
}

func searchDate(s string) (time.Time, bool) {
	for _, layout := range []string{"2006-01-02", "2006/01/02", "02.01.2006", "2.1.2006", "01/02/2006"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// searchAge reads 7d, 2w, 3m, 1y (and German t, j) as a time before now.
func searchAge(s string, now time.Time) (time.Time, bool) {
	if len(s) < 2 {
		return time.Time{}, false
	}
	n, err := strconv.Atoi(s[:len(s)-1])
	if err != nil || n < 0 || n > 10000 {
		return time.Time{}, false
	}
	switch strings.ToLower(s[len(s)-1:]) {
	case "d", "t":
		return now.AddDate(0, 0, -n), true
	case "w":
		return now.AddDate(0, 0, -7*n), true
	case "m":
		return now.AddDate(0, -n, 0), true
	case "y", "j":
		return now.AddDate(-n, 0, 0), true
	}
	return time.Time{}, false
}

// ParseSearch reads a search box's text. Anything it doesn't know as an
// operator is a word to find, so "re:" or "http://x" still searches.
func ParseSearch(s string, now time.Time) Search {
	var out Search
	for _, tok := range tokens(s) {
		if rest, minus := strings.CutPrefix(tok, "-"); minus && rest != "" && !strings.HasPrefix(rest, "-") {
			out.leaveOut(rest)
			continue
		}
		key, val, ok := strings.Cut(tok, ":")
		if !ok || val == "" {
			out.Text = append(out.Text, tok)
			continue
		}
		known := true
		switch strings.ToLower(key) {
		case "from", "von":
			out.From = append(out.From, val)
		case "to", "an":
			out.To = append(out.To, val)
		case "subject", "betreff":
			out.Subject = append(out.Subject, val)
		case "has", "hat":
			switch strings.ToLower(val) {
			case "attachment", "attachments", "anhang", "anhänge":
				out.Attached = true
			default:
				known = false
			}
		case "in":
			if r := searchFolder(val); r != "" {
				out.In = r
			} else {
				known = false
			}
		case "category", "kategorie":
			if c := CategoryName(val); c != "" {
				out.Category = c
			} else {
				known = false
			}
		case "label", "l":
			if k := labelKeyword(val); k != "" {
				out.Label = k
			} else {
				known = false
			}
		case "is", "ist":
			switch strings.ToLower(val) {
			case "unread", "ungelesen":
				out.Unread = true
			case "read", "gelesen":
				out.Read = true
			case "starred", "flagged", "markiert":
				out.Flagged = true
			default:
				known = false
			}
		case "after", "since", "nach", "seit":
			t, good := searchDate(val)
			if known = good; good {
				out.Since = t
			}
		case "before", "vor":
			t, good := searchDate(val)
			if known = good; good {
				out.Before = t
			}
		case "larger", "size", "größer", "groesser":
			n, good := searchSize(val)
			if known = good; good {
				out.Larger = n
			}
		case "smaller", "kleiner":
			n, good := searchSize(val)
			if known = good; good {
				out.Smaller = n
			}
		case "newer_than", "newer":
			t, good := searchAge(val, now)
			if known = good; good {
				out.Since = t
			}
		case "older_than", "older":
			t, good := searchAge(val, now)
			if known = good; good {
				out.Before = t
			}
		default:
			known = false
		}
		if !known {
			out.Text = append(out.Text, tok)
		}
	}
	return out
}

// leaveOut reads what follows a minus.
func (s *Search) leaveOut(tok string) {
	key, val, ok := strings.Cut(tok, ":")
	if ok && val != "" {
		switch strings.ToLower(key) {
		case "from", "von":
			s.Not.From = append(s.Not.From, val)
			return
		case "to", "an":
			s.Not.To = append(s.Not.To, val)
			return
		case "subject", "betreff":
			s.Not.Subject = append(s.Not.Subject, val)
			return
		case "is", "ist":
			switch strings.ToLower(val) {
			case "unread", "ungelesen":
				s.Read = true
				return
			case "read", "gelesen":
				s.Unread = true
				return
			}
		}
	}
	s.Not.Text = append(s.Not.Text, tok)
}

// searchFolder is the role of the folder in: names, in English or German.
func searchFolder(s string) string {
	switch strings.ToLower(s) {
	case "inbox", "posteingang":
		return RoleInbox
	case "sent", "gesendet":
		return RoleSent
	case "drafts", "draft", "entwürfe", "entwurf":
		return RoleDrafts
	case "archive", "archiv":
		return RoleArchive
	case "trash", "papierkorb":
		return RoleTrash
	case "spam", "junk":
		return RoleJunk
	}
	return ""
}

// Apply puts what was searched for into q.
func (s Search) Apply(q *Query) {
	q.Search = strings.Join(s.Text, " ")
	q.Phrases = s.Text
	q.From, q.To, q.Subject = s.From, s.To, s.Subject
	q.Not = s.Not
	q.Unread = q.Unread || s.Unread
	q.Read = q.Read || s.Read
	q.Flagged = q.Flagged || s.Flagged
	q.HasAttachment = q.HasAttachment || s.Attached
	if !s.Since.IsZero() && s.Since.After(q.Since) {
		q.Since = s.Since
	}
	q.Before = s.Before
	q.Larger, q.Smaller = s.Larger, s.Smaller
	if s.Label != "" && q.Keyword == "" {
		q.Keyword = s.Label
	}
	if s.Category != "" {
		q.Category = s.Category
	}
}

// labelKeyword is a label's keyword on the server, as the web app's
// keywordOf makes it: lower case, spaces as dashes, no other symbols.
func labelKeyword(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r == ' ':
			b.WriteRune('-')
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_', r == '.', r >= 0x80:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func containsFold(hay, needle string) bool {
	return strings.Contains(strings.ToLower(hay), strings.ToLower(needle))
}

func addressesMatch(list []Address, want string) bool {
	for _, a := range list {
		if containsFold(a.Name, want) || containsFold(a.Email, want) {
			return true
		}
	}
	return false
}

// Matches says whether a summary meets q's field and date conditions, for
// providers that filter themselves (POP3), and to check what a server found.
func (q Query) Matches(s Summary) bool {
	if q.Keyword != "" && !slices.Contains(s.Keywords, q.Keyword) {
		return false
	}
	if !s.InCategory(q.Category) {
		return false
	}
	for _, f := range q.From {
		if !addressesMatch(s.From, f) {
			return false
		}
	}
	for _, t := range q.To {
		if !addressesMatch(s.To, t) && !addressesMatch(s.Cc, t) {
			return false
		}
	}
	for _, w := range q.Subject {
		if !containsFold(s.Subject, w) {
			return false
		}
	}
	if !q.Before.IsZero() && !s.Date.Before(q.Before) {
		return false
	}
	for _, w := range q.Not.Text {
		if matchText(s, w) {
			return false
		}
	}
	for _, f := range q.Not.From {
		if addressesMatch(s.From, f) {
			return false
		}
	}
	for _, t := range q.Not.To {
		if addressesMatch(s.To, t) || addressesMatch(s.Cc, t) {
			return false
		}
	}
	for _, w := range q.Not.Subject {
		if containsFold(s.Subject, w) {
			return false
		}
	}
	return true
}

// LabelKeyword is a label's keyword on the server, for a label's name.
func LabelKeyword(name string) string { return labelKeyword(name) }
