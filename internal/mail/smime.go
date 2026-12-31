package mail

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	_ "crypto/sha256" // the digests signatures use
	_ "crypto/sha512"
	"crypto/x509"
	"encoding/asn1"
	"encoding/base64"
	"errors"
	"io"
	"math/big"
	"mime"
	"mime/quotedprintable"
	"net/textproto"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// SMIMESignature is what an S/MIME signature (RFC 8551) says about a message.
type SMIMESignature struct {
	// Status is "good": unchanged, signed by the sender's address, with a
	// certificate from an issuer the system trusts. All others say why it
	// isn't: "bad" (changed, or forged), "other" (someone else's
	// certificate), "expired", "untrusted" (an issuer nobody here knows) and
	// "unknown" (Petrel can't check it).
	Status string `json:"status"`
	Email  string `json:"email,omitempty"`
	Name   string `json:"name,omitempty"`
	Issuer string `json:"issuer,omitempty"`
}

var (
	errSMIMEBad     = errors.New("mail: the S/MIME signature doesn't fit")
	errSMIMEUnknown = errors.New("mail: the S/MIME signature can't be checked")
)

// SMIMEOf is what a message's S/MIME signature says about it as it is shown.
// The provider, or a mail server, took the message apart, CheckSMIME reads
// its original: where the two don't see the same, the signature is for
// something else than what is read, and vouches for nothing.
func SMIMEOf(raw []byte, m *Message, roots *x509.CertPool) *SMIMESignature {
	s := CheckSMIME(raw, m.From, m.Date, roots)
	if s == nil || s.Status == "bad" || s.Status == "unknown" || showsSigned(raw, m) {
		return s
	}
	return &SMIMESignature{Status: "unknown"}
}

// showsSigned reports whether all that is shown of a message is in what its
// signature is over.
func showsSigned(raw []byte, m *Message) bool {
	content, sig, ok := smimeParts(raw)
	if ok && content == nil {
		content, _ = signedContent(sig)
	}
	return ok && content != nil && Shows(content, m)
}

// Shows reports whether all that is shown of a message is in content, the
// MIME entity its signature is over.
func Shows(content []byte, m *Message) bool {
	pr, err := parse(bytes.NewReader(content), true)
	if err != nil {
		return false
	}
	in := &Message{HTML: pr.html, Text: pr.text, Attachments: pr.attachments}
	unpack(in, pr.open)
	if len(m.Vote) > 0 {
		in.HTML = StripVoteLinks(in.HTML)
	}
	// As Clean picks it. Servers differ in the line ends and spaces they give.
	if strings.TrimSpace(m.HTML) != "" {
		if !sameWords(m.HTML, in.HTML) {
			return false
		}
	} else if !sameWords(m.Text, in.Text) {
		return false
	}
	left := slices.Clone(in.Attachments)
	for _, a := range m.Attachments {
		if strings.EqualFold(a.Type, "application/pgp-signature") {
			continue
		}
		i := slices.IndexFunc(left, func(b Attachment) bool {
			// Text is counted before or after it is decoded.
			t := strings.ToLower(a.Type)
			text := strings.HasPrefix(t, "text/") || strings.HasPrefix(t, "message/")
			return strings.EqualFold(a.Type, b.Type) && a.Name == b.Name && (text || a.Size == b.Size)
		})
		if i < 0 {
			return false
		}
		left = slices.Delete(left, i, i+1)
	}
	return true
}

// rePackedCID is where a picture's ID got its container's before it.
var rePackedCID = regexp.MustCompile(`(?i)\bcid:[^"'\s>)]*` + packSep)

func sameWords(a, b string) bool {
	words := func(s string) string {
		s = rePackedCID.ReplaceAllString(s, "cid:")
		return strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) || unicode.IsControl(r) {
				return -1
			}
			return r
		}, s)
	}
	return words(a) == words(b)
}

