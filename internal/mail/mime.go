package mail

import (
	"bytes"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"github.com/emersion/go-message/textproto"
	"html"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/emersion/go-message"
	"github.com/emersion/go-message/charset" // decodes every charset mail uses
	gomail "github.com/emersion/go-message/mail"
)

// parsed is what Petrel reads from a raw message.
type parsed struct {
	header      gomail.Header
	text, html  string
	reaction    string  // the emoji, if it is an emoji reaction
	partial     bool    // it has more parts than are read
	receipt     bool    // a read receipt: it says the message was displayed
	bounce      *Bounce // a delivery report: whom a message didn't reach
	attachments []Attachment
	parts       map[string]*partRef
	paths       map[string][]int // where each attachment is in the message
}

type partRef struct {
	att  Attachment
	body []byte
}

const maxPart = 25 << 20 // the largest part read into memory

// Beyond these a message was made to be slow to read: the rest is left out.
const (
	maxParts = 1000
	maxDepth = 50 // parts in parts
)

var errTooMany = errors.New("mail: too many parts")

// parse reads a raw message. A truncated message (a preview's first few
// kilobytes) parses as far as it goes.
func parse(r io.Reader, keepBodies bool) (*parsed, error) {
	e, err := message.Read(r)
	if e == nil {
		return nil, err
	}
	e = repaired(e)
	p := &parsed{header: gomail.Header{Header: e.Header}, parts: map[string]*partRef{}, paths: map[string][]int{}}
	n, none := 0, unnamed{}
	// A message can come in pieces, such as text, a photo and more text: all
	// of it is read, not only up to the photo.
	var either [][]int // the multipart/alternative parts
	var pieces []piece
	var texts []string
	seen := 0
	_ = e.Walk(func(path []int, part *message.Entity, err error) error {
		if seen++; seen > maxParts || len(path) > maxDepth {
			p.partial = true
			return errTooMany
		}
		if part == nil || (err != nil && !message.IsUnknownCharset(err) && !message.IsUnknownEncoding(err)) {
			return nil
		}
		ct, params, broken := part.Header.ContentType()
		if broken != nil || (ct != "" && !strings.Contains(ct, "/")) {
			ct, params = mediaType(part.Header.Get("Content-Type"))
		}
		if strings.HasPrefix(ct, "multipart/") {
			if ct == "multipart/alternative" {
				either = append(either, slices.Clone(path))
			}
			return nil
		}
		if ct == ampType {
			return nil
		}
		disp, dparams, err := part.Header.ContentDisposition()
		if err != nil {
			disp, dparams = headerValue(part.Header.Get("Content-Disposition"))
		}
		name := dparams["filename"]
		if name == "" {
			name = params["name"]
		}
		name = decodeText(name, "")
		inEither := slices.ContainsFunc(either, func(a []int) bool { return len(a) <= len(path) && slices.Equal(a, path[:len(a)]) })
		// The text itself can have a name too: it is what comes first.
		first := len(path) == 0 || path[len(path)-1] == 0 || inEither
		isText := disp != "attachment" && ((isPlain(ct) && name == "") || ct == "text/html" && name == "" || (ct == "text/plain" || ct == "text/html") && first)
		body, _ := io.ReadAll(io.LimitReader(part.Body, maxPart))
		if isText {
			if cs := params["charset"]; broken != nil && cs != "" {
				// Not decoded yet, as its header couldn't be read.
				if cr, err := charset.Reader(cs, bytes.NewReader(body)); err == nil {
					body, _ = io.ReadAll(cr)
				}
			}
			s := decodeText(string(body), ct)
			if ct == "text/html" {
				pieces = append(pieces, piece{s, true})
				return nil
			}
			s = flowed(s, params)
			texts = append(texts, s)
			// In an alternative, the HTML says the same.
			if !inEither {
				pieces = append(pieces, piece{s, false})
			}
			return nil
		}
		if ct == ReactionType {
			p.reaction = reactionOf(body)
			return nil
		}
		if ct == "message/disposition-notification" || ct == "message/global-disposition-notification" {
			p.receipt = displayed(body)
			return nil
		}
		if isDeliveryStatus(ct) {
			p.bounce = bounceOf(body)
			return nil
		}
		if p.bounce != nil && isReturned(ct) && p.bounce.Original == "" {
			p.bounce.Original = returnedID(body)
		}
		if p.bounce != nil && onlyHeaders(ct) {
			return nil
		}
		if ct == "application/pgp-signature" && name == "" {
			return nil
		}
		n++
		id := strconv.Itoa(n)
		cid := strings.Trim(part.Header.Get("Content-Id"), "<> ")
		inline := disp == "inline" || (cid != "" && disp != "attachment")
		if name = strings.TrimSpace(name); name == "" {
			if inline {
				name = unnamed{}.name(ct)
			} else {
				name = none.name(ct)
			}
		}
		a := Attachment{ID: id, Name: name, Type: ct, Size: int64(len(body)), CID: cid, Inline: inline}
		p.attachments = append(p.attachments, a)
		p.paths[id] = slices.Clone(path)
		if keepBodies {
			p.parts[id] = &partRef{att: a, body: body}
		}
		return nil
	})
	p.html, p.text = joinHTML(pieces), joinText(texts...)
	return p, nil
}

