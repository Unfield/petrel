package mail

import (
	"bytes"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"
)

// Some programs send a message, or its files, packed in one attachment:
// Outlook in winmail.dat (TNEF), and S/MIME signs by putting everything in
// smime.p7m. What is inside is shown in its place, for every kind of mailbox.
//
// The ID of a file inside is the attachment's and its own: "3~1".
const packSep = "~"

const maxPacked = 4 // containers in containers

// What is unpacked of one message, all its containers together. A small file
// can claim to hold very many; what is beyond stays in the container.
const (
	maxFiles      = 200
	maxContainers = 20
	maxUnpacked   = 2 * maxPart
)

type allowance struct{ files, containers, bytes int }

type openFunc func(id string) (Attachment, io.ReadCloser, error)

// pack is what a container held.
type pack struct {
	html, text string
	whole      bool // it is the message, not only files of it
	partial    bool // there is more in it than can be shown
	files      []partRef
}

func isTNEF(a Attachment) bool {
	t := strings.ToLower(a.Type)
	return t == "application/ms-tnef" || t == "application/vnd.ms-tnef" || strings.EqualFold(a.Name, "winmail.dat")
}

func isSMIME(a Attachment) bool {
	t := strings.ToLower(a.Type)
	return t == "application/pkcs7-mime" || t == "application/x-pkcs7-mime" || (t == "application/octet-stream" && strings.EqualFold(a.Name, "smime.p7m"))
}

// isSMIMESignature: a signature beside the message is nothing to open.
func isSMIMESignature(typ string) bool {
	t := strings.ToLower(typ)
	return t == "application/pkcs7-signature" || t == "application/x-pkcs7-signature"
}

var errEncrypted = errors.New("mail: encrypted with S/MIME")

// openPack reads a container; nil when it is none, or damaged.
func openPack(a Attachment, open openFunc) (*pack, error) {
	if (!isTNEF(a) && !isSMIME(a)) || a.Size > maxPart {
		return nil, nil
	}
	_, rc, err := open(a.ID)
	if err != nil {
		return nil, err
	}
	b, err := io.ReadAll(io.LimitReader(rc, maxPart))
	rc.Close()
	if err != nil {
		return nil, err
	}
	if isTNEF(a) {
		return readTNEF(b), nil
	}
	inner, encrypted := signedContent(b)
	if encrypted {
		return nil, errEncrypted
	}
	if inner == nil {
		return nil, nil
	}
	pr, err := parse(bytes.NewReader(inner), true)
	if err != nil || (pr.html == "" && pr.text == "" && len(pr.attachments) == 0) {
		return nil, nil
	}
	pk := &pack{html: pr.html, text: pr.text, whole: true, partial: pr.partial}
	for _, x := range pr.attachments {
		if len(pk.files) == maxFiles {
			pk.partial = true
			break
		}
		pk.files = append(pk.files, *pr.parts[x.ID])
	}
	return pk, nil
}

func (pk *pack) open(id string) (Attachment, io.ReadCloser, error) {
	cid, byCID := strings.CutPrefix(id, "cid:")
	for _, f := range pk.files {
		if f.att.ID == id || (byCID && f.att.CID == cid) {
			return f.att, io.NopCloser(bytes.NewReader(f.body)), nil
		}
	}
	return Attachment{}, nil, ErrNotFound
}

var reCID = regexp.MustCompile(`(?i)(["'(=\s])cid:([^"'\s>)]+)`)

// unpack puts what a message's containers hold in their place.
func unpack(m *Message, open openFunc) {
	unpackIn(m, open, 0, &allowance{maxFiles, maxContainers, maxUnpacked})
	if m.Preview == "" {
		m.Preview = listPreview(m.Text, m.HTML, 200)
	}
}

func unpackIn(m *Message, open openFunc, depth int, left *allowance) {
	out := make([]Attachment, 0, len(m.Attachments))
	for _, a := range m.Attachments {
		if isSMIMESignature(a.Type) {
			m.SMIMESigned = true
			continue
		}
		if (!isTNEF(a) && !isSMIME(a)) || depth >= maxPacked || left.files <= 0 || left.containers <= 0 || int(a.Size) > left.bytes {
			out = append(out, a)
			continue
		}
		left.containers--
		left.bytes -= int(a.Size)
		pk, err := openPack(a, open)
		if errors.Is(err, errEncrypted) {
			m.SMIMEEncrypted = true
		}
		if pk == nil {
			out = append(out, a)
			continue
		}
		if len(pk.files) > left.files {
			pk.files, pk.partial = pk.files[:left.files], true
		}
		m.SMIMESigned = m.SMIMESigned || isSMIME(a)
		left.files -= len(pk.files)
		inner := &Message{HTML: pk.html, Text: pk.text}
		for _, f := range pk.files {
			inner.Attachments = append(inner.Attachments, f.att)
		}
		unpackIn(inner, pk.open, depth+1, left)
		m.SMIMEEncrypted = m.SMIMEEncrypted || inner.SMIMEEncrypted
		if empty := strings.TrimSpace(m.Text) == "" && strings.TrimSpace(m.HTML) == ""; pk.whole || empty {
			if inner.HTML != "" {
				html := reCID.ReplaceAllString(inner.HTML, "${1}cid:"+strings.ReplaceAll(a.ID, "$", "$$")+packSep+"$2")
				if m.HTML == "" && strings.TrimSpace(m.Text) != "" {
					html = joinHTML([]piece{{m.Text, false}, {html, true}})
				}
				m.HTML += html
			}
			m.Text = joinText(m.Text, inner.Text)
		}
		for _, x := range inner.Attachments {
			x.ID = a.ID + packSep + x.ID
			if x.CID != "" {
				x.CID = a.ID + packSep + x.CID
			}
			out = append(out, x)
		}
		// Kept where something in it isn't shown.
		if pk.partial || (!pk.whole && len(pk.files) == 0 && strings.TrimSpace(m.Text) == "" && strings.TrimSpace(m.HTML) == "") {
			out = append(out, a)
		}
	}
	m.Attachments = out
	if len(out) > 0 {
		m.HasAttachment = m.HasAttachment || slices.ContainsFunc(out, func(a Attachment) bool { return !a.Inline })
	}
}

