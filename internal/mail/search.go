package mail

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"
)

// Search is a search box's text read the way Gmail reads it: words to find
// anywhere, and operators such as from:ada, to:bob, subject:"Q3 plan",
// has:attachment, has:pdf, is:unread, is:starred, before:2026-12-01, after:…,
// newer_than:7d, older_than:1m, larger:10M and smaller:500K. German names work too (von:, an:,
// betreff:, is:ungelesen, has:anhang, größer: …). Quotes keep a phrase together,
// a minus leaves out (-word, -from:ada), in:sent looks in one folder.
// OR and groups are read as ParseSearch says.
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
	// In is a folder's role, in:sent, or "name:" and its name. NotIn are
	// folders left out.
	In    string
	NotIn []string
	Cc    []string
	Files []string // in an attachment's name, filename:pdf
	// The opposites, from a minus: -is:starred, -has:attachment.
	Unflagged  bool
	Unattached bool
	// Any is one list for each OR: a message meets one search of each.
	Any [][]Search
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

// searchDate reads a day: 2026-12-01, 1.12.2026, 12/01/2026, a year on its
// own, today and yesterday.
func searchDate(s string, now time.Time) (time.Time, bool) {
	day := func(back int) time.Time {
		return time.Date(now.Year(), now.Month(), now.Day()-back, 0, 0, 0, 0, now.Location())
	}
	switch strings.ToLower(s) {
	case "today", "heute":
		return day(0), true
	case "yesterday", "gestern":
		return day(1), true
	}
	for _, layout := range []string{"2006-1-2", "2006/1/2", "2.1.2006", "2.1.06", "1/2/2006", "2006-1", "2006/1", "2006"} {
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

// searchKeys are the operators, in English and German.
var searchKeys = map[string]bool{}

func init() {
	for _, k := range strings.Fields("from von to an cc subject betreff has hat hasattachment hasattachments filename datei in category kategorie label l is ist after since nach seit before vor on am received empfangen larger size größer groesser smaller kleiner newer_than newer older_than older") {
		searchKeys[k] = true
	}
}

// add reads one word or operator, or with a minus what to leave out.
func (s *Search) add(n searchNode, now time.Time) {
	key, val, ok := strings.Cut(n.tok, ":")
	if n.literal || !ok || val == "" || !s.operator(strings.ToLower(key), val, n.minus, now) {
		if n.minus {
			s.Not.Text = append(s.Not.Text, n.tok)
		} else {
			s.Text = append(s.Text, n.tok)
		}
	}
}

// operator reads one, and says whether it is one.
func (s *Search) operator(key, val string, minus bool, now time.Time) bool {
	field := func(yes, no *[]string) bool {
		if minus {
			yes = no
		}
		*yes = append(*yes, val)
		return true
	}
	flag := func(yes, no *bool) bool {
		if minus {
			yes = no
		}
		*yes = true
		return true
	}
	// The later of two starts and the earlier of two ends.
	since := func(t time.Time) {
		if t.After(s.Since) {
			s.Since = t
		}
	}
	before := func(t time.Time) {
		if s.Before.IsZero() || t.Before(s.Before) {
			s.Before = t
		}
	}
	span := func(t time.Time, good, from bool) bool {
		if good && from != minus {
			since(t)
		} else if good {
			before(t)
		}
		return good
	}
	switch key {
	case "from", "von":
		return field(&s.From, &s.Not.From)
	case "to", "an":
		return field(&s.To, &s.Not.To)
	case "cc":
		return field(&s.Cc, &s.Not.Cc)
	case "subject", "betreff":
		return field(&s.Subject, &s.Not.Subject)
	case "filename", "datei":
		return field(&s.Files, &s.Not.Files)
	case "has", "hat":
		switch strings.ToLower(val) {
		case "attachment", "attachments", "anhang", "anhänge":
			return flag(&s.Attached, &s.Unattached)
		}
		if kind := fileKind(val); kind != "" {
			val = kindMark + kind
			return field(&s.Files, &s.Not.Files)
		}
	case "hasattachment", "hasattachments": // as Outlook writes it
		switch strings.ToLower(val) {
		case "yes", "true", "ja":
			return flag(&s.Attached, &s.Unattached)
		case "no", "false", "nein":
			return flag(&s.Unattached, &s.Attached)
		}
	case "is", "ist":
		switch strings.ToLower(val) {
		case "unread", "ungelesen":
			return flag(&s.Unread, &s.Read)
		case "read", "gelesen":
			return flag(&s.Read, &s.Unread)
		case "starred", "flagged", "markiert":
			return flag(&s.Flagged, &s.Unflagged)
		}
	case "in":
		r := searchFolder(val)
		if minus {
			s.NotIn = append(s.NotIn, r)
		} else {
			s.In = r
		}
		return true
	case "category", "kategorie":
		if c := CategoryName(val); c != "" && !minus {
			s.Category = c
			return true
		}
	case "label", "l":
		k := labelKeyword(val)
		switch {
		case k == "":
			return false
		case minus:
			s.Not.Labels = append(s.Not.Labels, k)
		default:
			s.Label = k
		}
		return true
	case "after", "since", "nach", "seit":
		t, good := searchDate(val, now)
		return span(t, good, true)
	case "before", "vor":
		t, good := searchDate(val, now)
		return span(t, good, false)
	case "on", "am", "received", "empfangen":
		t, good := searchDate(val, now)
		if good && !minus {
			since(t)
			before(t.AddDate(0, 0, 1))
		}
		return good && !minus
	case "newer_than", "newer":
		t, good := searchAge(val, now)
		return span(t, good, true)
	case "older_than", "older":
		t, good := searchAge(val, now)
		return span(t, good, false)
	case "larger", "size", "größer", "groesser":
		n, good := searchSize(val)
		if good && minus {
			s.Smaller = n + 1
		} else if good {
			s.Larger = n
		}
		return good
	case "smaller", "kleiner":
		n, good := searchSize(val)
		if good && minus {
			s.Larger = max(n-1, 1)
		} else if good {
			s.Smaller = n
		}
		return good
	}
	return false
}

// anywhere is in:anywhere: Trash and Spam too.
const anywhere = "anywhere"

// searchFolder is the role of the folder in: names, in English or German, or
// "name:" and what it's called.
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
	case "zurückgestellt": // the server knows it by its name alone
		return "name:snoozed"
	}
	switch s = strings.ToLower(s); s {
	case anywhere, "überall":
		return anywhere
	}
	return "name:" + s
}