// ampType is a copy of the message for AMP readers: no text to show, and no
// file either.
const ampType = "text/x-amp-html"

// piece is a part of a message's text.
type piece struct {
	s    string
	html bool
}

// joinHTML puts the pieces of a message with HTML in it together; without
// any it is "".
func joinHTML(pieces []piece) string {
	if !slices.ContainsFunc(pieces, func(p piece) bool { return p.html }) {
		return ""
	}
	var b strings.Builder
	for _, p := range pieces {
		switch {
		case p.html:
			b.WriteString(p.s)
		case strings.TrimSpace(p.s) != "":
			b.WriteString("<div>" + strings.ReplaceAll(html.EscapeString(strings.TrimSpace(p.s)), "\n", "<br>") + "</div>")
		}
	}
	return b.String()
}

func joinText(texts ...string) string {
	var b strings.Builder
	last := ""
	for _, s := range texts {
		if s == "" {
			continue
		}
		if last != "" && !strings.HasSuffix(last, "\n") {
			b.WriteByte('\n')
		}
		b.WriteString(s)
		last = s
	}
	return b.String()
}

// inText reports whether a part is taken for something the text shows,
// rather than a file. Only a picture with a Content-ID can be: other
// programs mark photos and documents as inline too, and nothing in the text
// tells of those.
func inText(typ, name, cid, disposition string) bool {
	inline := strings.EqualFold(disposition, "inline") || (cid != "" && disposition == "")
	return inline && (name == "" || (cid != "" && strings.HasPrefix(strings.ToLower(typ), "image/")))
}

// repaired makes a message readable whose Content-Type breaks the rules, so
// that its parts are found.
func repaired(e *message.Entity) *message.Entity {
	ct, params, err := e.Header.ContentType()
	if err != nil {
		ct, params = mediaType(e.Header.Get("Content-Type"))
	}
	if !strings.HasPrefix(ct, "multipart/") || (err == nil && params["boundary"] != "") {
		return e
	}
	h := e.Header.Copy()
	h.Del("Content-Transfer-Encoding") // decoded already
	if params["boundary"] == "" {      // no parts to be told apart
		h.SetContentType("text/plain", nil)
	} else {
		h.SetContentType(ct, map[string]string{"boundary": params["boundary"]})
	}
	if out, _ := message.New(h, e.Body); out != nil {
		return out
	}
	return e
}

// subjectOf reads a subject, also one that was sent as it is.
func subjectOf(h gomail.Header) string {
	s, err := h.Subject()
	if err != nil {
		s = h.Get("Subject")
	}
	return decodeText(s, "")
}

func addresses(h gomail.Header, key string) []Address {
	list, err := h.AddressList(key)
	if err != nil {
		// A malformed header: keep what can be read.
		raw := h.Get(key)
		if list := looseAddresses(raw); len(list) > 0 {
			return list
		}
		if raw == "" {
			return []Address{}
		}
		return []Address{{Email: strings.TrimSpace(raw)}}
	}
	out := make([]Address, 0, len(list))
	for _, a := range list {
		out = append(out, Address{Name: decodeText(a.Name, ""), Email: a.Address})
	}
	return out
}