// CheckSMIME checks the signature over a whole message, from its original;
// nil when there is none. Part of a message being signed, as in one passed
// on by a mailing list, isn't worth a word: what is read is more than that.
// Whether a certificate was revoked isn't looked up. Without roots, the
// system's are used.
func CheckSMIME(raw []byte, from []Address, date time.Time, roots *x509.CertPool) *SMIMESignature {
	content, sig, ok := smimeParts(raw)
	if !ok {
		return nil
	}
	cert, others, err := verifyCMS(sig, content)
	if errors.Is(err, errSMIMEBad) {
		return &SMIMESignature{Status: "bad"}
	}
	if err != nil {
		return &SMIMESignature{Status: "unknown"}
	}
	s := &SMIMESignature{Name: cert.Subject.CommonName, Issuer: cert.Issuer.CommonName}
	if s.Issuer == "" && len(cert.Issuer.Organization) > 0 {
		s.Issuer = cert.Issuer.Organization[0]
	}
	emails := certEmails(cert)
	if len(emails) > 0 {
		s.Email = emails[0]
	}
	mine := len(from) == 1 && slices.ContainsFunc(emails, func(e string) bool { return strings.EqualFold(e, from[0].Email) })
	if !mine {
		s.Status = "other"
		return s
	}
	s.Email = strings.ToLower(from[0].Email)
	if now := time.Now(); date.IsZero() || date.After(now) {
		date = now
	}
	between := x509.NewCertPool()
	for _, c := range others {
		between.AddCert(c)
	}
	_, err = cert.Verify(x509.VerifyOptions{Roots: roots, Intermediates: between, CurrentTime: date, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageEmailProtection}})
	switch {
	case date.Before(cert.NotBefore) || date.After(cert.NotAfter):
		s.Status = "expired"
	case err != nil || (cert.KeyUsage != 0 && cert.KeyUsage&(x509.KeyUsageDigitalSignature|x509.KeyUsageContentCommitment) == 0):
		s.Status = "untrusted"
	default:
		s.Status = "good"
	}
	return s
}

var oidEmailAddress = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 1}

// certEmails are the addresses a certificate is for. Older ones have it in
// the subject.
func certEmails(c *x509.Certificate) []string {
	out := slices.Clone(c.EmailAddresses)
	for _, n := range c.Subject.Names {
		if v, ok := n.Value.(string); ok && n.Type.Equal(oidEmailAddress) {
			out = append(out, v)
		}
	}
	return out
}

// smimeParts takes a signed message apart: what is signed (nil when it is
// inside the signature) and the signature. It is strict, as what is checked
// has to be what is shown: anything a mail server could read in another way
// counts as not signed.
func smimeParts(raw []byte) (content, sig []byte, ok bool) {
	if !cleanLines(raw) {
		return nil, nil, false
	}
	head, body, found := bytes.Cut(raw, []byte("\r\n\r\n"))
	if !found {
		return nil, nil, false
	}
	typ, params, enc, ok := entityType(head)
	if !ok {
		return nil, nil, false
	}
	if isSMIME(Attachment{Type: typ}) {
		sig, ok := decodeBody(enc, body)
		if !ok {
			return nil, nil, false
		}
		inner, _ := signedContent(sig)
		return nil, sig, inner != nil
	}
	if typ != "multipart/signed" || !plainBoundary(params["boundary"]) || !isSMIMESignature(params["protocol"]) {
		return nil, nil, false
	}
	switch enc {
	case "", "7bit", "8bit", "binary":
	default:
		return nil, nil, false // no other is allowed, and some would decode it
	}
	// The lines "--boundary", "--boundary" and "--boundary--", and no others.
	delim := []byte("--" + params["boundary"])
	var at, after []int
	last := false
	for i := 0; i <= len(body); {
		end := bytes.Index(body[i:], []byte("\r\n"))
		next := i + end + 2
		if end < 0 {
			end, next = len(body)-i, len(body)+1
		}
		if line, is := bytes.CutPrefix(body[i:i+end], delim); is {
			line = bytes.TrimRight(line, " \t")
			switch {
			case last:
				return nil, nil, false
			case string(line) == "--":
				last = true
			case len(line) > 0:
				return nil, nil, false
			}
			at, after = append(at, i), append(after, min(next, len(body)))
		}
		i = next
	}
	if len(at) != 3 || !last || at[1]-2 < after[0] || at[2]-2 < after[1] {
		return nil, nil, false
	}
	content = body[after[0] : at[1]-2]
	h, b, found := bytes.Cut(body[after[1]:at[2]-2], []byte("\r\n\r\n"))
	if !found {
		return nil, nil, false
	}
	typ, _, enc, ok = entityType(h)
	if !ok || !isSMIMESignature(typ) {
		return nil, nil, false
	}
	sig, ok = decodeBody(enc, b)
	return content, sig, ok
}

