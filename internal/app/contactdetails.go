package app

import (
	"cmp"
	"slices"
	"strings"
)

// maxPhones is how many further phone numbers a contact may have.
const maxPhones = 20

// Details is what else is known about a contact.
type Details struct {
	// Phones are their further numbers, beside Contact.Phone.
	Phones  []string `json:"phones" validate:"max=20"`
	Title   string   `json:"title" validate:"max=200"`
	Address string   `json:"address" validate:"max=500"`
	Website string   `json:"website" validate:"max=300"`
}

func digits(s string) string {
	return strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}
		return r
	}, s)
}

func samePhone(a, b string) bool { return a == b || digits(a) != "" && digits(a) == digits(b) }

// clean trims the details, and drops numbers said twice or that main is.
func (d Details) clean(main string) Details {
	out := Details{Phones: []string{}, Title: clip(d.Title, 200), Address: clip(strings.ReplaceAll(d.Address, "\r", ""), 500), Website: clip(d.Website, 300)}
	for _, p := range d.Phones {
		p = clip(strings.Join(strings.Fields(p), " "), 50)
		if p == "" || samePhone(p, main) || slices.ContainsFunc(out.Phones, func(o string) bool { return samePhone(o, p) }) || len(out.Phones) == maxPhones {
			continue
		}
		out.Phones = append(out.Phones, p)
	}
	return out
}

func (d Details) empty() bool {
	return len(d.Phones) == 0 && d.Title == "" && d.Address == "" && d.Website == ""
}

// details are the contact's, empty ones if none are known.
func (c Contact) details() Details {
	if c.More == nil {
		return Details{}
	}
	return *c.More
}

// or fills what's missing with what was known, keeping every number.
func (d Details) or(old Details) *Details {
	return &Details{Phones: append(slices.Clone(d.Phones), old.Phones...), Title: cmp.Or(d.Title, old.Title), Address: cmp.Or(d.Address, old.Address), Website: cmp.Or(d.Website, old.Website)}
}

// addressText writes an address as on an envelope.
func addressText(street, city, region, code, country string) string {
	place := strings.TrimSpace(code + " " + city)
	if region != "" { // as in the US: Springfield, IL 62701
		place = strings.Trim(strings.TrimSpace(city+", "+region+" "+code), ", ")
	}
	lines := slices.DeleteFunc([]string{strings.TrimSpace(street), place, strings.TrimSpace(country)}, func(s string) bool { return s == "" })
	return strings.Join(lines, "\n")
}

// splitVCF takes a vCard value apart where sep isn't escaped.
func splitVCF(value string, sep byte) []string {
	var parts []string
	from := 0
	for i := 0; i < len(value); i++ { // bytes: what's looked for is ASCII
		switch value[i] {
		case '\\':
			i++
		case sep:
			parts = append(parts, value[from:i])
			from = i + 1
		}
	}
	return append(parts, value[from:])
}