func msgIDs(h gomail.Header, key string) []string {
	ids, _ := h.MsgIDList(key)
	return ids
}

// threadRoot is the Message-ID of a conversation's first message.
func threadRoot(messageID, inReplyTo string, references []string) string {
	if len(references) > 0 {
		return references[0]
	}
	if inReplyTo != "" {
		return inReplyTo
	}
	return messageID
}

// threadOf picks a thread key from the headers: the conversation's first
// message, as References lists it. Replies in one conversation share it.
func threadOf(messageID, inReplyTo string, references []string) string {
	root := threadRoot(messageID, inReplyTo, references)
	root = strings.Trim(strings.ToLower(root), "<> ")
	if root == "" {
		return ""
	}
	sum := sha1.Sum([]byte(root))
	return hex.EncodeToString(sum[:8])
}

var (
	// What isn't text, also where only the start of a message is here and
	// its end is missing.
	reTags   = regexp.MustCompile(`(?is)<!--.*?(?:-->|$)|<script\b.*?(?:</script>|$)|<style\b.*?(?:</style>|$)|<title\b.*?(?:</title>|$)|<[^>]+>|<[a-z/!][^>]*$`)
	reSpaces = regexp.MustCompile(`\s+`)
	reQuote  = regexp.MustCompile(`(?m)^>.*$`)
)

var (
	reQuoteMark = regexp.MustCompile(`(?m)^[> ]*>[ ]?`)
	reLinkTo    = regexp.MustCompile(`(\S)[ \t\r\n]*<(?:https?://|mailto:|tel:)[^>\s]*>`)
)

// preview is a message's first words, as plain text.
func preview(text, htmlBody string, n int) string {
	s := text
	if strings.TrimSpace(s) == "" {
		s = html.UnescapeString(reTags.ReplaceAllString(htmlBody, " "))
	}
	// What the message quotes only when there's nothing else, and not the
	// addresses behind the words of links.
	if own := reQuote.ReplaceAllString(s, ""); strings.TrimSpace(own) != "" {
		s = own
	} else {
		s = reQuoteMark.ReplaceAllString(s, "")
	}
	if bare := reLinkTo.ReplaceAllString(s, "$1"); strings.TrimSpace(bare) != "" {
		s = bare
	}
	s = strings.TrimSpace(reSpaces.ReplaceAllString(s, " "))
	if utf8.RuneCountInString(s) > n {
		r := []rune(s)
		s = string(r[:n])
	}
	return s
}

var (
	// Where mail apps start what they quote: Gmail, Outlook, Apple Mail and
	// Thunderbird, Yahoo.
	reQuoteHTML = regexp.MustCompile(`(?is)<(?:div|blockquote|span)[^>]*(?:gmail_quote|moz-cite-prefix|yahoo_quoted|id="?(?:divRplyFwdMsg|appendonsend)|type="?cite|name="?messageReplySection)`)
	// The line before a quote, and Outlook's in plain text.
	reWrote    = regexp.MustCompile(`(?i)(?:^|\s)(?:On|Am)\s[^:]{0,24}\d{1,2}.{0,120}?\s(?:wrote|schrieb)\b.{0,100}?:(?:\s|$)`)
	reOriginal = regexp.MustCompile(`(?i)-{3,}\s*(?:Original Message|Urspr\x{fc}ngliche Nachricht)\s*-{3,}`)
)

// listPreview is a preview for the list: what the message itself says, not
// what it quotes, unless that's all there is.
func listPreview(text, htmlBody string, n int) string {
	if strings.TrimSpace(text) == "" {
		if at := reQuoteHTML.FindStringIndex(htmlBody); at != nil && preview("", htmlBody[:at[0]], n) != "" {
			htmlBody = htmlBody[:at[0]]
		}
	}
	s := preview(text, htmlBody, 4*n)
	for _, re := range []*regexp.Regexp{reWrote, reOriginal} {
		if at := re.FindStringIndex(s); at != nil && strings.TrimSpace(s[:at[0]]) != "" {
			s = strings.TrimSpace(s[:at[0]])
		}
	}
	return preview(s, "", n)
}