// Role is the folder this looks in when that's all it says about folders,
// "" when it says nothing; else ok is false, and InBox tells for each.
func (s Search) Role() (role string, ok bool) {
	if len(s.NotIn) > 0 || s.In == anywhere || strings.HasPrefix(s.In, "name:") {
		return "", false
	}
	for _, list := range s.Any {
		if slices.ContainsFunc(list, func(one Search) bool { return one.In != "" || len(one.NotIn) > 0 }) {
			return "", false
		}
	}
	return s.In, true
}

// inBox says whether folder names b, as searchFolder reads it.
func inBox(folder string, b Mailbox) bool {
	if name, ok := strings.CutPrefix(folder, "name:"); ok {
		return strings.EqualFold(b.Name, name) || strings.EqualFold(b.Path, name)
	}
	return folder == anywhere || folder == b.Role
}

// folderAllows says whether what a search says about folders lets b be
// searched, and whether it names b.
func folderAllows(in string, notIn []string, b Mailbox) (ok, named bool) {
	if slices.ContainsFunc(notIn, func(f string) bool { return inBox(f, b) }) {
		return false, false
	}
	return in == "" || inBox(in, b), in != "" && inBox(in, b)
}

// InBox is this search for one folder: without the ways to meet it that are
// about other folders. ok is false when none is left. Trash and Spam are
// searched only where they are named.
func (s Search) InBox(b Mailbox) (Search, bool) {
	hidden := b.Role == RoleTrash || b.Role == RoleJunk
	ok, named := folderAllows(s.In, s.NotIn, b)
	if !ok {
		return s, false
	}
	hidden = hidden && !named
	s.In, s.NotIn = "", nil
	groups := s.Any
	s.Any = nil
	for _, list := range groups {
		var left []Search
		always, shown := false, false
		for _, one := range list {
			ok, named := folderAllows(one.In, one.NotIn, b)
			if !ok || hidden && !named {
				continue
			}
			shown = shown || named
			one.In, one.NotIn = "", nil
			always = always || one.blank() // the folder was all it asked
			left = append(left, one)
		}
		if len(left) == 0 {
			return s, false
		}
		hidden = hidden && !shown
		if !always {
			s.Any = append(s.Any, left)
		}
	}
	return s, !hidden
}

