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