// cleanLines reports whether every line ends in CRLF, as mail's do. Most
// programs take a lone LF, and some a lone CR, for a line's end too: with one
// a message can have a boundary or a header that only they see.
func cleanLines(raw []byte) bool {
	for i, c := range raw {
		switch c {
		case 0:
			return false
		case '\r':
			if i+1 == len(raw) || raw[i+1] != '\n' {
				return false
			}
		case '\n':
			if i == 0 || raw[i-1] != '\r' {
				return false
			}
		}
	}
	return true
}

// plainBoundary reports whether a boundary has only the characters RFC 2046
// allows, and no space, which programs trim or not.
func plainBoundary(b string) bool {
	return b != "" && len(b) <= 70 && !strings.ContainsFunc(b, func(r rune) bool {
		return !strings.ContainsRune("0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ'()+_,-./:=?", r)
	})
}

// entityType reads the type and encoding of an entity's head; not when a
// field is there twice, or a line isn't one of a header.
func entityType(head []byte) (typ string, params map[string]string, enc string, ok bool) {
	var fields []string
	for line := range strings.SplitSeq(string(head), "\r\n") {
		if strings.TrimSpace(line) == "" && len(head) > 0 {
			return "", nil, "", false // the header's end, to some
		}
		if (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")) && len(fields) > 0 {
			fields[len(fields)-1] += line
			continue
		}
		fields = append(fields, line)
	}
	seen := map[string]string{}
	for _, f := range fields {
		k, v, colon := strings.Cut(f, ":")
		plain := !strings.ContainsFunc(k, func(r rune) bool { return r <= ' ' || r > '~' })
		if (!colon || k == "" || !plain || strings.ContainsFunc(v, isBreak)) && len(head) > 0 {
			return "", nil, "", false
		}
		k = textproto.CanonicalMIMEHeaderKey(strings.TrimSpace(k))
		if k != "Content-Type" && k != "Content-Transfer-Encoding" {
			continue
		}
		if _, twice := seen[k]; twice {
			return "", nil, "", false
		}
		seen[k] = strings.TrimSpace(v)
		if strings.Contains(strings.ToLower(v), "boundary*") {
			return "", nil, "", false // not every program knows RFC 2231
		}
	}
	typ, params, err := mime.ParseMediaType(seen["Content-Type"])
	return typ, params, strings.ToLower(seen["Content-Transfer-Encoding"]), err == nil
}

// isBreak: a control character, which some take for a line's end.
func isBreak(r rune) bool { return r != '\t' && unicode.IsControl(r) || r == '\u2028' || r == '\u2029' }

func decodeBody(enc string, b []byte) ([]byte, bool) {
	switch enc {
	case "base64":
		b = bytes.Join(bytes.Fields(b), nil)
		out, err := base64.StdEncoding.DecodeString(string(b))
		return out, err == nil
	case "quoted-printable":
		out, err := io.ReadAll(quotedprintable.NewReader(bytes.NewReader(b)))
		return out, err == nil
	case "", "7bit", "8bit", "binary":
		return b, true
	}
	return nil, false
}

// ─── CMS (RFC 5652) ────────────────────────────────────

var (
	oidData          = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 1}
	oidContentType   = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 3}
	oidMessageDigest = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 4}
	oidRSA           = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 1}
	oidRSAPSS        = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 10}
	oidMGF1          = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 8}
	oidEC            = asn1.ObjectIdentifier{1, 2, 840, 10045, 2, 1}
	oidEd25519       = asn1.ObjectIdentifier{1, 3, 101, 112}
)

// SHA-1 and MD5 aren't here: they can be forged.
var digests = map[string]crypto.Hash{
	"2.16.840.1.101.3.4.2.1": crypto.SHA256,
	"2.16.840.1.101.3.4.2.2": crypto.SHA384,
	"2.16.840.1.101.3.4.2.3": crypto.SHA512,
}

// Signature algorithms that name their digest.
var withDigest = map[string]crypto.Hash{
	"1.2.840.113549.1.1.11": crypto.SHA256,
	"1.2.840.113549.1.1.12": crypto.SHA384,
	"1.2.840.113549.1.1.13": crypto.SHA512,
	"1.2.840.10045.4.3.2":   crypto.SHA256,
	"1.2.840.10045.4.3.3":   crypto.SHA384,
	"1.2.840.10045.4.3.4":   crypto.SHA512,
}

type berElement struct {
	tag          byte
	raw, content []byte
}

