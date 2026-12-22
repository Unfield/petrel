package app

import (
	"net/url"
	"os"
	"strings"
)

// AppLink is another web app of the same provider, for the app switcher
// in Petrel's top bar (keel: Office, the dashboard).
type AppLink struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	// Invoices: the file picker also files invoices (mode=invoice), as
	// keel's does; PETREL_FILES_INVOICES=true turns the button on.
	Invoices bool `json:"invoices,omitempty"`
}

// ParseApps reads PETREL_APPS: "Name=https://…" pairs, comma-separated,
// in the order the switcher lists them. Pairs without a name or an
// http(s) URL are left out.
func ParseApps(v string) []AppLink {
	var out []AppLink
	for _, pair := range strings.Split(v, ",") {
		name, raw, ok := strings.Cut(strings.TrimSpace(pair), "=")
		name, raw = strings.TrimSpace(name), strings.TrimSpace(raw)
		if !ok || name == "" {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			continue
		}
		out = append(out, AppLink{Name: name, URL: u.String()})
	}
	return out
}

func appsFromEnv() []AppLink { return ParseApps(os.Getenv("PETREL_APPS")) }

// ParseFiles reads PETREL_FILES: "Name=https://…", one file picker of the
// provider (keel: Office). Compose can then attach files from it, as files
// or as links, and the reader can save attachments to it. The picker runs
// in a popup and talks to Petrel over postMessage (see README). nil: none.
func ParseFiles(v string) *AppLink {
	l := ParseApps(v)
	if len(l) == 0 {
		return nil
	}
	return &l[0]
}

func filesFromEnv() *AppLink {
	f := ParseFiles(os.Getenv("PETREL_FILES"))
	if f != nil {
		f.Invoices = os.Getenv("PETREL_FILES_INVOICES") == "true"
	}
	return f
}
