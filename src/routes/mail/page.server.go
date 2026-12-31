// Package mailapp is the mail app: a full-screen page of its own.
package mailapp

import (
	"encoding/json"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/Unfield/Tern/accounts"
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type User struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// Prefs are the reader's appearance settings, kept in a cookie so the page
// renders in them from the first byte.
type Prefs struct {
	Mode    string   `json:"mode"`
	Preset  string   `json:"preset"`
	Accent  string   `json:"accent"`
	Density string   `json:"density"`
	Layout  string   `json:"layout"`
	Threads bool     `json:"threads"`
	RTL     bool     `json:"rtl"`
	ListW   int      `json:"listW"`
	ListH   int      `json:"listH"`
	Rail    bool     `json:"rail"`
	Images  []string `json:"images"`
	Labels  []Label  `json:"labels"`
	Notify  bool     `json:"notify"`
	// The mailbox and calendar last used: new messages and events start
	// there.
	LastAccount  int64  `json:"lastAccount,omitempty"`
	LastCalendar string `json:"lastCalendar,omitempty"`
	// The main mailbox, and the folders kept at the top of the sidebar.
	Primary   int64      `json:"primary,omitempty"`
	Favorites []Favorite `json:"favorites,omitempty"`
	// The reply buttons answer everyone; the text style messages are
	// written in (sans, serif or mono; small or large).
	ReplyAll  bool   `json:"replyAll,omitempty"`
	WriteFont string `json:"writeFont,omitempty"`
	WriteSize string `json:"writeSize,omitempty"`
	// How large messages are shown: small, large or huge.
	ReadSize string `json:"readSize,omitempty"`
	// Seconds Undo can still stop a sent message; where the reader goes
	// after a conversation is archived; the last searches.
	UndoSend       *int     `json:"undoSend,omitempty"`
	Advance        string   `json:"advance,omitempty"`
	RecentSearches []string `json:"recentSearches,omitempty"`
	// Searches kept in the sidebar.
	Searches []SavedSearch `json:"searches,omitempty"`
	// The inbox in tabs (on unless turned off), and the newsletters left
	// from Manage subscriptions.
	Tabs *bool `json:"tabs,omitempty"`
	// Senders the user put in a tab of the inbox: its name by address.
	SenderTabs map[string]string `json:"senderTabs,omitempty"`
	// How the user has calendars in Petrel: their colours and names.
	Calendars map[string]app.CalendarLook `json:"calendars,omitempty"`
	// Apart are contacts that looked like one person and aren't.
	Apart        []string `json:"apart,omitempty"`
	Unsubscribed []string `json:"unsubscribed,omitempty"`
	// Working hours, for Share availability.
	WorkStart *int `json:"workStart,omitempty"`
	WorkEnd   *int `json:"workEnd,omitempty"`
	// The days worked, 0 Monday to 6 Sunday.
	WorkDays []int `json:"workDays,omitempty"`
	// The month in the calendar shows these days only.
	MonthWorkDays bool `json:"monthWorkDays,omitempty"`
	// Seconds an open message waits before it's read; -1 never.
	MarkRead *int `json:"markRead,omitempty"`
	// One-click actions, as Outlook's Quick Steps.
	QuickSteps []QuickStep `json:"quickSteps,omitempty"`
	// People whose mail stands out, and whether only theirs is notified of.
	VIPs    []app.VIP `json:"vips,omitempty"`
	VIPOnly bool      `json:"vipOnly,omitempty"`
	// Gmail's nudges on unanswered mail (on unless turned off).
	Nudges *bool `json:"nudges,omitempty"`
	// Colours for mail in the list, as Outlook's conditional formatting.
	Highlights []Highlight `json:"highlights,omitempty"`
	// New events: how many minutes they take, whether they end a little
	// early, and how many minutes before they remind of themselves (-1 never).
	EventMinutes  int  `json:"eventMinutes,omitempty"`
	EventEarly    bool `json:"eventEarly,omitempty"`
	EventReminder *int `json:"eventReminder,omitempty"`
	// Lines of a message in the list, 0 to 3, and a copy to oneself of what
	// one writes, on cc or bcc.
	PreviewLines *int   `json:"previewLines,omitempty"`
	CopyMe       string `json:"copyMe,omitempty"`
	// Whose public holidays the calendar shows: a country, or a German state.
	Holidays string `json:"holidays,omitempty"`
	// 12 or 24 hours, and a week's first day (0 Sunday, 1 Monday, 6 Saturday);
	// unset as the language has them.
	Clock     string `json:"clock,omitempty"`
	WeekStart *int   `json:"weekStart,omitempty"`
	// Single keys such as E and R do nothing.
	KeysOff bool `json:"keysOff,omitempty"`
	// Keys of the user's own for what single keys do, by their names in keymap.ts.
	Keys map[string]string `json:"keys,omitempty"`
	// A second time zone beside the calendar's hours, as Outlook shows (IANA name).
	Zone2 string `json:"zone2,omitempty"`
	// What swiping a row does on a phone: archive, trash, read, star or none.
	SwipeRight string `json:"swipeRight,omitempty"`
	SwipeLeft  string `json:"swipeLeft,omitempty"`
}

// Highlight colours messages from a sender, with words in the subject, or
// sent to the user directly.
type Highlight struct {
	Color   string `json:"color"`
	From    string `json:"from,omitempty"`
	Subject string `json:"subject,omitempty"`
	ToMe    bool   `json:"toMe,omitempty"`
}

// QuickStep marks conversations read, starred or labelled, then moves them.
type QuickStep struct {
	Name  string `json:"name"`
	Read  bool   `json:"read,omitempty"`
	Star  bool   `json:"star,omitempty"`
	Label string `json:"label,omitempty"`
	Move  string `json:"move,omitempty"`
}

// Favorite is a folder kept in Favorites: F a role, label or folder ID, A a
// mailbox's ID or "all".
type Favorite struct {
	F string          `json:"f"`
	A json.RawMessage `json:"a"`
}

// SavedSearch is a search kept in the sidebar: Q in A, a mailbox's ID or "all".
type SavedSearch struct {
	Name string          `json:"name"`
	Q    string          `json:"q"`
	A    json.RawMessage `json:"a"`
}

type Label struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

type Page struct {
	User     User              `json:"user"`
	Accounts []app.MailAccount `json:"accounts"`
	Prefs    Prefs             `json:"prefs"`
	// NewPrefs: none are saved yet, so the first change saves them all.
	NewPrefs bool `json:"newPrefs,omitempty"`
	// Apps: the provider's other apps for the switcher (PETREL_APPS).
	Apps []app.AppLink `json:"apps"`
	// Files: the provider's file picker (PETREL_FILES), or nil.
	Files *app.AppLink `json:"files,omitempty"`
	// Solo: a window with one conversation (?window=1).
	Solo bool `json:"solo"`
	// Write: that window has a message being written instead (&write=…).
	Write string `json:"write,omitempty"`
}

var holidayRegion = regexp.MustCompile(`^(at|ch|us|gb|de(-(bw|by|be|bb|hb|hh|he|mv|ni|nw|rp|sl|sn|st|sh|th))?)$`)

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func oneOf(v string, allowed ...string) string {
	for _, a := range allowed {
		if v == a {
			return v
		}
	}
	return allowed[0]
}

// readPrefs takes the user's saved preferences, then this browser's
// cookie for the appearance (the most recent choice on this device).
func readPrefs(ctx *kit.Ctx, userID int64) Prefs {
	p := Prefs{Threads: true, ListW: 420, ListH: 44, Images: []string{},
		Labels: []Label{{"Work", "#3b82f6"}, {"Personal", "#e64980"}}}
	if saved := app.Current.Mail.Prefs(ctx, userID); saved != "" {
		_ = json.Unmarshal([]byte(saved), &p)
	}
	if c, ok := ctx.Cookie("petrel_prefs"); ok {
		if raw, err := url.QueryUnescape(c); err == nil {
			_ = json.Unmarshal([]byte(raw), &p)
		}
	}
	// The theme shared with other apps wins (PETREL_SHARED_THEME_COOKIE).
	if v := app.Current.Shared.Theme(ctx); v != "" {
		p.Mode = v
	}
	if p.ReadSize != "small" && p.ReadSize != "large" && p.ReadSize != "huge" {
		p.ReadSize = ""
	}
	p.Mode = oneOf(p.Mode, "system", "light", "dark")
	p.Preset = oneOf(p.Preset, "slate", "paper", "fjord", "contrast")
	p.Density = oneOf(p.Density, "comfortable", "compact", "spacious")
	p.Layout = oneOf(p.Layout, "right", "below", "off")
	if !hexColor.MatchString(p.Accent) {
		p.Accent = "#3b6cf6"
	}
	p.ListW = min(max(p.ListW, 300), 900)
	p.ListH = min(max(p.ListH, 22), 75)
	maps.DeleteFunc(p.Keys, func(name, key string) bool { return len(name) > 20 || utf8.RuneCountInString(key) != 1 })
	if p.Images == nil {
		p.Images = []string{}
	}
	if p.Labels == nil {
		p.Labels = []Label{}
	}
	hl := p.Highlights[:0]
	for _, h := range p.Highlights {
		if hexColor.MatchString(h.Color) && len(hl) < 50 {
			hl = append(hl, h)
		}
	}
	p.Highlights = hl
	slices.Sort(p.WorkDays)
	p.WorkDays = slices.Compact(slices.DeleteFunc(p.WorkDays, func(d int) bool { return d < 0 || d > 6 }))
	if p.EventMinutes < 0 || p.EventMinutes > 24*60 {
		p.EventMinutes = 0
	}
	if n := p.EventReminder; n != nil && (*n < -1 || *n > 4*7*24*60) {
		p.EventReminder = nil
	}
	if n := p.PreviewLines; n != nil && (*n < 0 || *n > 3) {
		p.PreviewLines = nil
	}
	if p.CopyMe != "cc" && p.CopyMe != "bcc" {
		p.CopyMe = ""
	}
	if !holidayRegion.MatchString(p.Holidays) {
		p.Holidays = ""
	}
	if p.Clock != "12" && p.Clock != "24" {
		p.Clock = ""
	}
	if n := p.WeekStart; n != nil && *n != 0 && *n != 1 && *n != 6 {
		p.WeekStart = nil
	}
	if p.Zone2 != "" {
		if _, err := time.LoadLocation(p.Zone2); err != nil || len(p.Zone2) > 64 || p.Zone2 == "Local" {
			p.Zone2 = ""
		}
	}
	for i := range p.Labels {
		if !hexColor.MatchString(p.Labels[i].Color) {
			p.Labels[i].Color = "#7d8798"
		}
	}
	return p
}

func Load(ctx *kit.Ctx) (Page, error) {
	u := accounts.Current(ctx)
	// Mailboxes added or removed in keel show up here.
	app.Current.Mail.SyncKeelSoon(ctx, u.ID)
	list, err := app.Current.Mail.List(ctx, u.ID)
	if err != nil {
		return Page{}, err
	}
	return Page{User: User{Name: u.Name, Email: u.Email}, Accounts: list, Prefs: readPrefs(ctx, u.ID), NewPrefs: app.Current.Mail.Prefs(ctx, u.ID) == "", Apps: app.Current.Apps, Files: app.Current.Files,
		Solo: len(list) > 0 && ctx.Request.URL.Query().Get("window") == "1", Write: ctx.Request.URL.Query().Get("write")}, nil
}