// openPart opens a file of a message, also one inside a container.
func openPart(id string, open openFunc) (Attachment, io.ReadCloser, error) {
	a, rc, err := open(id)
	if !errors.Is(err, ErrNotFound) {
		return a, rc, err
	}
	full := id
	id, byCID := strings.CutPrefix(id, "cid:")
	for range maxPacked + 1 {
		outer, inner, ok := strings.Cut(id, packSep)
		if !ok {
			return Attachment{}, nil, ErrNotFound
		}
		a, rc, err := open(outer)
		if err != nil {
			return Attachment{}, nil, err
		}
		a.ID = outer
		pk, err := openPack(a, func(string) (Attachment, io.ReadCloser, error) { return a, rc, nil })
		rc.Close()
		if err != nil || pk == nil {
			return Attachment{}, nil, ErrNotFound
		}
		want := inner
		if byCID {
			want = "cid:" + inner
		}
		if a, rc, err := pk.open(want); err == nil {
			a.ID = strings.TrimPrefix(full, "cid:")
			return a, rc, nil
		}
		id, open = inner, pk.open
	}
	return Attachment{}, nil, ErrNotFound
}

// ─── S/MIME ────────────────────────────────────────────

// asn1Element reads one BER element: its tag, its content, and what follows.
// S/MIME of large messages comes with indefinite lengths, which
// encoding/asn1 doesn't read.
func asn1Element(b []byte, depth int) (tag byte, content, rest []byte, ok bool) {
	if len(b) < 2 || depth > 32 || b[0]&0x1f == 0x1f {
		return 0, nil, nil, false
	}
	tag, n, b := b[0], int(b[1]), b[2:]
	if n == 0x80 { // up to two zero bytes
		all := b
		for {
			if len(b) < 2 {
				return 0, nil, nil, false
			}
			if b[0] == 0 && b[1] == 0 {
				return tag, all[:len(all)-len(b)], b[2:], true
			}
			if _, _, b, ok = asn1Element(b, depth+1); !ok {
				return 0, nil, nil, false
			}
		}
	}
	if n > 0x80 {
		size := n & 0x7f
		if size > 4 || len(b) < size {
			return 0, nil, nil, false
		}
		n = 0
		for _, c := range b[:size] {
			n = n<<8 | int(c)
		}
		b = b[size:]
	}
	if n > len(b) {
		return 0, nil, nil, false
	}
	return tag, b[:n], b[n:], true
}

// octets joins an OCTET STRING that comes in pieces.
func octets(tag byte, content []byte, depth int) []byte {
	if tag&0x20 == 0 {
		return content
	}
	out := []byte{}
	for len(content) > 0 && depth < 8 {
		t, c, rest, ok := asn1Element(content, 0)
		if !ok {
			break
		}
		out = append(out, octets(t, c, depth+1)...)
		content = rest
	}
	return out
}

var (
	oidSigned        = []byte{0x2a, 0x86, 0x48, 0x86, 0xf7, 0x0d, 0x01, 0x07, 0x02}
	oidEnveloped     = []byte{0x2a, 0x86, 0x48, 0x86, 0xf7, 0x0d, 0x01, 0x07, 0x03}
	oidAuthEnveloped = []byte{0x2a, 0x86, 0x48, 0x86, 0xf7, 0x0d, 0x01, 0x09, 0x10, 0x01, 0x17}
)

// signedContent takes the message out of S/MIME signed data (RFC 5652). The
// signature isn't checked here: CheckSMIME does that.
func signedContent(b []byte) (content []byte, encrypted bool) {
	_, seq, _, ok := asn1Element(b, 0)
	if !ok {
		return nil, false
	}
	tag, oid, rest, ok := asn1Element(seq, 0)
	if !ok || tag != 0x06 {
		return nil, false
	}
	if bytes.Equal(oid, oidEnveloped) || bytes.Equal(oid, oidAuthEnveloped) {
		return nil, true
	}
	if !bytes.Equal(oid, oidSigned) {
		return nil, false
	}
	_, explicit, _, ok := asn1Element(rest, 0)
	if !ok {
		return nil, false
	}
	_, data, _, ok := asn1Element(explicit, 0) // SignedData
	if !ok {
		return nil, false
	}
	for range 2 { // version, digestAlgorithms
		if _, _, data, ok = asn1Element(data, 0); !ok {
			return nil, false
		}
	}
	_, encap, _, ok := asn1Element(data, 0)
	if !ok {
		return nil, false
	}
	_, _, encap, ok = asn1Element(encap, 0) // its type
	if !ok || len(encap) == 0 {
		return nil, false // the signature alone
	}
	_, wrapped, _, ok := asn1Element(encap, 0)
	if !ok {
		return nil, false
	}
	t, c, _, ok := asn1Element(wrapped, 0)
	if !ok {
		return nil, false
	}
	return octets(t, c, 0), false
}
