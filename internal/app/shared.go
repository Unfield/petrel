package app

import (
	"encoding/json"
	"net/url"
	"os"

	"github.com/Unfield/Tern/kit"
)

// SharedPrefs are cookies a suite of apps on one parent domain shares,
// such as keel's keel_theme and keel_lang on keel.run: the theme and
// language set in one app are the others' too. Off unless configured.
type SharedPrefs struct {
	// ThemeCookie holds light, dark or system; LangCookie a locale such as
	// de. Either may be "" to share only the other.
	ThemeCookie string `json:"theme,omitempty"`
	LangCookie  string `json:"lang,omitempty"`
	// Domain is the parent domain the cookies are written for, such as
	// keel.run; "" writes them for Petrel's host only.
	Domain string `json:"domain,omitempty"`
}

// sharedPrefsFromEnv reads PETREL_SHARED_THEME_COOKIE,
// PETREL_SHARED_LANG_COOKIE and PETREL_SHARED_COOKIE_DOMAIN; nil when no
// cookie is named.
func sharedPrefsFromEnv() *SharedPrefs {
	s := &SharedPrefs{ThemeCookie: os.Getenv("PETREL_SHARED_THEME_COOKIE"), LangCookie: os.Getenv("PETREL_SHARED_LANG_COOKIE"), Domain: os.Getenv("PETREL_SHARED_COOKIE_DOMAIN")}
	if s.ThemeCookie == "" && s.LangCookie == "" {
		return nil
	}
	return s
}

// Theme is the shared theme, or "" when there is none or it says
// something else.
func (s *SharedPrefs) Theme(ctx *kit.Ctx) string {
	if s == nil || s.ThemeCookie == "" {
		return ""
	}
	v, _ := ctx.Cookie(s.ThemeCookie)
	switch v {
	case "light", "dark", "system":
		return v
	}
	return ""
}

// Lang is the shared language, or "".
func (s *SharedPrefs) Lang(ctx *kit.Ctx) string {
	if s == nil || s.LangCookie == "" {
		return ""
	}
	v, _ := ctx.Cookie(s.LangCookie)
	switch v {
	case "de", "en":
		return v
	}
	return ""
}

// Hook makes the shared language the request's, ahead of Petrel's own
// locale cookie and the browser's languages.
func (s *SharedPrefs) Hook(ctx *kit.Ctx) error {
	if l := s.Lang(ctx); l != "" {
		ctx.SetLocale(l)
	}
	return nil
}

// ThemeMode is the user's light, dark or system choice for pages outside
// the mail app: the theme shared with other apps, else the one in the
// prefs cookie (the latest), else the saved one, else system.
func ThemeMode(ctx *kit.Ctx, userID int64) string {
	if v := Current.Shared.Theme(ctx); v != "" {
		return v
	}
	var p struct {
		Mode string `json:"mode"`
	}
	if c, ok := ctx.Cookie("petrel_prefs"); ok {
		if raw, err := url.QueryUnescape(c); err == nil {
			_ = json.Unmarshal([]byte(raw), &p)
		}
	}
	if p.Mode == "" {
		_ = json.Unmarshal([]byte(Current.Mail.Prefs(ctx, userID)), &p)
	}
	switch p.Mode {
	case "light", "dark":
		return p.Mode
	}
	return "system"
}
