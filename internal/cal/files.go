package cal

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/url"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/emersion/go-ical"
)

// File is a file of an event (ATTACH): a link to it, as Google Calendar and
// Petrel keep them, or the file itself inside the event, as Outlook sends
// them.
type File struct {
	Name string `json:"name" validate:"max=255"`
	// URL is where a linked file is; "" for one inside the event.
	URL string `json:"url,omitempty" validate:"max=8000"`
	// Those have an ID instead, to ask for them with, a type and a size.
	ID   string `json:"id,omitempty"`
	Type string `json:"type,omitempty"`
	Size int    `json:"size,omitempty"`
}

func webLink(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (strings.EqualFold(u.Scheme, "https") || strings.EqualFold(u.Scheme, "http")) && u.Host != ""
}

func isInline(p *ical.Prop) bool {
	return p.ValueType() == ical.ValueBinary || strings.EqualFold(p.Params.Get(ical.ParamEncoding), "BASE64")
}

func fileID(p *ical.Prop) string {
	sum := sha256.Sum256([]byte(p.Params.Get("FILENAME") + "\x00" + p.Value))
	return hex.EncodeToString(sum[:12])
}

// Files lists an event's files. What is neither a web address nor in the
// event, such as a file on someone's disk, is left out.
func Files(comp *ical.Component) []File {
	var out []File
	for i := range comp.Props[ical.PropAttach] {
		p := &comp.Props[ical.PropAttach][i]
		f := File{Type: p.Params.Get(ical.ParamFormatType)}
		for _, name := range []string{"FILENAME", "X-FILENAME", "X-ORACLE-FILENAME"} {
			if f.Name = strings.TrimSpace(p.Params.Get(name)); f.Name != "" {
				break
			}
		}
		switch {
		case isInline(p):
			f.ID, f.Size = fileID(p), base64.StdEncoding.DecodedLen(len(p.Value))-strings.Count(p.Value[max(0, len(p.Value)-2):], "=")
		case webLink(p.Value):
			f.URL = p.Value
			if f.Name == "" {
				f.Name = linkName(p.Value)
			}
		default:
			continue
		}
		if n := []rune(f.Name); len(n) > 200 {
			f.Name = string(n[:200])
		}
		out = append(out, f)
	}
	return out
}

// linkName names a link after the file in it, or after its site.
func linkName(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return link
	}
	if base := path.Base(u.Path); strings.Contains(base, ".") && base != "." {
		return base
	}
	return u.Host
}

// SetLinks sets the files an event links to. One it had stays as it is, and
// so does what isn't a link: files inside the event.
func SetLinks(comp *ical.Component, links []File) {
	had := map[string]ical.Prop{}
	var out []ical.Prop
	for _, p := range comp.Props[ical.PropAttach] {
		if !isInline(&p) && webLink(p.Value) {
			had[p.Value] = p
		} else {
			out = append(out, p)
		}
	}
	for _, f := range links {
		if !webLink(f.URL) || strings.ContainsAny(f.URL, "\r\n") {
			continue
		}
		p, ok := had[f.URL]
		if !ok {
			p = *ical.NewProp(ical.PropAttach)
			p.SetValueType(ical.ValueURI)
			p.Value = f.URL
			// A parameter takes neither quotes nor line breaks.
			name := strings.Map(func(r rune) rune {
				if r == '"' {
					return '\''
				}
				if unicode.IsControl(r) {
					return -1
				}
				return r
			}, f.Name)
			if name = strings.TrimSpace(name); name != "" {
				p.Params.Set("FILENAME", name)
			}
		}
		out = append(out, p)
	}
	if len(out) == 0 {
		comp.Props.Del(ical.PropAttach)
		return
	}
	comp.Props[ical.PropAttach] = out
}

// followLinks makes the change of a series' links, from was to now, in one of
// its dates that was changed on its own; what only that date has stays.
func followLinks(comp *ical.Component, was, now []File) {
	has := func(list []File, link string) bool {
		return slices.ContainsFunc(list, func(f File) bool { return f.URL == link })
	}
	var links []File
	for _, f := range Files(comp) {
		if f.URL != "" && (!has(was, f.URL) || has(now, f.URL)) {
			links = append(links, f)
		}
	}
	for _, f := range now {
		if f.URL != "" && !has(was, f.URL) && !has(links, f.URL) {
			links = append(links, f)
		}
	}
	SetLinks(comp, links)
}

// File reads a file inside an event, by the ID Files gave it.
func (c *Client) File(ctx context.Context, href, id string) (File, []byte, error) {
	data, err := c.get(ctx, href)
	if err != nil {
		return File{}, nil, err
	}
	if locked(href, data) {
		return File{}, nil, ErrPrivate
	}
	for _, comp := range data.Children {
		if comp.Name != ical.CompEvent {
			continue
		}
		for i := range comp.Props[ical.PropAttach] {
			p := &comp.Props[ical.PropAttach][i]
			if !isInline(p) || fileID(p) != id {
				continue
			}
			body, err := base64.StdEncoding.DecodeString(p.Value)
			if err != nil {
				return File{}, nil, err
			}
			for _, f := range Files(comp) {
				if f.ID == id {
					return f, body, nil
				}
			}
		}
	}
	return File{}, nil, ErrGone
}
