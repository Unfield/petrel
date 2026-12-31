package mail

import (
	"bytes"
	"encoding/binary"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"unicode/utf16"

	htmlcharset "golang.org/x/net/html/charset"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
)

// Outlook's winmail.dat: TNEF, as Microsoft describes it in MS-OXTNEF. It is
// a list of attributes, some of which hold MAPI properties.

const (
	tnefSignature   = 0x223e9f78
	attMessageClass = 0x00078008
	attCodepage     = 0x00069007
	attMessageProps = 0x00069003
	attRendData     = 0x00069002 // begins an attachment
	attTitle        = 0x00018010
	attData         = 0x0006800f
	attAttachProps  = 0x00069005

	propBody      = 0x1000
	propHTML      = 0x1013
	propData      = 0x3701
	propFilename  = 0x3704
	propLongName  = 0x3707
	propMimeType  = 0x370e
	propContentID = 0x3712
	propHidden    = 0x7ffe

	typeString  = 0x1e
	typeUnicode = 0x1f
	typeBinary  = 0x102
	typeObject  = 0x0d
)

type mapiProp struct {
	id, typ uint16
	value   []byte
}

// readTNEF opens winmail.dat; nil when it isn't one.
func readTNEF(b []byte) *pack { return readTNEFIn(b, 0) }