// Alternatives are the ORs as queries.
func (s Search) Alternatives() [][]Query {
	var out [][]Query
	for _, list := range s.Any {
		alts := make([]Query, len(list))
		for i, one := range list {
			one.Apply(&alts[i])
		}
		out = append(out, alts)
	}
	return out
}

// Apply puts what was searched for into q.
func (s Search) Apply(q *Query) {
	q.Search = strings.Join(s.Text, " ")
	q.Phrases = s.Text
	q.From, q.To, q.Subject = s.From, s.To, s.Subject
	q.Cc, q.Files = s.Cc, s.Files
	q.Unflagged, q.Unattached = s.Unflagged, s.Unattached
	q.Any = s.Alternatives()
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
// keywordOf makes it: small letters, spaces as dashes, no other symbols.
// IMAP and JMAP take only ASCII: umlauts are written out, and any other
// letter becomes its number, so that no two labels fall together.
func labelKeyword(name string) string {
	var b strings.Builder
	name = strings.ReplaceAll(norm.NFC.String(strings.TrimSpace(name)), "İ", "i")
	for _, r := range strings.ToLower(name) {
		switch {
		case r == ' ':
			b.WriteByte('-')
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		case r == 'ä':
			b.WriteString("ae")
		case r == 'ö':
			b.WriteString("oe")
		case r == 'ü':
			b.WriteString("ue")
		case r == 'ß':
			b.WriteString("ss")
		case r == 'ς': // the σ that ends a word, which lowering may or may not make
			b.WriteString("_3c3_")
		case r >= 0x80:
			fmt.Fprintf(&b, "_%x_", r)
		}
	}
	return b.String()
}

// ServerKeyword is a keyword a client asks for as servers have it: one
// beyond ASCII is a label's name, from a client that doesn't write it so.
func ServerKeyword(k string) string {
	if strings.IndexFunc(k, func(r rune) bool { return r >= 0x80 }) < 0 {
		return k
	}
	return labelKeyword(k)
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
	for _, c := range q.Cc {
		if !addressesMatch(s.Cc, c) {
			return false
		}
	}
	if !q.filesMatch(s) {
		return false
	}
	for _, l := range q.Not.Labels {
		if slices.Contains(s.Keywords, l) {
			return false
		}
	}
	for _, c := range q.Not.Cc {
		if addressesMatch(s.Cc, c) {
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

// fileKinds are the kinds of files has: finds, as Gmail's has:pdf, by how
// their names end.
var fileKinds = map[string][]string{
	"pdf":          {"pdf"},
	"document":     {"doc", "docx", "docm", "dot", "dotx", "odt", "rtf", "pages", "txt", "md"},
	"spreadsheet":  {"xls", "xlsx", "xlsm", "xlsb", "ods", "csv", "tsv", "numbers"},
	"presentation": {"ppt", "pptx", "pptm", "pps", "ppsx", "odp", "key"},
	"image":        {"jpg", "jpeg", "png", "gif", "webp", "heic", "heif", "avif", "bmp", "tif", "tiff", "svg"},
	"video":        {"mp4", "m4v", "mov", "avi", "mkv", "webm", "mpg", "mpeg", "wmv"},
	"audio":        {"mp3", "m4a", "wav", "ogg", "oga", "opus", "flac", "aac", "wma"},
}

// kindMark starts a kind among the names of files to find.
const kindMark = "\x00"

// fileKind is the kind has: names, in English or German, or "".
func fileKind(s string) string {
	switch s = strings.ToLower(s); s {
	case "dokument", "doc":
		return "document"
	case "tabelle":
		return "spreadsheet"
	case "präsentation":
		return "presentation"
	case "bild", "foto", "photo", "picture":
		return "image"
	}
	if fileKinds[s] == nil {
		return ""
	}
	return s
}

// filesMatch checks what only a message's own parts tell: the names of its
// attachments, and whether it has any.
func (q Query) filesMatch(s Summary) bool {
	named := func(w string) bool {
		if kind, ok := strings.CutPrefix(w, kindMark); ok {
			return slices.ContainsFunc(s.Files, func(f string) bool {
				i := strings.LastIndexByte(f, '.')
				return i >= 0 && slices.Contains(fileKinds[kind], strings.ToLower(f[i+1:]))
			})
		}
		return slices.ContainsFunc(s.Files, func(f string) bool { return containsFold(f, w) })
	}
	for _, w := range q.Files {
		if !named(w) {
			return false
		}
	}
	if slices.ContainsFunc(q.Not.Files, named) {
		return false
	}
	return !(q.HasAttachment && !s.HasAttachment || q.Unattached && s.HasAttachment)
}

// byFiles says whether filesMatch has anything to check.
func (q Query) byFiles() bool {
	return q.HasAttachment || q.Unattached || len(q.Files)+len(q.Not.Files) > 0
}

// meets is all of q but its folder, for a provider that can't search.
func (q Query) meets(s Summary) bool {
	if q.Unread && s.Seen || q.Read && !s.Seen || q.Flagged && !s.Flagged || q.Unflagged && s.Flagged ||
		!q.Since.IsZero() && s.Date.Before(q.Since) || !matchText(s, q.Search) || !q.Matches(s) ||
		q.Larger > 0 && s.Size > 0 && s.Size <= q.Larger || q.Smaller > 0 && s.Size >= q.Smaller {
		return false
	}
	for _, list := range q.Any {
		if !slices.ContainsFunc(list, func(one Query) bool { return one.meets(s) }) {
			return false
		}
	}
	return true
}

// Me puts the user's own addresses in a mailbox for "me" (or "mich"), as in
// Gmail's from:me and to:me: any of them.
func (q Query) Me(emails ...string) Query {
	if len(emails) == 0 {
		return q
	}
	is := func(v string) bool {
		return strings.EqualFold(v, "me") || strings.EqualFold(v, "mich") || strings.EqualFold(v, "mir")
	}
	groups := make([][]Query, 0, len(q.Any))
	for _, list := range q.Any {
		var alts []Query
		for _, one := range list {
			alts = append(alts, one.Me(emails...))
		}
		groups = append(groups, alts)
	}
	own := func(list []string, one func(string) Query) []string {
		out := slices.DeleteFunc(slices.Clone(list), is)
		if len(out) == len(list) {
			return list
		}
		if len(emails) == 1 {
			return append(out, emails[0])
		}
		var alts []Query
		for _, e := range emails {
			alts = append(alts, one(e))
		}
		groups = append(groups, alts)
		return out
	}
	not := func(list []string) []string {
		out := slices.DeleteFunc(slices.Clone(list), is)
		if len(out) == len(list) {
			return list
		}
		return append(out, emails...)
	}
	q.From = own(q.From, func(e string) Query { return Query{From: []string{e}} })
	q.To = own(q.To, func(e string) Query { return Query{To: []string{e}} })
	q.Cc = own(q.Cc, func(e string) Query { return Query{Cc: []string{e}} })
	q.Not.From, q.Not.To, q.Not.Cc = not(q.Not.From), not(q.Not.To), not(q.Not.Cc)
	q.Any = groups
	return q
}