func hasAttachments(h gomail.Header) bool {
	ct, _, _ := h.ContentType()
	return ct == "multipart/mixed"
}

// build writes an outgoing message as MIME: text and HTML alternatives.
func build(m Outgoing, hostname string) ([]byte, string, error) {
	var h gomail.Header
	h.SetDate(time.Now())
	h.SetSubject(m.Subject)
	h.SetAddressList("From", toMail([]Address{m.From}))
	if len(m.ReplyTo) > 0 {
		h.SetAddressList("Reply-To", toMail(m.ReplyTo))
	}
	if len(m.To) > 0 {
		h.SetAddressList("To", toMail(m.To))
	}
	if len(m.Cc) > 0 {
		h.SetAddressList("Cc", toMail(m.Cc))
	}
	if id := strings.Trim(m.MessageID, "<> "); id != "" {
		h.SetMessageID(id)
	} else if err := h.GenerateMessageIDWithHostname(hostname); err != nil {
		return nil, "", err
	}
	id, _ := h.MessageID()
	if m.InReplyTo != "" {
		h.SetMsgIDList("In-Reply-To", []string{strings.Trim(m.InReplyTo, "<>")})
	}
	if len(m.References) > 0 {
		h.SetMsgIDList("References", m.References)
	}
	h.Set("User-Agent", "Petrel")
	for k, v := range m.Headers {
		h.Set(k, v)
	}
	var buf bytes.Buffer
	if m.Seal == nil && m.Sealed == nil {
		buf.Grow(sizeOf(m))
		if err := writeContent(&buf, h, m); err != nil {
			return nil, "", err
		}
		return buf.Bytes(), id, nil
	}
	// PGP/MIME: the content as an entity of its own, sealed, under the
	// message's header.
	if err := PreSeal(&m); err != nil {
		return nil, "", err
	}
	ct, params, body := m.Sealed.ContentType, m.Sealed.Params, m.Sealed.Body
	h.SetContentType(ct, params)
	h.Set("MIME-Version", "1.0")
	if err := textproto.WriteHeader(&buf, h.Header.Header); err != nil {
		return nil, "", err
	}
	buf.Write(body)
	return buf.Bytes(), id, nil
}

// sizeOf is about how large m gets as MIME, files as base64 in lines of 76.
// A buffer that starts so large doesn't take up several times that on the
// way there.
func sizeOf(m Outgoing) int {
	n := 8<<10 + (len(m.Text)+len(m.HTML))*5/4
	for _, f := range m.Attachments {
		n += len(f.Data)/3*4/76*78 + 1<<10
	}
	return n
}

// writeContent writes a message's text, HTML and attachments under h:
// multipart/mixed around the attachments, multipart/related around the
// images the HTML shows, and multipart/alternative for text and HTML.
// PreSeal runs Seal now, keeping what it made in Sealed, so the message can
// be sent later without it.
func PreSeal(m *Outgoing) error {
	if m.Seal == nil {
		return nil
	}
	var entity bytes.Buffer
	entity.Grow(sizeOf(*m))
	if err := writeContent(&entity, gomail.Header{}, *m); err != nil {
		return err
	}
	ct, params, body, err := m.Seal(entity.Bytes())
	if err != nil {
		return err
	}
	m.Sealed, m.Seal = &Sealed{ContentType: ct, Params: params, Body: body}, nil
	return nil
}