// elements reads all there is in b, one after the other.
func elements(b []byte) ([]berElement, bool) {
	var out []berElement
	for len(b) > 0 {
		tag, content, rest, ok := asn1Element(b, 0)
		if !ok || len(out) == 1000 {
			return nil, false
		}
		out = append(out, berElement{tag, b[:len(b)-len(rest)], content})
		b = rest
	}
	return out, true
}

type algorithm struct {
	OID    asn1.ObjectIdentifier
	Params asn1.RawValue `asn1:"optional"`
}

func readDER(b []byte, into any) bool {
	rest, err := asn1.Unmarshal(b, into)
	return err == nil && len(rest) == 0
}

// verifyCMS checks signed data and returns who signed it, with the other
// certificates it brings. Every signer's signature has to fit.
func verifyCMS(b, content []byte) (*x509.Certificate, []*x509.Certificate, error) {
	_, info, _, ok := asn1Element(b, 0)
	if !ok {
		return nil, nil, errSMIMEUnknown
	}
	top, ok := elements(info)
	if !ok || len(top) != 2 || top[0].tag != 0x06 || !bytes.Equal(top[0].content, oidSigned) || top[1].tag != 0xa0 {
		return nil, nil, errSMIMEUnknown
	}
	tag, data, _, ok := asn1Element(top[1].content, 0)
	if !ok || tag != 0x30 {
		return nil, nil, errSMIMEUnknown
	}
	fields, ok := elements(data)
	if !ok || len(fields) < 4 {
		return nil, nil, errSMIMEUnknown
	}
	encap, ok := elements(fields[2].content)
	if !ok || len(encap) == 0 {
		return nil, nil, errSMIMEUnknown
	}
	var typ asn1.ObjectIdentifier
	if !readDER(encap[0].raw, &typ) || !typ.Equal(oidData) {
		return nil, nil, errSMIMEUnknown
	}
	if content == nil {
		// The very bytes that are shown.
		content, _ = signedContent(b)
		if content == nil {
			return nil, nil, errSMIMEUnknown
		}
	} else if len(encap) > 1 {
		return nil, nil, errSMIMEUnknown // two contents: which one is meant?
	}
	var certs []*x509.Certificate
	for _, f := range fields[3 : len(fields)-1] {
		if f.tag != 0xa0 {
			continue
		}
		list, ok := elements(f.content)
		if !ok || len(list) > 50 {
			return nil, nil, errSMIMEUnknown
		}
		for _, c := range list {
			if cert, err := x509.ParseCertificate(c.raw); err == nil && !hugeKey(cert) {
				certs = append(certs, cert)
			}
		}
	}
	infos := fields[len(fields)-1]
	signers, ok := elements(infos.content)
	if !ok || infos.tag != 0x31 || len(signers) == 0 || len(signers) > 10 {
		return nil, nil, errSMIMEUnknown
	}
	var first *x509.Certificate
	var unknown bool
	for _, s := range signers {
		cert, err := verifySigner(s.content, content, certs)
		if errors.Is(err, errSMIMEBad) {
			return nil, nil, err
		}
		unknown = unknown || err != nil
		if first == nil {
			first = cert
		}
	}
	if unknown || first == nil {
		return nil, nil, errSMIMEUnknown
	}
	return first, certs, nil
}

// hugeKey: checking a signature with an RSA key of a million bits takes
// half a minute. crypto/tls has the same limit.
func hugeKey(c *x509.Certificate) bool {
	k, ok := c.PublicKey.(*rsa.PublicKey)
	return ok && k.N.BitLen() > 8192
}