func readTNEFIn(b []byte, depth int) *pack {
	if len(b) < 6 || binary.LittleEndian.Uint32(b) != tnefSignature {
		return nil
	}
	b = b[6:]
	pk := &pack{}
	var enc encoding.Encoding = charmap.Windows1252
	text := func(p mapiProp) string {
		if p.typ == typeUnicode {
			return utf16LE(p.value)
		}
		return codepageText(p.value, enc)
	}
	type file struct {
		title, long, short, typ, cid string
		data                         []byte
		hidden, message              bool
	}
	var files []*file
	class := ""
	for len(b) >= 9 {
		id, n := binary.LittleEndian.Uint32(b[1:]), int(binary.LittleEndian.Uint32(b[5:]))
		b = b[9:]
		if n < 0 || n > len(b) {
			pk.partial = true // cut off
			break
		}
		data := b[:n]
		b = b[min(n+2, len(b)):] // and its checksum
		if id == attRendData && len(files) == maxFiles {
			pk.partial = true
			break
		}
		var f *file
		if len(files) > 0 {
			f = files[len(files)-1]
		}
		switch id {
		case attMessageClass:
			class = strings.TrimRight(string(data), "\x00")
		case attCodepage:
			if len(data) >= 4 {
				if e := codepage(binary.LittleEndian.Uint32(data)); e != nil {
					enc = e
				}
			}
		case attMessageProps:
			for _, p := range mapiProps(data) {
				switch {
				case p.id == propBody && (p.typ == typeString || p.typ == typeUnicode):
					pk.text = strings.TrimRight(text(p), "\x00")
				case p.id == propHTML && p.typ == typeUnicode:
					pk.html = strings.TrimRight(utf16LE(p.value), "\x00")
				case p.id == propHTML:
					pk.html = decodeText(strings.TrimRight(string(p.value), "\x00"), "text/html")
				}
			}
		case attRendData:
			files = append(files, &file{})
		case attTitle:
			if f != nil {
				f.title = codepageText(data, enc)
			}
		case attData:
			if f != nil {
				f.data = data
			}
		case attAttachProps:
			if f == nil {
				continue
			}
			for _, p := range mapiProps(data) {
				switch p.id {
				case propLongName:
					f.long = text(p)
				case propFilename:
					f.short = text(p)
				case propMimeType:
					f.typ = text(p)
				case propContentID:
					f.cid = text(p)
				case propHidden:
					f.hidden = len(p.value) > 0 && p.value[0] != 0
				case propData:
					if p.typ == typeObject {
						f.message = true
						if len(p.value) > 16 { // after the ID of its kind
							f.data = p.value[16:]
						}
					} else if len(f.data) == 0 {
						f.data = p.value
					}
				}
			}
		}
	}
	// A meeting request or the like is more than its files.
	if c := strings.ToUpper(class); c != "" && c != "IPM.NOTE" && c != "IPM.MICROSOFT MAIL.NOTE" && !strings.HasPrefix(c, "IPM.NOTE.") {
		pk.partial = true
	}
	none := unnamed{}
	add := func(a Attachment, body []byte) {
		a.ID, a.Size = strconv.Itoa(len(pk.files)+1), int64(len(body))
		pk.files = append(pk.files, partRef{att: a, body: body})
	}
	for _, f := range files {
		if len(pk.files) >= maxFiles {
			pk.partial = true
			break
		}
		if f.message {
			// A message in the message: its files, and the rest stays inside.
			pk.partial = true
			if depth < maxPacked {
				if in := readTNEFIn(f.data, depth+1); in != nil {
					for _, x := range in.files[:min(len(in.files), maxFiles-len(pk.files))] {
						add(x.att, x.body)
					}
				}
			}
			continue
		}
		if f.data == nil {
			continue
		}
		name := ""
		for _, s := range []string{f.long, f.title, f.short} {
			s = strings.TrimSpace(strings.TrimRight(s, "\x00"))
			s = s[strings.LastIndexAny(s, `/\`)+1:]
			if name == "" {
				name = s
			}
		}
		typ, _ := mediaType(strings.TrimRight(f.typ, "\x00"))
		if f.typ == "" || typ == "application/octet-stream" {
			typ = typeOf(name, f.data)
		}
		if name == "" {
			name = none.name(typ)
		}
		cid := strings.Trim(strings.TrimRight(f.cid, "\x00"), "<> ")
		add(Attachment{Name: name, Type: typ, CID: cid, Inline: cid != "" && f.hidden}, f.data)
	}
	return pk
}

// maxProps: Outlook writes a hundred or so.
const maxProps = 5000

// mapiProps reads a list of MAPI properties as far as it goes.
func mapiProps(b []byte) []mapiProp {
	r := bytes.NewReader(b)
	u32 := func() (int, bool) {
		var v uint32
		err := binary.Read(r, binary.LittleEndian, &v)
		return int(v), err == nil
	}
	take := func(n int) ([]byte, bool) {
		if n < 0 || n > r.Len() {
			return nil, false
		}
		at := len(b) - r.Len()
		_, _ = r.Seek(int64(n), 1)
		return b[at : at+n], true
	}
	padded := func(n int) ([]byte, bool) {
		v, ok := take(n)
		if ok {
			_, _ = take(min((4-n%4)%4, r.Len()))
		}
		return v, ok
	}
	var out []mapiProp
	count, ok := u32()
	for i := 0; ok && i < min(count, maxProps); i++ {
		head, more := take(4)
		if !more {
			break
		}
		p := mapiProp{typ: binary.LittleEndian.Uint16(head), id: binary.LittleEndian.Uint16(head[2:])}
		if p.id >= 0x8000 { // named: its name isn't needed
			if _, ok = take(16); !ok {
				break
			}
			var kind, n int
			if kind, ok = u32(); !ok {
				break
			}
			if n, ok = u32(); !ok {
				break
			}
			if kind == 1 {
				if _, ok = padded(n); !ok {
					break
				}
			}
		}
		many, typ := p.typ&0x1000 != 0, p.typ&^0x1000
		size := 0
		switch typ {
		case 0x02, 0x03, 0x04, 0x0a, 0x0b:
			size = 4
		case 0x05, 0x06, 0x07, 0x14, 0x40:
			size = 8
		case 0x48:
			size = 16
		case typeString, typeUnicode, typeBinary, typeObject:
		case 0x01:
			continue
		default:
			return out
		}
		values := 1
		if many || size == 0 {
			if values, ok = u32(); !ok {
				break
			}
		}
		for j := 0; ok && j < values; j++ {
			var v []byte
			if size > 0 {
				v, ok = take(size)
			} else {
				var n int
				if n, ok = u32(); ok {
					v, ok = padded(n)
				}
			}
			if j == 0 {
				p.value = v
			}
		}
		if ok && !many {
			out = append(out, p)
		}
	}
	return out
}

// typeOf tells a file's type by its name, or by what is in it.
func typeOf(name string, data []byte) string {
	typ := mime.TypeByExtension(strings.ToLower(path.Ext(name)))
	if typ == "" {
		typ = http.DetectContentType(data)
	}
	typ, _, _ = strings.Cut(typ, ";")
	return typ
}

func utf16LE(b []byte) string {
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return strings.TrimRight(string(utf16.Decode(u)), "\x00")
}

func codepageText(b []byte, enc encoding.Encoding) string {
	b = bytes.TrimRight(b, "\x00")
	if s, err := enc.NewDecoder().Bytes(b); err == nil {
		return string(s)
	}
	return decodeText(string(b), "")
}

// codepage finds a Windows code page by its number.
func codepage(n uint32) encoding.Encoding {
	name := map[uint32]string{932: "shift_jis", 936: "gbk", 949: "euc-kr", 950: "big5", 20866: "koi8-r", 28591: "windows-1252", 28592: "iso-8859-2", 65001: "utf-8"}[n]
	if name == "" && (n == 874 || (n >= 1250 && n <= 1258)) {
		name = "windows-" + strconv.Itoa(int(n))
	}
	e, _ := htmlcharset.Lookup(name)
	return e
}
