package mail

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

// readPacked reads a raw message as the providers do.
func readPacked(t *testing.T, raw string) (*Message, openFunc) {
	t.Helper()
	pr, err := parse(strings.NewReader(raw), true)
	if err != nil {
		t.Fatal(err)
	}
	m := &Message{HTML: pr.html, Text: pr.text, Attachments: pr.attachments}
	unpack(m, pr.open)
	return m, func(id string) (Attachment, io.ReadCloser, error) { return openPart(id, pr.open) }
}

func b64part(typ, name string, b []byte) string {
	return "Content-Type: " + typ + "; name=" + name + "\r\nContent-Disposition: attachment; filename=" + name + "\r\nContent-Transfer-Encoding: base64\r\n\r\n" + base64.StdEncoding.EncodeToString(b) + "\r\n"
}

func contentOf(t *testing.T, open openFunc, id string) string {
	t.Helper()
	_, rc, err := open(id)
	if err != nil {
		t.Fatalf("%s: %v", id, err)
	}
	defer rc.Close()
	b, _ := io.ReadAll(rc)
	return string(b)
}

func names(m *Message) (out []string) {
	for _, a := range m.Attachments {
		out = append(out, a.Name)
	}
	return out
}

func TestOpensSignedMessages(t *testing.T) {
	for _, f := range []string{"signed.p7m", "signed-ber.p7m"} {
		b, err := os.ReadFile("testdata/" + f)
		if err != nil {
			t.Fatal(err)
		}
		m, open := readPacked(t, b64part("application/pkcs7-mime; smime-type=signed-data", "smime.p7m", b))
		if !strings.Contains(m.HTML, "Signierte Grüße") || m.SMIMEEncrypted || !m.HasAttachment {
			t.Fatalf("%s: HTML %q", f, m.HTML)
		}
		if got := names(m); !slices.Equal(got, []string{"logo.png", "Vertrag.pdf"}) {
			t.Fatalf("%s: files %q", f, got)
		}
		if got := contentOf(t, open, m.Attachments[1].ID); got != "%PDF-1.4 signed" {
			t.Fatalf("%s: %q", f, got)
		}
		// The picture is found as the HTML asks for it.
		cid := "cid:" + m.Attachments[0].CID
		if !strings.Contains(Clean(m).HTML, `src="`+cid+`"`) || !strings.HasPrefix(contentOf(t, open, cid), "\x89PNG") {
			t.Fatalf("%s: %s not in %q", f, cid, Clean(m).HTML)
		}
		if _, _, err := open("1~9"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("no such file: %v", err)
		}
		// Cut off anywhere, it is a file like any other.
		for n := 0; n < len(b); n += 37 {
			signedContent(b[:n])
		}
	}
}

func TestSaysWhatIsEncrypted(t *testing.T) {
	b, err := os.ReadFile("testdata/encrypted.p7m")
	if err != nil {
		t.Fatal(err)
	}
	m, _ := readPacked(t, b64part("application/pkcs7-mime", "smime.p7m", b))
	if !m.SMIMEEncrypted || !slices.Equal(names(m), []string{"smime.p7m"}) {
		t.Fatalf("encrypted %v, files %q", m.SMIMEEncrypted, names(m))
	}
}

// ─── winmail.dat ───────────────────────────────────────

func tnefAttr(level byte, id uint32, data []byte) []byte {
	out := append([]byte{level}, binary.LittleEndian.AppendUint32(nil, id)...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(data)))
	sum := uint16(0)
	for _, c := range data {
		sum += uint16(c)
	}
	return binary.LittleEndian.AppendUint16(append(out, data...), sum)
}

func tnefProps(props ...[]byte) []byte {
	return append(binary.LittleEndian.AppendUint32(nil, uint32(len(props))), bytes.Join(props, nil)...)
}

func tnefProp(id, typ uint16, v []byte) []byte {
	out := binary.LittleEndian.AppendUint16(binary.LittleEndian.AppendUint16(nil, typ), id)
	if typ == 0x0b || typ == 0x03 {
		return append(out, v...)
	}
	out = binary.LittleEndian.AppendUint32(out, 1)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(v)))
	return append(append(out, v...), make([]byte, (4-len(v)%4)%4)...)
}

func tnefFile(title string, data []byte, props ...[]byte) []byte {
	return slices.Concat(tnefAttr(2, attRendData, make([]byte, 14)), tnefAttr(2, attTitle, []byte(title+"\x00")), tnefAttr(2, attData, data), tnefAttr(2, attAttachProps, tnefProps(props...)))
}

func wide(s string) []byte {
	var b []byte
	for _, u := range utf16.Encode([]rune(s + "\x00")) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return b
}

func tnefFileOf(class string, attrs ...[]byte) []byte {
	head := append(binary.LittleEndian.AppendUint32(nil, tnefSignature), 1, 0)
	return slices.Concat(append([][]byte{head, tnefAttr(1, attMessageClass, []byte(class+"\x00")), tnefAttr(1, attCodepage, []byte{0xe4, 4, 0, 0, 0, 0, 0, 0})}, attrs...)...)
}

