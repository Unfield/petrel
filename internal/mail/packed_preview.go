package mail

import (
	"bytes"
	"context"
	"io"
	"slices"
	"sync"
	"time"
)

// The list shows a message's first words. Of one packed whole in smime.p7m or
// winmail.dat they are inside, and its beginning is enough to find them.

const packedStart = 64 << 10 // what is read of a container for its first words

func isPacked(a Attachment) bool { return isSMIME(a) || isTNEF(a) }

// asn1Start is asn1Element for data that may be cut off: the content goes as
// far as there is any.
func asn1Start(b []byte) (tag byte, content []byte, ok bool) {
	if tag, content, _, ok = asn1Element(b, 0); ok {
		return tag, content, true
	}
	if len(b) < 2 || b[0]&0x1f == 0x1f {
		return 0, nil, false
	}
	skip := 2
	if b[1] > 0x80 {
		skip += int(b[1] & 0x7f)
	}
	if skip > 6 || len(b) < skip {
		return 0, nil, false
	}
	return b[0], b[skip:], true
}

// signedStart is the beginning of what S/MIME signed; nil if there is none,
// or it is encrypted.
func signedStart(b []byte) []byte {
	_, b, ok := asn1Start(b)
	if !ok {
		return nil
	}
	tag, oid, b, ok := asn1Element(b, 0)
	if !ok || tag != 0x06 || !bytes.Equal(oid, oidSigned) {
		return nil
	}
	for range 2 { // [0], SignedData
		if _, b, ok = asn1Start(b); !ok {
			return nil
		}
	}
	for range 2 { // version, digestAlgorithms
		if _, _, b, ok = asn1Element(b, 0); !ok {
			return nil
		}
	}
	if _, b, ok = asn1Start(b); !ok { // encapContentInfo
		return nil
	}
	if _, _, b, ok = asn1Element(b, 0); !ok || len(b) == 0 { // its type
		return nil
	}
	if _, b, ok = asn1Start(b); !ok {
		return nil
	}
	tag, b, ok = asn1Start(b)
	if !ok {
		return nil
	}
	if tag&0x20 == 0 {
		return b
	}
	var out []byte
	for len(b) > 0 {
		t, c, rest, whole := asn1Element(b, 0)
		if !whole {
			if t, c, ok = asn1Start(b); ok && t == 0x04 {
				out = append(out, c...)
			}
			break
		}
		out, b = append(out, octets(t, c, 0)...), rest
	}
	return out
}

// packPreview is the first words in the beginning of a container.
func packPreview(a Attachment, b []byte, depth int) string {
	if isTNEF(a) {
		if pk := readTNEF(b); pk != nil {
			return listPreview(pk.text, pk.html, 200)
		}
		return ""
	}
	inner := signedStart(b)
	if len(inner) == 0 {
		return ""
	}
	pr, _ := parse(bytes.NewReader(inner), true)
	return packedPreview(pr, depth+1)
}

// packedPreview is a message's preview, or that of what is packed in it.
func packedPreview(pr *parsed, depth int) string {
	if pr == nil {
		return ""
	}
	if s := listPreview(pr.text, pr.html, 200); s != "" || depth >= maxPacked {
		return s
	}
	for _, a := range pr.attachments {
		if ref := pr.parts[a.ID]; ref != nil && isPacked(a) {
			return packPreview(a, ref.body, depth)
		}
	}
	return ""
}

// rawPreview is packedPreview of a raw message, which may be cut off.
func rawPreview(raw []byte) string {
	pr, _ := parse(bytes.NewReader(raw), true)
	return packedPreview(pr, 0)
}

// previews are those found in containers, by blob: these never change.
type previews struct {
	mu sync.Mutex
	m  map[string]string
}

// fill gives the messages of a list without a preview one, if they come
// packed. That takes a request each, so it doesn't wait for long: what is
// missing then is there the next time.
func (c *previews) fill(ctx context.Context, p *jmapProvider, list []Summary, emails map[string]*jmapEmail) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	slots := make(chan struct{}, 6)
	for i := range list {
		s, e := &list[i], emails[list[i].ID]
		if s.Preview != "" || e == nil {
			continue
		}
		files := e.files()
		at := slices.IndexFunc(files, func(a jmapPart) bool { return a.BlobID != "" && isPacked(Attachment{Type: a.Type, Name: a.Name}) })
		if at < 0 {
			continue
		}
		a := files[at]
		c.mu.Lock()
		known, ok := c.m[a.BlobID]
		c.mu.Unlock()
		if ok {
			s.Preview = known
			continue
		}
		wg.Go(func() {
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-ctx.Done():
				return
			}
			rc, err := p.download(ctx, a.BlobID, a.Type, a.Name)
			if err != nil {
				return
			}
			defer rc.Close()
			b, err := io.ReadAll(io.LimitReader(rc, packedStart))
			if err != nil {
				return
			}
			s.Preview = packPreview(Attachment{Type: a.Type, Name: a.Name}, b, 0)
			c.mu.Lock()
			defer c.mu.Unlock()
			if c.m == nil || len(c.m) >= 2000 {
				c.m = map[string]string{}
			}
			c.m[a.BlobID] = s.Preview
		})
	}
	wg.Wait()
}