func writeContent(buf *bytes.Buffer, h gomail.Header, m Outgoing) error {
	if m.Displayed != "" {
		return writeReceipt(buf, h, m)
	}
	var files, inline []File
	for _, f := range m.Attachments {
		if f.CID != "" && m.HTML != "" {
			inline = append(inline, f)
		} else {
			files = append(files, f)
		}
	}
	var parent *message.Writer
	open := func(hdr message.Header) (*message.Writer, error) {
		if parent == nil {
			return message.CreateWriter(buf, hdr)
		}
		return parent.CreatePart(hdr)
	}
	hdr := h.Header
	var mixed, related *message.Writer
	var err error
	if len(files) > 0 {
		hdr.SetContentType("multipart/mixed", nil)
		if mixed, err = open(hdr); err != nil {
			return err
		}
		parent, hdr = mixed, message.Header{}
	}
	if len(inline) > 0 {
		hdr.SetContentType("multipart/related", map[string]string{"type": "multipart/alternative"})
		if related, err = open(hdr); err != nil {
			return err
		}
		parent, hdr = related, message.Header{}
	}
	hdr.SetContentType("multipart/alternative", nil)
	alt, err := open(hdr)
	if err != nil {
		return err
	}
	text := m.Text
	if text == "" {
		text = preview("", m.HTML, 1<<20)
	}
	if err := writePart(alt, "text/plain", text); err != nil {
		return err
	}
	if m.HTML != "" {
		if err := writePart(alt, "text/html", m.HTML); err != nil {
			return err
		}
	}
	if m.Reaction != "" {
		var ph gomail.InlineHeader
		ph.SetContentType(ReactionType, map[string]string{"charset": "utf-8"})
		if err := writeBody(alt, ph.Header, reactionPart(m.Reaction)); err != nil {
			return err
		}
	}
	if m.Calendar != nil {
		var ph gomail.InlineHeader
		ph.SetContentType("text/calendar", map[string]string{"charset": "utf-8", "method": m.CalendarMethod})
		// iCalendar folds its lines short: sent as it is, as calendars expect.
		ph.Set("Content-Transfer-Encoding", "8bit")
		if err := writeBody(alt, ph.Header, m.Calendar); err != nil {
			return err
		}
	}
	if err := alt.Close(); err != nil {
		return err
	}
	for _, f := range inline {
		var ih message.Header
		ih.SetContentType(f.Type, nil)
		ih.Set("Content-Transfer-Encoding", "base64")
		ih.Set("Content-ID", "<"+f.CID+">")
		ih.SetContentDisposition("inline", map[string]string{"filename": f.Name})
		if err := writeBody(related, ih, f.Data); err != nil {
			return err
		}
	}
	if related != nil {
		if err := related.Close(); err != nil {
			return err
		}
	}
	for _, f := range files {
		var ah gomail.AttachmentHeader
		typ := f.Type
		if typ == "" {
			typ = "application/octet-stream"
		}
		ah.SetContentType(typ, nil)
		ah.SetFilename(f.Name)
		ah.Set("Content-Transfer-Encoding", attachmentEncoding(typ, f.Data))
		if err := writeBody(mixed, ah.Header, f.Data); err != nil {
			return err
		}
	}
	if mixed != nil {
		return mixed.Close()
	}
	return nil
}

func writePart(w *message.Writer, typ, body string) error {
	var ph message.Header
	ph.SetContentType(typ, map[string]string{"charset": "utf-8"})
	ph.Set("Content-Transfer-Encoding", "quoted-printable")
	return writeBody(w, ph, []byte(body))
}

func writeBody(w *message.Writer, hdr message.Header, body []byte) error {
	pw, err := w.CreatePart(hdr)
	if err != nil {
		return err
	}
	if _, err := pw.Write(body); err != nil {
		return err
	}
	return pw.Close()
}

var reDataImage = regexp.MustCompile(`(?i)\bsrc\s*=\s*(["'])data:(image/(?:png|jpe?g|gif|webp));base64,([A-Za-z0-9+/=\s]+)(["'])`)

// InlineImages moves the images embedded in htmlBody as data: URIs, such as a
// signature's logo, into images of their own that the HTML refers to by
// cid:, because Gmail and Outlook don't show data: images.
func InlineImages(htmlBody, from string) (string, []File) {
	domain := domainOf(from)
	var files []File
	seen := map[string]string{}
	out := reDataImage.ReplaceAllStringFunc(htmlBody, func(src string) string {
		g := reDataImage.FindStringSubmatch(src)
		if g[1] != g[4] {
			return src
		}
		data, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(g[3]), ""))
		if err != nil || len(data) == 0 {
			return src
		}
		sum := sha1.Sum(data)
		key := hex.EncodeToString(sum[:8])
		cid, ok := seen[key]
		if !ok {
			cid = "img-" + key + "@" + domain
			seen[key] = cid
			ext := strings.TrimPrefix(strings.ToLower(g[2]), "image/")
			files = append(files, File{Name: "image-" + key + "." + ext, Type: strings.ToLower(g[2]), Data: data, CID: cid})
		}
		return "src=" + g[1] + "cid:" + cid + g[1]
	})
	return out, files
}

