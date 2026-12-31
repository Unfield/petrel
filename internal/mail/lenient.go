package mail

import (
	"mime"
	"strings"
	"unicode/utf8"

	"github.com/emersion/go-message/charset"
	htmlcharset "golang.org/x/net/html/charset"
	"golang.org/x/text/encoding/charmap"
)

// Mail as it really comes: headers with mistakes in them, text in another
// charset than it says or without saying which, lines broken for terminals.
// What can still be made out is shown.

// decodeText makes UTF-8 of text whose charset wasn't named, or wrongly.
func decodeText(s, typ string) string {
	if !utf8.ValidString(s) {
		s = guess(s, typ)
	}
	// Windows' own characters (quotes, dashes, €) called ISO 8859-1.
	if strings.IndexFunc(s, isC1) < 0 {
		return s
	}
	return strings.Map(func(r rune) rune {
		if isC1(r) {
			return charmap.Windows1252.DecodeByte(byte(r))
		}
		return r
	}, s)
}

func isC1(r rune) bool { return r >= 0x80 && r <= 0x9f }

func guess(s, typ string) string {
	// Cut in the middle of a character, as a preview is.
	for i := 1; i < utf8.UTFMax && i <= len(s); i++ {
		if c := s[len(s)-i]; utf8.RuneStart(c) {
			if c >= 0xc0 && !utf8.FullRuneInString(s[len(s)-i:]) && utf8.ValidString(s[:len(s)-i]) {
				return s[:len(s)-i]
			}
			break
		}
	}
	good, bad := 0, 0
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && n == 1 {
			bad++
		} else if n > 1 {
			good++
		}
		i += n
	}
	if good >= bad { // UTF-8, with some of it broken
		return strings.ToValidUTF8(s, "�")
	}
	if typ == "text/html" {
		head := s[:min(len(s), 1024)]
		if enc, name, _ := htmlcharset.DetermineEncoding([]byte(head), ""); name != "utf-8" {
			if out, err := enc.NewDecoder().String(s); err == nil {
				return out
			}
		}
	}
	out, err := charmap.Windows1252.NewDecoder().String(s)
	if err != nil {
		return strings.ToValidUTF8(s, "�")
	}
	return out
}

// headerValue reads a Content-Type or Content-Disposition, also one that
// breaks the rules, such as with a name with spaces and no quotes.
func headerValue(raw string) (string, map[string]string) {
	parts := splitOutside(raw, ";")
	typ, params := strings.ToLower(strings.TrimSpace(parts[0])), map[string]string{}
	for _, p := range parts[1:] {
		k, v, ok := strings.Cut(p, "=")
		k, v = strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v)
		if !ok || k == "" || params[k] != "" {
			continue
		}
		if len(v) > 1 && v[0] == '"' && v[len(v)-1] == '"' {
			v = strings.NewReplacer(`\\`, `\`, `\"`, `"`).Replace(v[1 : len(v)-1])
		}
		params[k] = decodeWords(v)
	}
	return typ, params
}

// mediaType is headerValue for a Content-Type.
func mediaType(raw string) (string, map[string]string) {
	typ, params := headerValue(raw)
	switch {
	case typ == "", typ == "text", strings.HasPrefix(typ, "text ") || strings.HasPrefix(typ, "text/plain "):
		typ = "text/plain"
	case strings.HasPrefix(typ, "text/html "):
		typ = "text/html"
	case strings.Count(typ, "/") != 1 || strings.ContainsAny(typ, " \t\"<>"):
		typ = "application/octet-stream"
	}
	return typ, params
}

var words = mime.WordDecoder{CharsetReader: charset.Reader}

func decodeWords(s string) string {
	if d, err := words.DecodeHeader(s); err == nil {
		s = d
	}
	return decodeText(s, "")
}

// splitOutside splits s at any of seps outside quotes and <…>.
func splitOutside(s, seps string) []string {
	var out []string
	start, quoted, angle := 0, false, false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' && quoted:
			i++
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == '<':
			angle = true
		case c == '>':
			angle = false
		case !angle && strings.IndexByte(seps, c) >= 0:
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[min(start, len(s)):])
}

// looseAddresses reads a list of addresses that breaks the rules: separated
// by semicolons, as Outlook shows them, or with commas in names.
func looseAddresses(raw string) []Address {
	var list []Address
	for _, p := range splitOutside(raw, ",;") {
		p = strings.TrimSpace(p)
		if i, j := strings.LastIndexByte(p, '<'), strings.LastIndexByte(p, '>'); i >= 0 && j > i {
			list = append(list, Address{Name: decodeWords(strings.Trim(strings.TrimSpace(p[:i]), `"'`)), Email: strings.TrimSpace(p[i+1 : j])})
		} else if strings.ContainsAny(p, " \t") || !isAddress(p) {
			list = append(list, Address{Name: decodeWords(strings.Trim(p, `"'`))})
		} else {
			list = append(list, Address{Email: p})
		}
	}
	return joinNames(list)
}

func isAddress(s string) bool {
	i := strings.LastIndexByte(s, '@')
	return i > 0 && i < len(s)-1
}

// joinNames puts names together that were cut at their comma, "Meier" and
// "Hans <hans@…>", and leaves out what has no address.
func joinNames(list []Address) []Address {
	out := make([]Address, 0, len(list))
	cut := ""
	for _, a := range list {
		if !isAddress(a.Email) {
			if cut = strings.TrimSpace(a.Name); cut == "" && !strings.Contains(a.Email, "@") {
				cut = strings.TrimSpace(a.Email)
			}
			continue
		}
		if cut != "" && a.Name != "" {
			a.Name = cut + ", " + a.Name
		}
		cut = ""
		out = append(out, a)
	}
	return out
}

// unflow joins the lines of format=flowed text (RFC 3676), which the
// sender's program broke at some 70 characters: a line that ends with a
// space goes on in the next.
func unflow(s string, delSp bool) string {
	if strings.Contains(s, "-----BEGIN PGP") { // signed as it is
		return s
	}
	var out strings.Builder
	depth, open := 0, false
	for i, line := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		rest := strings.TrimLeft(line, ">")
		d := len(line) - len(rest)
		rest = strings.TrimPrefix(rest, " ")
		if open && (d != depth || rest == "-- ") {
			open = false
		}
		if !open {
			if i > 0 {
				out.WriteByte('\n')
			}
			if d > 0 {
				out.WriteString(strings.Repeat(">", d) + " ")
			}
		}
		depth, open = d, strings.HasSuffix(rest, " ") && rest != "-- "
		if open && delSp {
			rest = rest[:len(rest)-1]
		}
		out.WriteString(rest)
	}
	return out.String()
}

// flowed applies the Content-Type parameters of plain text to it.
func flowed(s string, params map[string]string) string {
	if !strings.EqualFold(params["format"], "flowed") {
		return s
	}
	return unflow(s, strings.EqualFold(params["delsp"], "yes"))
}

// isPlain reports whether text of a type can be shown as it is.
func isPlain(typ string) bool {
	return typ == "" || typ == "text/plain" || typ == "text/markdown" || typ == "text/x-markdown"
}
