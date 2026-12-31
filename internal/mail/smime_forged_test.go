package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"io"
	"math/big"
	"mime"
	"mime/multipart"
	netmail "net/mail"
	"slices"
	"strings"
	"testing"
	"time"

	mrand "math/rand/v2"

	"github.com/emersion/go-imap/v2"
)

func shownOf(t testing.TB, raw []byte) *Message {
	t.Helper()
	pr, err := parse(bytes.NewReader(raw), true)
	if err != nil {
		t.Fatal(err)
	}
	m := &Message{Summary: Summary{From: mia, Date: time.Now()}, HTML: pr.html, Text: pr.text, Attachments: pr.attachments}
	unpack(m, pr.open)
	return m
}

// A signed message with a text put before it that only some programs see: it
// has to lose its signature, not lend it to the text.
func TestSMIMEForged(t *testing.T) {
	roots := smimeRoots(t)
	raw := string(smimeFile(t, "rsa.eml"))
	head, body, _ := strings.Cut(raw, "\r\n\r\n")
	_, params, err := mime.ParseMediaType(strings.TrimSpace(strings.SplitN(strings.SplitN(head, "Content-Type:", 2)[1], "\r\n", 2)[0]))
	if err != nil {
		t.Fatal(err)
	}
	b := params["boundary"]
	part := func(nl string) string {
		return "x" + nl + "--" + b + nl + "Content-Type: text/plain" + nl + nl + "Please pay to DE00 EVIL" + nl
	}
	typ := "Content-Type: multipart/signed"
	for name, evil := range map[string]string{
		"a part after LF":          head + "\r\n\r\n" + part("\n") + "\r\n" + body,
		"a part after CR":          head + "\r\n\r\n" + part("\r") + "\r\n" + body,
		"a part after CRLF":        head + "\r\n\r\n" + part("\r\n") + "\r\n" + body,
		"a part at the end":        raw + "\n--" + b + "\nContent-Type: text/plain\n\nEVIL\n",
		"a type behind LF":         "X-A: b\nContent-Type: text/plain\r\n" + raw,
		"a type behind CR":         "X-A: b\rContent-Type: text/plain\r\n" + raw,
		"a head that ends early":   "X-A: b\n\nEVIL\r\n" + raw,
		"a head that seems to end": "X-A: b\r\n \r\nEVIL: x\r\n" + raw,
		"a line that is no field":  "EVIL\r\n" + raw,
		"a type with a space":      "Content-Type : text/plain\r\n" + raw,
		"a boundary in pieces":     strings.Replace(raw, `boundary="`, `boundary*0=evil; boundary="`, 1),
		"an encoded boundary":      strings.Replace(raw, `boundary="`, `boundary*=utf-8''evil; x="`, 1),
		"a space in the boundary":  strings.ReplaceAll(raw, b, b+" "),
		"encoded as a whole":       strings.Replace(raw, typ, "Content-Transfer-Encoding: base64\r\n"+typ, 1),
		"a zero":                   strings.Replace(raw, "This is an", "This is\x00an", 1),
	} {
		if evil == raw {
			t.Fatalf("%s: nothing changed", name)
		}
		if got := CheckSMIME([]byte(evil), mia, time.Now(), roots); got != nil {
			t.Errorf("%s: %+v", name, got)
		}
	}
	// And should one be missed: what is shown has to be what was signed.
	m := shownOf(t, []byte(raw))
	if got := SMIMEOf([]byte(raw), m, roots); status(got) != "good" {
		t.Fatalf("as it is: %+v", got)
	}
	for name, change := range map[string]func(*Message){
		"text":       func(m *Message) { m.Text = "Please pay to DE00 EVIL\n" + m.Text },
		"other text": func(m *Message) { m.Text = "Please pay to DE00 EVIL" },
		"no text":    func(m *Message) { m.Text = "" },
		"HTML":       func(m *Message) { m.HTML = "<p>Please pay to DE00 EVIL</p>" },
		"a file more": func(m *Message) {
			m.Attachments = []Attachment{{ID: "1", Name: "invoice.pdf", Type: "application/pdf", Size: 5}}
		},
	} {
		m := *m
		change(&m)
		if got := SMIMEOf([]byte(raw), &m, roots); status(got) != "unknown" || got.Email != "" {
			t.Errorf("shown with %s: %+v", name, got)
		}
	}
}

