package mail

import (
	"slices"
	"strings"
	"time"
	"unicode"
)

// The search box's grammar, as Gmail's: words and operators must all match;
// OR (or |) between two takes either, {a b} any of them, (a b) all of them.
// A group can follow an operator, from:(ada OR bob), or a minus.

// ParseSearch reads a search box's text. Anything it doesn't know as an
// operator is a word to find, so "re:" or "http://x" still searches.
func ParseSearch(s string, now time.Time) Search {
	l := &searchLexer{in: []rune(plainQuotes.Replace(s))}
	var out Search
	out.all(l.list(0, ""), now)
	if out.blank() { // nothing but signs: those, then
		out.Text = strings.Fields(s)
	}
	return out
}

// Phones and Word write quotes their own way.
var plainQuotes = strings.NewReplacer("“", `"`, "”", `"`, "„", `"`, "‟", `"`, "«", `"`, "»", `"`)

type searchNode struct {
	any  bool // of kids, else all of them
	kids []searchNode
	// Without kids it's one word or operator.
	tok     string
	literal bool // in quotes: no operator
	minus   bool
}

type searchLexer struct {
	in []rune
	at int
}

// list reads up to the closing sign, or to the end; key is the operator
// before the group.
func (l *searchLexer) list(end rune, key string) searchNode {
	out := searchNode{any: end == '}'}
	or := false
	for l.at < len(l.in) {
		r := l.in[l.at]
		if unicode.IsSpace(r) {
			l.at++
			continue
		}
		if end != 0 && r == end {
			l.at++
			break
		}
		n, ok := l.item(end, key)
		if !ok {
			continue
		}
		if len(n.kids) == 0 && !n.literal && !n.minus {
			if connects(n.tok) {
				or = n.tok != "AND" && n.tok != "UND" && len(out.kids) > 0
				continue
			}
		}
		if last := len(out.kids) - 1; or && !out.any {
			if prev := out.kids[last]; prev.any && len(prev.kids) > 0 && !prev.minus {
				out.kids[last].kids = append(slices.Clone(prev.kids), n)
			} else {
				out.kids[last] = searchNode{any: true, kids: []searchNode{prev, n}}
			}
		} else {
			out.kids = append(out.kids, n)
		}
		or = false
	}
	return out
}

// connects says whether a word joins two others.
func connects(w string) bool {
	switch w {
	case "OR", "ODER", "|", "AND", "UND":
		return true
	}
	return false
}

// item reads a word, an operator with its value, or a group.
func (l *searchLexer) item(end rune, key string) (searchNode, bool) {
	minus := false
	if l.in[l.at] == '-' && l.at+1 < len(l.in) && l.in[l.at+1] != '-' && !unicode.IsSpace(l.in[l.at+1]) {
		minus = true
		l.at++
	}
	group := func(key string) (searchNode, bool) {
		end := ')'
		if l.in[l.at] == '{' {
			end = '}'
		}
		l.at++
		n := l.list(end, key)
		n.minus = minus
		return n, len(n.kids) > 0
	}
	if r := l.in[l.at]; r == '(' || r == '{' {
		return group(key)
	}
	var b strings.Builder
	n := searchNode{minus: minus, literal: l.in[l.at] == '"'}
	quoted, depth := false, 0
	for ; l.at < len(l.in); l.at++ {
		r := l.in[l.at]
		if r == '"' {
			quoted = !quoted
			continue
		}
		if !quoted {
			if unicode.IsSpace(r) || end != 0 && r == end && depth == 0 {
				break
			}
			if r == '(' || r == '{' {
				if own, ok := strings.CutSuffix(b.String(), ":"); ok && !n.literal && searchKeys[strings.ToLower(own)] {
					return group(own + ":")
				}
				depth++
			} else if (r == ')' || r == '}') && depth > 0 {
				depth--
			}
		}
		b.WriteRune(r)
	}
	n.tok = b.String()
	if n.tok == "" {
		return n, false
	}
	own, val, ok := strings.Cut(n.tok, ":")
	known := ok && !n.literal && searchKeys[strings.ToLower(own)]
	// "from: ada" is from:ada, unless another operator follows.
	if known && val == "" {
		at := l.at
		for l.at < len(l.in) && unicode.IsSpace(l.in[l.at]) {
			l.at++
		}
		if l.at < len(l.in) && l.in[l.at] != '-' && l.in[l.at] != end {
			if next, ok := l.item(end, own+":"); ok && next.follows(own+":") {
				next.minus = minus
				return next, true
			}
		}
		l.at = at
	}
	if key != "" && !known && (n.literal || n.minus || !connects(n.tok)) {
		n.tok, n.literal = key+n.tok, false
	}
	return n, true
}

// follows says whether this can be key's value, having been read as one.
func (n searchNode) follows(key string) bool {
	return len(n.kids) > 0 || strings.HasPrefix(n.tok, key) && n.tok != key
}

// not is the opposite: neither of any, not all of all.
func (n searchNode) not() searchNode {
	n.minus = !n.minus
	return n.plain()
}

// plain puts a group's minus on what's in it.
func (n searchNode) plain() searchNode {
	if len(n.kids) == 0 || !n.minus {
		return n
	}
	out := searchNode{any: !n.any}
	for _, k := range n.kids {
		out.kids = append(out.kids, k.not())
	}
	return out
}

// More ways to meet a search than this aren't asked for.
const maxAlternatives = 40

// ways lists the sets of words that each meet n.
func (n searchNode) ways() [][]searchNode {
	n = n.plain()
	if len(n.kids) == 0 {
		return [][]searchNode{{n}}
	}
	if n.any {
		var out [][]searchNode
		for _, k := range n.kids {
			out = append(out, k.ways()...)
		}
		return out[:min(len(out), maxAlternatives)]
	}
	out := [][]searchNode{nil}
	for _, k := range n.kids {
		var next [][]searchNode
		for _, a := range out {
			for _, b := range k.ways() {
				if len(next) < maxAlternatives {
					next = append(next, slices.Concat(a, b))
				}
			}
		}
		out = next
	}
	return out
}

// all adds what n asks for: every kid of it.
func (s *Search) all(n searchNode, now time.Time) {
	for _, k := range n.kids {
		k = k.plain()
		switch {
		case len(k.kids) == 0:
			s.add(k, now)
		case !k.any:
			s.all(k, now)
		default:
			var any []Search
			for _, way := range k.ways() {
				var one Search
				for _, w := range way {
					one.add(w, now)
				}
				// Folders are chosen for the whole search.
				one.In = ""
				if !one.blank() {
					any = append(any, one)
				}
			}
			if len(any) > 0 {
				s.Any = append(s.Any, any)
			}
		}
	}
}

func (s Search) blank() bool {
	return len(s.Text)+len(s.From)+len(s.To)+len(s.Cc)+len(s.Subject)+len(s.Files)+len(s.Any) == 0 && s.Not.empty() &&
		!s.Unread && !s.Read && !s.Flagged && !s.Unflagged && !s.Attached && !s.Unattached &&
		s.Since.IsZero() && s.Before.IsZero() && s.Label == "" && s.Category == "" && s.Larger == 0 && s.Smaller == 0 && s.In == ""
}
