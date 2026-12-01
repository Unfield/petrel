package mail

import (
	"html"
	"regexp"
	"strings"
	"sync"

	"github.com/microcosm-cc/bluemonday"
)

// Mail's HTML is written by strangers. Petrel cleans it here (no scripts,
// forms, frames or event handlers) and the browser shows it in a sandboxed
// frame with its own Content-Security-Policy, which also keeps remote
// images, and the trackers in them, from loading until the reader allows them.

var (
	policyOnce sync.Once
	policy     *bluemonday.Policy
)

func htmlPolicy() *bluemonday.Policy {
	policyOnce.Do(func() {
		p := bluemonday.UGCPolicy()
		p.AllowElements("font", "center", "span", "div", "small", "big", "u", "s", "strike", "hr")
		p.AllowAttrs("style", "class", "align", "valign", "width", "height", "bgcolor", "border",
			"cellpadding", "cellspacing", "color", "face", "size", "dir", "background").Globally()
		p.AllowUnsafe(false)
		p.AllowURLSchemes("http", "https", "mailto", "cid", "tel")
		p.AllowDataURIImages()
		p.RequireNoFollowOnLinks(true)
		p.AddTargetBlankToFullyQualifiedLinks(true)
		p.RequireNoReferrerOnLinks(true)
		policy = p
	})
	return policy
}

var reRemote = regexp.MustCompile(`(?i)(src|background)\s*=\s*["']?\s*(https?:)?//|url\(\s*['"]?\s*(https?:)?//`)

// Body is a message's content, ready to show.
type Body struct {
	HTML      string `json:"html"`
	Plain     bool   `json:"plain"`
	HasRemote bool   `json:"hasRemote"`
}

// Clean makes a message's body safe to show. Plain text becomes HTML with
// its links made clickable.
func Clean(m *Message) Body {
	if strings.TrimSpace(m.HTML) != "" {
		out := htmlPolicy().Sanitize(m.HTML)
		return Body{HTML: out, HasRemote: reRemote.MatchString(out)}
	}
	return Body{HTML: textToHTML(m.Text), Plain: true}
}

var reLink = regexp.MustCompile(`https?://[^\s<>"']+[^\s<>"'.,;:!?)\]]`)

func textToHTML(s string) string {
	var b strings.Builder
	quote := 0
	for _, line := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		level := 0
		for strings.HasPrefix(line, ">") {
			level++
			line = strings.TrimPrefix(strings.TrimPrefix(line, ">"), " ")
		}
		for quote < level {
			b.WriteString("<blockquote>")
			quote++
		}
		for quote > level {
			b.WriteString("</blockquote>")
			quote--
		}
		esc := html.EscapeString(line)
		esc = reLink.ReplaceAllStringFunc(esc, func(u string) string {
			return `<a href="` + u + `" target="_blank" rel="noopener noreferrer nofollow">` + u + `</a>`
		})
		b.WriteString(esc)
		b.WriteString("<br>")
	}
	for ; quote > 0; quote-- {
		b.WriteString("</blockquote>")
	}
	return `<div class="petrel-plain">` + b.String() + `</div>`
}

// CleanFragment sanitizes HTML a user wrote for Petrel to send, such as a
// signature: formatting, links, images, tables and simple inline styles,
// nothing that runs or loads.
func CleanFragment(html string) string {
	return fragmentPolicy().Sanitize(html)
}

var (
	fragmentOnce sync.Once
	fragment     *bluemonday.Policy
)

// Inline style values a signature may use. None of them allow "(" except
// rgb() colours, so url() and expression() can't get through.
var (
	cssColor  = `(?:#[0-9a-fA-F]{3,8}|[a-zA-Z]+|rgba?\(\s*[0-9.%]+(?:\s*[,/]?\s*[0-9.%]+){2,3}\s*\))`
	cssLen    = `(?:-?[0-9.]+(?:px|em|rem|pt|%)?|auto)`
	reColor   = regexp.MustCompile(`^` + cssColor + `$`)
	reLens    = regexp.MustCompile(`^` + cssLen + `(?:\s+` + cssLen + `){0,3}$`)
	reLen     = regexp.MustCompile(`^(?:` + cssLen + `|normal|small|medium|large|x-small|x-large|smaller|larger)$`)
	reBorder  = regexp.MustCompile(`^(?:(?:[0-9.]+(?:px|em|pt)?|` + cssColor + `)\s*){1,3}$`)
	reFont    = regexp.MustCompile(`^[a-zA-Z0-9 ,'"\-]+$`)
	reWeight  = regexp.MustCompile(`^(?:normal|bold|bolder|lighter|[1-9]00)$`)
	reFStyle  = regexp.MustCompile(`^(?:normal|italic|oblique)$`)
	reAlign   = regexp.MustCompile(`^(?:left|right|center|justify|start|end)$`)
	reDeco    = regexp.MustCompile(`^(?:none|underline|line-through|overline)$`)
	reVAlign  = regexp.MustCompile(`^(?:top|middle|bottom|baseline|text-top|text-bottom|sub|super)$`)
	reCollaps = regexp.MustCompile(`^(?:collapse|separate)$`)
	reDisplay = regexp.MustCompile(`^(?:block|inline|inline-block)$`)
)

func fragmentPolicy() *bluemonday.Policy {
	fragmentOnce.Do(func() {
		p := bluemonday.UGCPolicy()
		p.AllowElements("span", "div", "u", "s", "hr")
		p.AllowAttrs("cellpadding", "cellspacing", "border", "valign", "align", "width", "height").
			OnElements("table", "tr", "td", "th")
		p.AllowAttrs("width", "height").OnElements("img")
		p.AllowStyles("color", "background-color").Matching(reColor).Globally()
		p.AllowStyles("font-size", "line-height").Matching(reLen).Globally()
		p.AllowStyles("padding", "padding-top", "padding-right", "padding-bottom", "padding-left",
			"margin", "margin-top", "margin-right", "margin-bottom", "margin-left",
			"width", "height", "border-radius").Matching(reLens).Globally()
		p.AllowStyles("border", "border-top", "border-right", "border-bottom", "border-left").Matching(reBorder).Globally()
		p.AllowStyles("font-family").Matching(reFont).Globally()
		p.AllowStyles("font-weight").Matching(reWeight).Globally()
		p.AllowStyles("font-style").Matching(reFStyle).Globally()
		p.AllowStyles("text-align").Matching(reAlign).Globally()
		p.AllowStyles("text-decoration").Matching(reDeco).Globally()
		p.AllowStyles("vertical-align").Matching(reVAlign).Globally()
		p.AllowStyles("border-collapse").Matching(reCollaps).Globally()
		p.AllowStyles("display").Matching(reDisplay).Globally()
		p.AllowURLSchemes("http", "https", "mailto", "tel")
		// Signatures copied from other mail apps embed their logos.
		p.AllowDataURIImages()
		fragment = p
	})
	return fragment
}
