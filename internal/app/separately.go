package app

import (
	"html"
	"regexp"
	"strings"

	"petrel/internal/mail"
)

// placeholder is a mail merge field, as Gmail's: @firstname, @lastname,
// @fullname and @email, and their German names. One inside an address
// (info@name.de) or a domain (@email.com) is left alone.
var placeholder = regexp.MustCompile(`(?i)(^|[^\w.@+-])@(firstname|lastname|fullname|email|vorname|nachname|name)\b([.-]\w)?`)

// HasPlaceholders reports whether text asks for a mail merge field.
func HasPlaceholders(s string) bool {
	for _, m := range placeholder.FindAllStringSubmatch(s, -1) {
		if m[3] == "" {
			return true
		}
	}
	return false
}

// nameParts splits a display name into first and last name; "Last, First"
// is read the other way round.
func nameParts(name string) (first, last string) {
	name = strings.TrimSpace(name)
	if l, f, ok := strings.Cut(name, ","); ok {
		return strings.TrimSpace(f), strings.TrimSpace(l)
	}
	if i := strings.LastIndexByte(name, ' '); i > 0 {
		return strings.TrimSpace(name[:i]), strings.TrimSpace(name[i+1:])
	}
	return name, ""
}

// merge fills the placeholders in s for one recipient; esc escapes the
// values for HTML.
func merge(s string, to mail.Address, esc bool) string {
	first, last := nameParts(to.Name)
	return placeholder.ReplaceAllStringFunc(s, func(m string) string {
		g := placeholder.FindStringSubmatch(m)
		if g[3] != "" {
			return m
		}
		var v string
		switch strings.ToLower(g[2]) {
		case "firstname", "vorname":
			v = first
		case "lastname", "nachname":
			v = last
		case "fullname", "name":
			v = strings.TrimSpace(to.Name)
		case "email":
			v = to.Email
		}
		if esc {
			v = html.EscapeString(v)
		}
		return g[1] + v
	})
}

// Separately splits a message into one for each of its To recipients, as
// Gmail's multi-send: nobody sees who else got it, and each copy has the
// placeholders filled in for its recipient.
func Separately(m mail.Outgoing) []mail.Outgoing {
	out := make([]mail.Outgoing, 0, len(m.To))
	for _, to := range m.To {
		c := m
		c.To = []mail.Address{to}
		c.Cc, c.Bcc = nil, nil
		c.MessageID = ""
		c.Subject = merge(m.Subject, to, false)
		c.Text = merge(m.Text, to, false)
		c.HTML = merge(m.HTML, to, true)
		if m.Headers != nil {
			c.Headers = make(map[string]string, len(m.Headers))
			for k, v := range m.Headers {
				c.Headers[k] = v
			}
		}
		out = append(out, c)
	}
	return out
}
