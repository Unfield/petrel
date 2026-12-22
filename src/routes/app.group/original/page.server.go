// Package original shows a message as it came, as Gmail's Show Original:
// the fields that identify it, what the receiving server found when it
// checked the sender (SPF, DKIM, DMARC), and the source.
package original

import (
	"bufio"
	"bytes"
	"io"
	"mime"
	"net/mail"
	"regexp"
	"strings"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

type Field struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type Check struct {
	Name   string `json:"name"`
	Result string `json:"result"`
	// Detail: what the result was checked against, such as the domain.
	Detail string `json:"detail"`
}

type Page struct {
	ID     string  `json:"id"`
	Fields []Field `json:"fields"`
	Checks []Check `json:"checks"`
	Source string  `json:"source"`
	// Cut: the source shown is the start of a longer message.
	Cut bool `json:"cut"`
}

const shown = 2 << 20

func Load(ctx *kit.Ctx) (Page, error) {
	id := ctx.URL().Query().Get("id")
	if id == "" {
		return Page{}, kit.NotFound()
	}
	r, err := app.Current.Mail.Raw(ctx, app.UserID(ctx), id)
	if err != nil {
		return Page{}, err
	}
	defer r.Close()
	raw, err := io.ReadAll(io.LimitReader(r, shown+1))
	if err != nil {
		return Page{}, err
	}
	p := Page{ID: id, Cut: len(raw) > shown}
	if p.Cut {
		raw = raw[:shown]
	}
	p.Source = strings.ToValidUTF8(string(raw), "\uFFFD")
	p.Fields, p.Checks = Summary(raw)
	return p, nil
}

// Summary reads the header block: the fields worth seeing first, and the
// authentication results the receiving server recorded.
func Summary(raw []byte) ([]Field, []Check) {
	m, err := mail.ReadMessage(bufio.NewReader(bytes.NewReader(raw)))
	if err != nil {
		return nil, nil
	}
	h := m.Header
	dec := new(mime.WordDecoder)
	var fields []Field
	for _, k := range []string{"Message-ID", "Date", "From", "To", "Cc", "Subject"} {
		v := strings.TrimSpace(h.Get(k))
		if v == "" {
			continue
		}
		if d, err := dec.DecodeHeader(v); err == nil {
			v = d
		}
		fields = append(fields, Field{Key: k, Value: v})
	}
	return fields, checks(h.Get("Authentication-Results"))
}

var result = regexp.MustCompile(`(?i)\b(spf|dkim|dmarc)\s*=\s*([a-z]+)([^;]*)`)

// checks takes the first SPF, DKIM and DMARC result from an
// Authentication-Results header (RFC 8601).
func checks(auth string) []Check {
	var out []Check
	seen := map[string]bool{}
	for _, m := range result.FindAllStringSubmatch(auth, -1) {
		name := strings.ToUpper(m[1])
		if seen[name] {
			continue
		}
		seen[name] = true
		detail := ""
		for _, f := range strings.Fields(m[3]) {
			if k, v, ok := strings.Cut(f, "="); ok && (k == "smtp.mailfrom" || k == "header.d" || k == "header.from" || k == "header.i") {
				detail = strings.Trim(v, "\"")
				break
			}
		}
		out = append(out, Check{Name: name, Result: strings.ToLower(m[2]), Detail: detail})
	}
	order := map[string]int{"SPF": 0, "DKIM": 1, "DMARC": 2}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && order[out[j].Name] < order[out[j-1].Name]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}
