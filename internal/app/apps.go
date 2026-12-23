package app

import (
	"net/url"
	"os"
	"slices"
	"strings"
)

// AppLink is another web app of the same provider, for the app switcher
// in Petrel's top bar (keel: Office, the dashboard).
type AppLink struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	// Icon is one of AppIcons, or empty for the generic one.
	Icon string `json:"icon,omitempty"`
	// Self marks Petrel's own place in the list.
	Self bool `json:"self,omitempty"`
	// Invoices: the file picker also files invoices (mode=invoice), as
	// keel's does; PETREL_FILES_INVOICES=true turns the button on.
	Invoices bool `json:"invoices,omitempty"`
}

// AppIcons are the symbols an app in the switcher can have, as keel's
// apps use them.
var AppIcons = []string{"chart", "file", "mail", "calendar", "chat"}

// ParseApps reads PETREL_APPS: "Name=https://…" or "Name|icon=https://…"
// pairs, comma-separated, in the order the switcher lists them. A pair
// with no URL ("Mail=") is Petrel itself, which then sits there instead of
// first. Unknown icons become the generic one; pairs without a name or an
// http(s) URL are left out.
func ParseApps(v string) []AppLink {
	var out []AppLink
	self := false
	for _, pair := range strings.Split(v, ",") {
		key, raw, ok := strings.Cut(strings.TrimSpace(pair), "=")
		name, icon, _ := strings.Cut(key, "|")
		name, icon, raw = strings.TrimSpace(name), strings.TrimSpace(icon), strings.TrimSpace(raw)
		if !ok || name == "" {
			continue
		}
		if !slices.Contains(AppIcons, icon) {
			icon = ""
		}
		if raw == "" {
			if !self {
				self = true
				out = append(out, AppLink{Name: name, Icon: icon, Self: true})
			}
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			continue
		}
		out = append(out, AppLink{Name: name, URL: u.String(), Icon: icon})
	}
	return out
}

// Switcher is the app switcher's list: the apps with Petrel in its place,
// first unless PETREL_APPS put it elsewhere. No other apps: no switcher.
func Switcher(apps []AppLink) []AppLink {
	others := 0
	for _, a := range apps {
		if !a.Self {
			others++
		}
	}
	if others == 0 {
		return nil
	}
	if slices.ContainsFunc(apps, func(a AppLink) bool { return a.Self }) {
		return apps
	}
	return append([]AppLink{{Self: true, Icon: "mail"}}, apps...)
}

func appsFromEnv() []AppLink { return Switcher(ParseApps(os.Getenv("PETREL_APPS"))) }

// nameFromEnv is the product's name in the top bar and titles
// (PETREL_NAME): "Petrel" unless the provider calls it otherwise, as keel
// calls it "Mail".
func nameFromEnv() string {
	if n := strings.TrimSpace(os.Getenv("PETREL_NAME")); n != "" && len(n) <= 40 {
		return n
	}
	return "Petrel"
}

// ParseFiles reads PETREL_FILES: "Name=https://…", one file picker of the
// provider (keel: Office). Compose can then attach files from it, as files
// or as links, and the reader can save attachments to it. The picker runs
// in a popup and talks to Petrel over postMessage (see README). nil: none.
func ParseFiles(v string) *AppLink {
	for _, l := range ParseApps(v) {
		if !l.Self {
			l.Icon = ""
			return &l
		}
	}
	return nil
}

func filesFromEnv() *AppLink {
	f := ParseFiles(os.Getenv("PETREL_FILES"))
	if f != nil {
		f.Invoices = os.Getenv("PETREL_FILES_INVOICES") == "true"
	}
	return f
}
