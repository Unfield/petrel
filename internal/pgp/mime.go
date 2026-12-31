package pgp

import (
	"bufio"
	"bytes"
	"errors"
	"mime"
	"strings"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/emersion/go-message/textproto"
)

// Opened is what Open found in a message.
type Opened struct {
	// Kind is "encrypted", "signed" or "" when the message is neither.
	Kind string
	// Inner is the MIME entity inside: decrypted, or the part that was
	// signed. Nil when an encrypted message couldn't be decrypted.
	Inner     []byte
	Signature *Signature
	// Part: the signature is over Inner, and there is more in the message.
	Part bool
	// Err says why an encrypted message couldn't be read.
	Err error
}

// split cuts a multipart body into its parts, each exactly as sent
// (headers and body), as a signature covers them. sure is false when there
// is anything a mail program could read as one more part, or as other ones.
func split(body []byte, boundary string) (parts [][]byte, sure bool) {
	if boundary == "" {
		return nil, false
	}
	delim := []byte("--" + boundary)
	sure = true
	start, closed := -1, false
	for i := 0; i < len(body); {
		next := len(body)
		if nl := bytes.IndexByte(body[i:], '\n'); nl >= 0 {
			next = i + nl + 1
		}
		line := bytes.TrimSuffix(bytes.TrimSuffix(body[i:next], []byte("\n")), []byte("\r"))
		if bytes.IndexByte(line, '\r') >= 0 || bytes.IndexByte(line, 0) >= 0 {
			sure = false // a line's end to some
		}
		if rest, is := bytes.CutPrefix(line, delim); is {
			rest = bytes.TrimRight(rest, " \t")
			if closed || (len(rest) > 0 && string(rest) != "--") {
				sure = false
			}
			if start >= 0 && !closed {
				// The line break before a delimiter belongs to the delimiter.
				end := i
				if end > start && body[end-1] == '\n' {
					end--
					if end > start && body[end-1] == '\r' {
						end--
					}
				}
				parts = append(parts, body[start:end])
			}
			start = next
			closed = closed || string(rest) == "--"
		}
		i = next
	}
	return parts, sure && closed
}

// header reads a MIME entity's header and returns its body.
func header(entity []byte) (textproto.Header, []byte, error) {
	br := bufio.NewReader(bytes.NewReader(entity))
	h, err := textproto.ReadHeader(br)
	if err != nil {
		return textproto.Header{}, nil, err
	}
	rest := entity[len(entity)-br.Buffered():]
	return h, rest, nil
}

// Open reads a raw message as PGP/MIME: decrypting it with private, and
// checking signatures against keyring.
func Open(raw []byte, private, keyring openpgp.EntityList) Opened {
	h, body, err := header(raw)
	if err != nil {
		return Opened{}
	}
	ct, params, err := mime.ParseMediaType(h.Get("Content-Type"))
	if err != nil {
		return Opened{}
	}
	switch {
	case ct == "multipart/encrypted" && strings.EqualFold(params["protocol"], "application/pgp-encrypted"):
		o := Opened{Kind: "encrypted"}
		parts, _ := split(body, params["boundary"])
		if len(parts) < 2 {
			o.Err = errors.New("pgp: the encrypted message is incomplete")
			return o
		}
		_, data, err := header(parts[1])
		if err != nil {
			o.Err = err
			return o
		}
		if len(private) == 0 {
			o.Err = ErrNoKey
			return o
		}
		inner, sig, err := Decrypt(data, private, keyring)
		if err != nil {
			o.Err = err
			return o
		}
		o.Inner, o.Signature = inner, sig
		// Encrypted, then signed inside as multipart/signed (rather than in
		// the encryption): check that too.
		if in := Open(inner, private, keyring); in.Kind == "signed" {
			o.Signature, o.Part = in.Signature, in.Part
			if !in.Part {
				o.Inner = in.Inner
			}
		}
		return o
	case ct == "multipart/signed" && strings.EqualFold(params["protocol"], "application/pgp-signature"):
		parts, sure := split(body, params["boundary"])
		if len(parts) < 2 {
			return Opened{}
		}
		switch strings.ToLower(strings.TrimSpace(h.Get("Content-Transfer-Encoding"))) {
		case "", "7bit", "8bit", "binary":
		default:
			sure = false // no other is allowed, and some would decode it
		}
		_, sig, err := header(parts[1])
		if err != nil {
			return Opened{}
		}
		return Opened{Kind: "signed", Inner: parts[0], Signature: VerifyDetached(crlf(parts[0]), sig, keyring), Part: !sure || len(parts) != 2}
	}
	return Opened{}
}