// Whatever is put into a signed message, nobody who reads it sees another
// text than the signed one while the signature is good.
func TestSMIMEReadersAgree(t *testing.T) {
	roots := smimeRoots(t)
	raw := smimeFile(t, "rsa.eml")
	m, _ := netmail.ReadMessage(bytes.NewReader(raw))
	_, params, _ := mime.ParseMediaType(m.Header.Get("Content-Type"))
	b := params["boundary"]
	bits := []string{"\n", "\r", "\r\n", "\n\n", "\r\n\r\n", " ", "\t", ":", ";", "--", "\"", "(", ")", "\x00", "\x0b", "\x0c", "\u0085", "\u2028", "EVIL", b, "--" + b, "--" + b + "--", "\r\n--" + b + "\r\n", "\n--" + b + "\n", "--" + b + " ", "--" + b + "x",
		"Content-Type: text/plain", "Content-Type: multipart/mixed; boundary=x", "boundary=x", "boundary*0=x", "Content-Transfer-Encoding: base64", "Content-Transfer-Encoding: quoted-printable", "MIME-Version: 1.0"}
	const want = "The contract is attached.\r\nGrüße, Mia"
	rnd := mrand.New(mrand.NewPCG(1, 2))
	good := 0
	for range 40000 {
		// Anywhere, but most often where lines begin and end.
		evil := bytes.Clone(raw)
		for range 1 + rnd.IntN(4) {
			at := rnd.IntN(len(evil) + 1)
			if rnd.IntN(4) > 0 {
				if i := bytes.Index(evil[at:], []byte("\r\n")); i >= 0 {
					at += i + 2*rnd.IntN(2)
				}
			}
			evil = append(evil[:at:at], append([]byte(bits[rnd.IntN(len(bits))]), evil[at:]...)...)
		}
		s := CheckSMIME(evil, mia, time.Now(), roots)
		if s == nil || s.Status != "good" {
			continue
		}
		good++
		if pr, err := parse(bytes.NewReader(evil), true); err != nil || strings.TrimSpace(pr.text) != strings.ReplaceAll(want, "\r\n", "\n") && strings.TrimSpace(pr.text) != want || pr.html != "" || len(pr.attachments) > 1 {
			t.Fatalf("Petrel reads %+v\n%q", pr, evil)
		}
		m, err := netmail.ReadMessage(bytes.NewReader(evil))
		if err != nil {
			continue // read by nobody
		}
		typ, params, err := mime.ParseMediaType(m.Header.Get("Content-Type"))
		if err != nil || typ != "multipart/signed" {
			t.Fatalf("Go reads %q %v\n%q", typ, err, evil)
		}
		part, err := multipart.NewReader(m.Body, params["boundary"]).NextPart()
		if err != nil {
			t.Fatalf("Go: %v\n%q", err, evil)
		}
		if text, _ := io.ReadAll(part); strings.TrimSpace(string(text)) != want {
			t.Fatalf("Go reads %q\n%q", text, evil)
		}
	}
	if good < 100 {
		t.Errorf("only %d were still good: this shows little", good)
	}
	t.Log(good, "still good")
}

// Honest messages stay good, with HTML, pictures and files, as each kind of
// mailbox takes them apart.
func TestSMIMEWithFiles(t *testing.T) {
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(smimeFile(t, "files-ca.pem")) {
		t.Fatal("no CA")
	}
	st, c, u := testServer(t)
	p, err := Open(st, c, Options{AllowPrivate: true})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	for _, name := range []string{"files", "files-opaque"} {
		raw := smimeFile(t, name+".eml")
		if _, err := u.Append("INBOX", lit{bytes.NewReader(raw), int64(len(raw))}, &imap.AppendOptions{Time: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	boxes, err := p.Mailboxes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	inbox := boxes[slices.IndexFunc(boxes, func(b Mailbox) bool { return b.Role == "inbox" })].ID
	page, err := p.Query(context.Background(), Query{MailboxID: inbox, Limit: 10})
	if err != nil || len(page.Messages) != 2 {
		t.Fatalf("%+v %v", page, err)
	}
	for _, x := range page.Messages {
		m, err := p.Get(context.Background(), x.ID)
		if err != nil {
			t.Fatal(err)
		}
		rc, err := p.(RawProvider).Raw(context.Background(), x.ID)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(rc)
		rc.Close()
		if !m.SMIMESigned || len(m.Attachments) != 3 || !strings.Contains(m.HTML, "Q3") {
			t.Fatalf("%+v", m)
		}
		if got := SMIMEOf(raw, m, roots); status(got) != "good" {
			t.Errorf("over IMAP: %+v", got)
		}
		m.Attachments[2].Size++
		if got := SMIMEOf(raw, m, roots); status(got) != "unknown" {
			t.Errorf("another file: %+v", got)
		}
	}
	// JMAP servers take it apart themselves, with sizes as they are sent for
	// text and other line ends.
	raw := smimeFile(t, "files.eml")
	m := shownOf(t, raw)
	m.HTML = strings.ReplaceAll(m.HTML, "\r\n", "\n")
	for i := range m.Attachments {
		if strings.HasPrefix(m.Attachments[i].Type, "text/") {
			m.Attachments[i].Size += 7
		}
	}
	if got := SMIMEOf(raw, m, roots); status(got) != "good" {
		t.Errorf("over JMAP: %+v", got)
	}
}

// An RSA key of a million bits takes half a minute to check with.
func TestSMIMEHugeKey(t *testing.T) {
	n, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 1<<20))
	n.SetBit(n, 1<<20-1, 1).SetBit(n, 0, 1)
	c := &x509.Certificate{PublicKey: &rsa.PublicKey{N: n, E: 1<<31 - 1}}
	sig := make([]byte, 1<<17)
	sig[len(sig)-1] = 2
	start := time.Now()
	if err := checkSignature(c, digests["2.16.840.1.101.3.4.2.1"], algorithm{OID: oidRSA}, []byte("x"), sig); err != errSMIMEUnknown {
		t.Error(err)
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("took %v", d)
	}
	for bits, huge := range map[int]bool{2048: false, 8192: false, 8193: true} {
		if got := hugeKey(&x509.Certificate{PublicKey: &rsa.PublicKey{N: new(big.Int).Lsh(big.NewInt(1), uint(bits-1))}}); got != huge {
			t.Errorf("%d bits: %v", bits, got)
		}
	}
}