func TestOpensWinmail(t *testing.T) {
	named := slices.Concat([]byte{0x1f, 0, 1, 0x80}, make([]byte, 16), []byte{1, 0, 0, 0, 6, 0, 0, 0}, []byte("a\x00b\x00\x00\x00"), []byte{0, 0}, []byte{1, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0, 0})
	b := tnefFileOf("IPM.Microsoft Mail.Note",
		tnefAttr(1, attMessageProps, tnefProps(named, tnefProp(0x0e08, 0x03, []byte{1, 2, 3, 4}), tnefProp(propHTML, typeBinary, []byte("<p>Hallo aus Outlook</p>")))),
		tnefFile("ANGEBO~1.PDF", []byte("%PDF-1.4 offer"), tnefProp(propLongName, typeUnicode, wide("Angebot für Köln.pdf")), tnefProp(propMimeType, typeString, []byte("application/pdf\x00"))),
		tnefFile("Pr\xfcfung.xlsx", []byte("PK sheet")),
	)
	text := "Content-Type: text/plain\r\n\r\nHallo\r\n"
	raw := func(text string, b []byte) string {
		return "Content-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\n" + text + "--b\r\n" + b64part("application/ms-tnef", "winmail.dat", b) + "--b--\r\n"
	}
	m, open := readPacked(t, raw(text, b))
	if got := names(m); !slices.Equal(got, []string{"Angebot für Köln.pdf", "Prüfung.xlsx"}) {
		t.Fatalf("files %q", got)
	}
	if a := m.Attachments[0]; a.Type != "application/pdf" || a.Size != 14 || contentOf(t, open, a.ID) != "%PDF-1.4 offer" {
		t.Fatalf("%+v", a)
	}
	if strings.TrimSpace(m.Text) != "Hallo" || m.HTML != "" { // the message has its text already
		t.Fatalf("text %q, HTML %q", m.Text, m.HTML)
	}
	// Without a text of its own, the one inside is it.
	if m, _ := readPacked(t, b64part("application/ms-tnef", "winmail.dat", b)); m.HTML != "<p>Hallo aus Outlook</p>" {
		t.Fatalf("HTML %q", m.HTML)
	}
	// A meeting request is more than its files: it can still be had.
	if m, _ := readPacked(t, raw(text, tnefFileOf("IPM.Schedule.Meeting.Request"))); !slices.Equal(names(m), []string{"winmail.dat"}) {
		t.Fatalf("meeting: %q", names(m))
	}
	// Only formatting: nothing to show.
	if m, _ := readPacked(t, raw(text, tnefFileOf("IPM.Note"))); len(m.Attachments) != 0 {
		t.Fatalf("formatting: %q", names(m))
	}
	// Not one at all, or damaged: a file like any other, and no crash.
	if m, _ := readPacked(t, raw(text, []byte("nonsense"))); !slices.Equal(names(m), []string{"winmail.dat"}) {
		t.Fatalf("nonsense: %q", names(m))
	}
	for n := range b {
		readTNEF(b[:n])
		c := slices.Clone(b)
		c[n] ^= 0xff
		readTNEF(c)
	}
}

// The same through JMAP, as keel's mailboxes come.
func TestOpensSignedMessagesByJMAP(t *testing.T) {
	b, err := os.ReadFile("testdata/signed.p7m")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	mux.HandleFunc("/session", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"apiUrl":"%[1]s/api","downloadUrl":"%[1]s/blob/{blobId}","primaryAccounts":{"urn:ietf:params:jmap:mail":"a"}}`, srv.URL)
	})
	mux.HandleFunc("/blob/Gb1_0-x", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(b) })
	mux.HandleFunc("/api", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"methodResponses":[["Email/get",{"list":[{"id":"m","hasAttachment":true,"textBody":[],"htmlBody":[],
			"attachments":[{"partId":"1","blobId":"Gb1_0-x","size":%d,"type":"application/pkcs7-mime","name":"smime.p7m","disposition":"attachment"}]}]},"g"]]}`, len(b))
	})
	p := newJMAP(Settings{JMAPURL: srv.URL + "/session"}, Credentials{}, Options{AllowPrivate: true})
	m, err := p.Get(t.Context(), "m")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.HTML, "Signierte Grüße") || !slices.Equal(names(m), []string{"logo.png", "Vertrag.pdf"}) || len(m.Files) != 0 {
		t.Fatalf("HTML %q, files %q, in the list %q", m.HTML, names(m), m.Files)
	}
	open := func(id string) (Attachment, io.ReadCloser, error) { return p.Attachment(t.Context(), "m", id) }
	if got := contentOf(t, open, m.Attachments[1].ID); got != "%PDF-1.4 signed" {
		t.Fatalf("%q", got)
	}
}
