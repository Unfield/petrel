package mail

import (
	"bytes"
	"crypto/x509"
	"encoding/base64"
	"os"
	"strings"
	"testing"
	"time"
)

// The messages in testdata/smime were signed with OpenSSL's cms command.
func smimeFile(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/smime/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func smimeRoots(t testing.TB) *x509.CertPool {
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(smimeFile(t, "ca.pem")) {
		t.Fatal("no CA")
	}
	return roots
}

var mia = []Address{{Name: "Mia", Email: "Mia@example.com"}}

func status(s *SMIMESignature) string {
	if s == nil {
		return "none"
	}
	return s.Status
}

func TestCheckSMIME(t *testing.T) {
	roots := smimeRoots(t)
	for name, want := range map[string]string{
		"rsa": "good", "pss": "good", "ec": "good", "ed": "good", "keyid": "good", "opaque": "good", "stream": "good",
		"sha1": "unknown", "weak": "unknown", "noattr": "unknown", "nocerts": "unknown",
		"web": "untrusted", // a web server's certificate
	} {
		if got := CheckSMIME(smimeFile(t, name+".eml"), mia, time.Now(), roots); status(got) != want {
			t.Errorf("%s: %+v, want %s", name, got, want)
		}
	}
	raw := smimeFile(t, "rsa.eml")
	// Outlook names the digest with the algorithm: sha256WithRSAEncryption.
	content, sig, _ := smimeParts(raw)
	i := bytes.LastIndex(sig, []byte{0x2a, 0x86, 0x48, 0x86, 0xf7, 0x0d, 1, 1, 1})
	named := bytes.Clone(sig)
	named[i+8] = 11
	if _, _, err := verifyCMS(named, content); err != nil {
		t.Errorf("sha256WithRSA: %v", err)
	}
	named[i+8] = 13 // another digest than it was signed with
	if _, _, err := verifyCMS(named, content); err != errSMIMEBad {
		t.Errorf("sha512WithRSA: %v", err)
	}
	s := CheckSMIME(raw, mia, time.Now(), roots)
	if s.Email != "mia@example.com" || s.Name != "Mia Winter" || s.Issuer != "Petrel Test CA" {
		t.Errorf("signer %+v", s)
	}
	for name, c := range map[string]struct {
		from  []Address
		date  time.Time
		roots *x509.CertPool
		want  string
	}{
		"another sender":  {[]Address{{Email: "boss@example.com"}}, time.Now(), roots, "other"},
		"two senders":     {append([]Address{{Email: "boss@example.com"}}, mia...), time.Now(), roots, "other"},
		"no sender":       {nil, time.Now(), roots, "other"},
		"before it began": {mia, time.Now().AddDate(-5, 0, 0), roots, "expired"},
		"a date to come":  {mia, time.Now().AddDate(500, 0, 0), roots, "good"},
		"unknown issuer":  {mia, time.Now(), x509.NewCertPool(), "untrusted"},
	} {
		if got := CheckSMIME(raw, c.from, c.date, c.roots); status(got) != c.want {
			t.Errorf("%s: %s, want %s", name, status(got), c.want)
		}
	}
}

func TestCheckSMIMEChanged(t *testing.T) {
	roots := smimeRoots(t)
	raw := string(smimeFile(t, "rsa.eml"))
	change := func(old, new string) string {
		if !strings.Contains(raw, old) {
			t.Fatalf("no %q", old)
		}
		return strings.Replace(raw, old, new, 1)
	}
	head, _, _ := strings.Cut(raw, "\r\n\r\n")
	i := strings.Index(head, `boundary="`) + len(`boundary="`)
	b := "--" + head[i:i+strings.Index(head[i:], `"`)]
	_, p7s, _ := strings.Cut(string(smimeFile(t, "ec.eml")), "Content-Type: application/pkcs7-signature")
	p7s, _, _ = strings.Cut(p7s, "\r\n--")
	own := raw[strings.Index(raw, "Content-Type: application/pkcs7-signature")+len("Content-Type: application/pkcs7-signature"):]
	own, _, _ = strings.Cut(own, "\r\n--")
	for name, c := range map[string]struct{ raw, want string }{
		"text":                   {change("contract", "invoice "), "bad"},
		"part's header":          {change("text/plain; charset=utf-8", "text/html; charset=utf-8"), "bad"},
		"another's signature":    {strings.Replace(raw, own, p7s, 1), "good"}, // of the same text
		"a part more":            {change(b+"\r\nContent-Type: application/pkcs7", b+"\r\nContent-Type: text/plain\r\n\r\nPay here\r\n"+b+"\r\nContent-Type: application/pkcs7"), "none"},
		"a part after":           {change(b+"--", b+"\r\nContent-Type: text/plain\r\n\r\nPay here\r\n"+b+"--"), "none"},
		"two types":              {"Content-Type: text/plain\r\n" + raw, "none"},
		"not closed":             {change(b+"--", ""), "none"},
		"only part of it":        {"Content-Type: multipart/mixed; boundary=x\r\n\r\n--x\r\n" + raw + "\r\n--x\r\n\r\nPay here\r\n--x--\r\n", "none"},
		"a signature like PGP's": {change(`protocol="application/pkcs7-signature"`, `protocol="application/pgp-signature"`), "none"},
		"not signed":             {"Content-Type: text/plain\r\n\r\nHello\r\n", "none"},
		"empty":                  {"", "none"},
	} {
		if got := CheckSMIME([]byte(c.raw), mia, time.Now(), roots); status(got) != c.want {
			t.Errorf("%s: %+v, want %s", name, got, c.want)
		}
	}
}

// Whatever is changed in a signature, the text it vouches for stays the one
// that was signed, and nothing panics.
func TestCheckSMIMEDamaged(t *testing.T) {
	for _, name := range []string{"rsa", "pss", "ec", "opaque", "stream"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			raw := smimeFile(t, name+".eml")
			content, sig, ok := smimeParts(raw)
			if !ok {
				t.Fatal(name)
			}
			was := content
			if was == nil {
				was, _ = signedContent(sig)
			}
			for i := range sig {
				for _, bit := range []byte{0x01, 0x80} {
					b := bytes.Clone(sig)
					b[i] ^= bit
					cert, _, err := verifyCMS(b, content)
					if err != nil {
						continue
					}
					now := content
					if now == nil {
						now, _ = signedContent(b)
					}
					if !bytes.Equal(now, was) || cert.PublicKey == nil {
						t.Fatalf("%s: byte %d changed, and it still fits", name, i)
					}
				}
				if _, _, err := verifyCMS(sig[:i], content); err == nil {
					t.Fatalf("%s: cut at %d, and it still fits", name, i)
				}
			}
		})
	}
}

func FuzzCheckSMIME(f *testing.F) {
	for _, name := range []string{"rsa", "pss", "ec", "opaque", "stream"} {
		_, sig, _ := smimeParts(smimeFile(f, name+".eml"))
		f.Add(sig)
	}
	f.Fuzz(func(t *testing.T, sig []byte) {
		raw := "Content-Type: application/pkcs7-mime\r\nContent-Transfer-Encoding: base64\r\n\r\n" + base64.StdEncoding.EncodeToString(sig)
		CheckSMIME([]byte(raw), mia, time.Now(), x509.NewCertPool())
	})
}