func toMail(list []Address) []*gomail.Address {
	out := make([]*gomail.Address, 0, len(list))
	for _, a := range list {
		out = append(out, &gomail.Address{Name: a.Name, Address: a.Email})
	}
	return out
}

func domainOf(email string) string {
	if i := strings.LastIndexByte(email, '@'); i >= 0 {
		return strings.ToLower(email[i+1:])
	}
	return "localhost"
}

// ParseEntity reads a MIME entity, such as a decrypted PGP/MIME message's
// content, as a message's text, HTML and attachments.
func ParseEntity(entity []byte) (html, text string, atts []Attachment, err error) {
	pr, err := parse(bytes.NewReader(entity), false)
	if err != nil {
		return "", "", nil, err
	}
	if pr.attachments == nil {
		pr.attachments = []Attachment{}
	}
	return pr.html, pr.text, pr.attachments, nil
}

// ParseAttached reads a message attached to another (message/rfc822, as
// "forward as attachment" sends it): its headers, text and attachments.
func ParseAttached(entity []byte) (*Message, error) {
	pr, err := parse(bytes.NewReader(entity), false)
	if err != nil {
		return nil, err
	}
	m := &Message{HTML: pr.html, Text: pr.text, Attachments: pr.attachments}
	m.From, m.To, m.Cc = addresses(pr.header, "From"), addresses(pr.header, "To"), addresses(pr.header, "Cc")
	m.Subject, _ = pr.header.Subject()
	m.Date, _ = pr.header.Date()
	if m.Attachments == nil {
		m.Attachments = []Attachment{}
	}
	return m, nil
}

// EntityPart reads one attachment of a MIME entity.
func EntityPart(entity []byte, attID string) (Attachment, []byte, error) {
	pr, err := parse(bytes.NewReader(entity), true)
	if err != nil {
		return Attachment{}, nil, err
	}
	p := findPart(pr, attID)
	if p == nil {
		return Attachment{}, nil, ErrNotFound
	}
	return p.att, p.body, nil
}

// hasPGP reports whether a message is PGP/MIME (its parts give it away) or
// holds inline PGP.
func hasPGP(m *Message) bool {
	for _, a := range m.Attachments {
		switch strings.ToLower(a.Type) {
		case "application/pgp-encrypted", "application/pgp-signature":
			return true
		}
		if strings.EqualFold(a.Name, "encrypted.asc") {
			return true
		}
	}
	for _, s := range []string{m.Text, m.HTML} {
		if strings.Contains(s, "-----BEGIN PGP MESSAGE-----") || strings.Contains(s, "-----BEGIN PGP SIGNED MESSAGE-----") {
			return true
		}
	}
	return false
}

// NewMessageID makes a Message-ID for a message from an address at domain,
// without the angle brackets.
func NewMessageID(domain string) string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	if domain == "" {
		domain = "petrel.invalid"
	}
	return hex.EncodeToString(b) + "@" + domain
}

// attachmentEncoding is base64, except for a forwarded message: RFC 2046
// allows message/rfc822 only as 7bit or 8bit, and mail programs show it as
// a message only then. A line too long for that falls back to base64.
func attachmentEncoding(typ string, data []byte) string {
	if !strings.EqualFold(typ, "message/rfc822") {
		return "base64"
	}
	ascii := true
	for _, line := range bytes.Split(data, []byte("\n")) {
		if len(line) > 998 || bytes.IndexByte(line, 0) >= 0 {
			return "base64"
		}
		for _, c := range line {
			if c >= 0x80 {
				ascii = false
			}
		}
	}
	if ascii {
		return "7bit"
	}
	return "8bit"
}