func verifySigner(info, content []byte, certs []*x509.Certificate) (*x509.Certificate, error) {
	f, ok := elements(info)
	if !ok || len(f) < 6 || f[3].tag != 0xa0 || f[5].tag != 0x04 {
		return nil, errSMIMEUnknown // also without signed attributes: nobody sends that
	}
	var digestAlg, sigAlg algorithm
	if !readDER(f[2].raw, &digestAlg) || !readDER(f[4].raw, &sigAlg) {
		return nil, errSMIMEUnknown
	}
	digest, ok := digests[digestAlg.OID.String()]
	if !ok {
		return nil, errSMIMEUnknown
	}
	cert := signerCert(f[1], certs)
	if cert == nil {
		return nil, errSMIMEUnknown
	}

	// The attributes hold the digest of the content, and are what is signed.
	attrs, ok := elements(f[3].content)
	if !ok {
		return nil, errSMIMEUnknown
	}
	var sum []byte
	var typ asn1.ObjectIdentifier
	for _, a := range attrs {
		var attr struct {
			OID    asn1.ObjectIdentifier
			Values []asn1.RawValue `asn1:"set"`
		}
		if !readDER(a.raw, &attr) {
			return nil, errSMIMEUnknown
		}
		switch {
		case attr.OID.Equal(oidMessageDigest):
			if sum != nil || len(attr.Values) != 1 || !readDER(attr.Values[0].FullBytes, &sum) || len(sum) == 0 {
				return nil, errSMIMEBad
			}
		case attr.OID.Equal(oidContentType):
			if typ != nil || len(attr.Values) != 1 || !readDER(attr.Values[0].FullBytes, &typ) {
				return nil, errSMIMEBad
			}
		}
	}
	if sum == nil || !typ.Equal(oidData) {
		return nil, errSMIMEBad
	}
	h := digest.New()
	h.Write(content)
	if !bytes.Equal(h.Sum(nil), sum) {
		return nil, errSMIMEBad
	}
	signed, err := asn1.Marshal(asn1.RawValue{Class: asn1.ClassUniversal, Tag: asn1.TagSet, IsCompound: true, Bytes: f[3].content})
	if err != nil {
		return nil, errSMIMEUnknown
	}
	return cert, checkSignature(cert, digest, sigAlg, signed, f[5].content)
}

// signerCert finds the certificate a signer names: by issuer and number, or
// by the ID of its key.
func signerCert(id berElement, certs []*x509.Certificate) *x509.Certificate {
	if id.tag == 0x80 {
		for _, c := range certs {
			if len(c.SubjectKeyId) > 0 && bytes.Equal(c.SubjectKeyId, id.content) {
				return c
			}
		}
		return nil
	}
	parts, ok := elements(id.content)
	var serial *big.Int
	if !ok || len(parts) != 2 || !readDER(parts[1].raw, &serial) {
		return nil
	}
	for _, c := range certs {
		if bytes.Equal(c.RawIssuer, parts[0].raw) && c.SerialNumber.Cmp(serial) == 0 {
			return c
		}
	}
	return nil
}

func checkSignature(cert *x509.Certificate, digest crypto.Hash, alg algorithm, signed, sig []byte) error {
	hash, named := withDigest[alg.OID.String()]
	if !named {
		hash = digest
	}
	h := hash.New()
	h.Write(signed)
	sum := h.Sum(nil)
	fits := false
	switch key := cert.PublicKey.(type) {
	case *rsa.PublicKey:
		if key.N.BitLen() < 2048 || hugeKey(cert) {
			return errSMIMEUnknown // too short to rely on, or too long to wait for
		}
		switch {
		case alg.OID.Equal(oidRSAPSS):
			salt, ok := pssSalt(alg.Params.FullBytes, digest)
			if !ok {
				return errSMIMEUnknown
			}
			fits = rsa.VerifyPSS(key, hash, sum, sig, &rsa.PSSOptions{SaltLength: salt, Hash: hash}) == nil
		case alg.OID.Equal(oidRSA), named && alg.OID[3] == 113549:
			fits = rsa.VerifyPKCS1v15(key, hash, sum, sig) == nil
		default:
			return errSMIMEUnknown
		}
	case *ecdsa.PublicKey:
		if !alg.OID.Equal(oidEC) && !(named && alg.OID[3] == 10045) {
			return errSMIMEUnknown
		}
		fits = ecdsa.VerifyASN1(key, sum, sig)
	case ed25519.PublicKey:
		if !alg.OID.Equal(oidEd25519) {
			return errSMIMEUnknown
		}
		fits = ed25519.Verify(key, signed, sig)
	default:
		return errSMIMEUnknown
	}
	if !fits {
		return errSMIMEBad
	}
	return nil
}

// pssSalt is the salt's length, when the parameters use one digest for all.
func pssSalt(params []byte, digest crypto.Hash) (int, bool) {
	var p struct {
		Hash algorithm `asn1:"explicit,tag:0"`
		MGF  algorithm `asn1:"explicit,tag:1"`
		Salt int       `asn1:"optional,explicit,tag:2,default:20"`
	}
	var in algorithm
	if !readDER(params, &p) || !p.MGF.OID.Equal(oidMGF1) || !readDER(p.MGF.Params.FullBytes, &in) {
		return 0, false
	}
	return p.Salt, digests[p.Hash.OID.String()] == digest && digests[in.OID.String()] == digest && p.Salt > 0 && p.Salt <= 64
}
