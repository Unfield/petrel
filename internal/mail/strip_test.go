package mail

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
)

const stripMail = "From: Lena <lena@x.test>\r\nSubject: Files\r\nMessage-ID: <files@x.test>\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed;\r\n boundary=\"out\"\r\n\r\nPreamble\r\n" +
	"--out\r\nContent-Type: multipart/related; boundary=outer\r\n\r\n--outer\r\nContent-Type: text/html\r\n\r\n<p>Hi <img src=\"cid:pic\"></p>\r\n--outer\r\nContent-Type: image/png; name=a.png\r\nContent-ID: <pic>\r\nContent-Disposition: inline; filename=a.png\r\n\r\nPNG\r\n--outer--\r\n" +
	"--out\r\nContent-Type: text/csv; name=\"a.csv\"\r\nContent-Disposition: attachment; filename=\"a.csv\"\r\n\r\none\r\n" +
	"--out  \r\nContent-Type: text/csv; name=\"a.csv\"\r\nContent-Disposition: attachment; filename=\"a.csv\"\r\n\r\ntwo!\r\n" +
	"--out\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment;\r\n filename*=UTF-8''%C3%9Cbersicht.pdf\r\nContent-Transfer-Encoding: base64\r\n\r\nSGVsbG8=\r\n--out--\r\nEpilogue\r\n"

func pick(all []Attachment, i ...int) (out []Attachment) {
	for _, n := range i {
		out = append(out, all[n])
	}
	return out
}

func TestStrip(t *testing.T) {
	pr, err := parse(strings.NewReader(stripMail), false)
	if err != nil || len(pr.attachments) != 4 {
		t.Fatalf("%v %+v", err, pr.attachments)
	}
	all := pr.attachments
	// The second of two with one name goes: nothing else changes.
	got, err := Strip([]byte(stripMail), all, pick(all, 2))
	i, j := strings.Index(stripMail, "--out  \r\n"), strings.Index(stripMail, "--out\r\nContent-Type: application/pdf")
	if err != nil || string(got) != stripMail[:i]+stripMail[j:] {
		t.Errorf("one of two: %v\n%s", err, got)
	}
	got, err = Strip([]byte(stripMail), all, pick(all, 1, 2, 3))
	if err != nil || strings.Contains(string(got), "csv") || strings.Contains(string(got), "pdf") || !strings.Contains(string(got), "PNG") || !strings.HasSuffix(string(got), "--outer--\r\n--out--\r\nEpilogue\r\n") {
		t.Errorf("all files: %v\n%s", err, got)
	}
	// Other IDs, as JMAP gives them, name the same files.
	blobs := slices.Clone(all)
	for i := range blobs {
		blobs[i].ID = "blob" + blobs[i].ID
	}
	if again, err := Strip([]byte(stripMail), blobs, pick(blobs, 1, 2, 3)); err != nil || !bytes.Equal(again, got) {
		t.Errorf("by blob: %v", err)
	}
	// With nothing but files, a text stays in its place; bare line feeds and
	// a missing end are no trouble.
	only := "Subject: Scan\nContent-Type: multipart/mixed; boundary=b\n\n--b\nContent-Type: application/pdf; name=s.pdf\nContent-Disposition: attachment\n\nPDF\n"
	pr, _ = parse(strings.NewReader(only), false)
	if got, err = Strip([]byte(only), pr.attachments, pr.attachments); err != nil || strings.Contains(string(got), "PDF") {
		t.Errorf("only files: %v\n%s", err, got)
	}
}

func TestStripRefuses(t *testing.T) {
	file := "--b\r\nContent-Type: text/csv; name=a.csv\r\nContent-Disposition: attachment\r\n\r\none\r\n"
	for name, raw := range map[string]string{
		"signed":     "Subject: S\r\nContent-Type: multipart/signed; boundary=s\r\n\r\n--s\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\n\r\nHi\r\n" + file + "--b--\r\n--s\r\nContent-Type: application/pkcs7-signature; name=smime.p7s\r\n\r\nx\r\n--s--\r\n",
		"file alone": "Subject: F\r\nContent-Type: application/pdf; name=s.pdf\r\nContent-Disposition: attachment\r\n\r\nPDF\r\n",
	} {
		pr, err := parse(strings.NewReader(raw), false)
		if err != nil || len(pr.attachments) == 0 {
			t.Fatalf("%s: %v", name, err)
		}
		if out, err := Strip([]byte(raw), pr.attachments, pr.attachments[:1]); err != ErrCantStrip {
			t.Errorf("%s: %v\n%s", name, err, out)
		}
	}
	// A file the message itself doesn't have (it came out of a winmail.dat).
	pr, _ := parse(strings.NewReader(stripMail), false)
	if _, err := Strip([]byte(stripMail), append(slices.Clone(pr.attachments), Attachment{ID: "9", Name: "x"}), []Attachment{{ID: "9", Name: "x"}}); err != ErrCantStrip {
		t.Errorf("unknown file: %v", err)
	}
}

func TestIMAPCopyAs(t *testing.T) {
	for _, uidplus := range []bool{true, false} {
		set, cred, u := draftServer(t, uidplus)
		at := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
		if _, err := u.Append("Drafts", lit{bytes.NewReader([]byte(stripMail)), int64(len(stripMail))}, &imap.AppendOptions{Time: at, Flags: []imap.Flag{imap.FlagSeen, imap.FlagFlagged, "work"}}); err != nil {
			t.Fatal(err)
		}
		p, err := Open(set, cred, Options{AllowPrivate: true})
		if err != nil {
			t.Fatal(err)
		}
		defer p.Close()
		ctx := context.Background()
		boxes, _ := p.Mailboxes(ctx)
		page, err := p.Query(ctx, Query{MailboxID: boxes[0].ID, Limit: 5})
		if err != nil || len(page.Messages) != 1 {
			t.Fatalf("%v %+v", err, page)
		}
		old := page.Messages[0].ID
		now, err := p.(Copier).CopyAs(ctx, old, []byte(strings.Replace(stripMail, "Preamble", "Changed", 1)))
		if err != nil || now == "" || now == old {
			t.Fatalf("uidplus %v: %q %v", uidplus, now, err)
		}
		m, err := p.Get(ctx, now)
		if err != nil || !m.Seen || !m.Flagged || !slices.Contains(m.Keywords, "work") {
			t.Errorf("uidplus %v: flags %+v %v", uidplus, m, err)
		}
		raw := new(bytes.Buffer)
		r, err := p.(RawProvider).Raw(ctx, now)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = raw.ReadFrom(r)
		if !strings.Contains(raw.String(), "Changed") {
			t.Error("not the changed one")
		}
	}
}

// Over JMAP, as keel's mailboxes come, the copy keeps folder, labels and date.
func TestJMAPCopyAs(t *testing.T) {
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	var uploaded, asked string
	refuse := false
	mux.HandleFunc("/session", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"apiUrl":"%[1]s/api","uploadUrl":"%[1]s/up/{accountId}","downloadUrl":"%[1]s/blob/{blobId}","primaryAccounts":{"urn:ietf:params:jmap:mail":"a"}}`, srv.URL)
	})
	mux.HandleFunc("/up/a", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		uploaded = string(b)
		fmt.Fprint(w, `{"blobId":"B9"}`)
	})
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		switch {
		case strings.Contains(string(b), "Email/import") && refuse:
			fmt.Fprint(w, `{"methodResponses":[["Email/import",{"notCreated":{"i":{"type":"overQuota"}}},"i"]]}`)
		case strings.Contains(string(b), "Email/import"):
			asked = string(b)
			fmt.Fprint(w, `{"methodResponses":[["Email/import",{"created":{"i":{"id":"new"}}},"i"]]}`)
		default:
			fmt.Fprint(w, `{"methodResponses":[["Email/get",{"list":[{"id":"m","mailboxIds":{"in":true},"keywords":{"$seen":true,"work":true},"receivedAt":"2026-03-04T05:06:07Z"}]},"g"]]}`)
		}
	})
	p := newJMAP(Settings{JMAPURL: srv.URL + "/session"}, Credentials{}, Options{AllowPrivate: true})
	now, err := p.CopyAs(t.Context(), "m", []byte("Subject: Less\r\n\r\n"))
	if err != nil || now != "new" || uploaded != "Subject: Less\r\n\r\n" {
		t.Fatalf("%q %v, uploaded %q", now, err, uploaded)
	}
	for _, want := range []string{`"blobId":"B9"`, `"in":true`, `"$seen":true`, `"work":true`, `"receivedAt":"2026-03-04T05:06:07Z"`} {
		if !strings.Contains(asked, want) {
			t.Errorf("without %s: %s", want, asked)
		}
	}
	refuse = true
	if now, err := p.CopyAs(t.Context(), "m", []byte("x")); err == nil || now != "" {
		t.Errorf("refused: %q %v", now, err)
	}
}

// nested is a mail made to be slow: multiparts inside each other, each with
// a small file, and a long text at the bottom.
func nested(depth, size int, line string) []byte {
	var b bytes.Buffer
	b.WriteString("Subject: Deep\r\n")
	for i := range depth {
		fmt.Fprintf(&b, "Content-Type: multipart/mixed; boundary=b%d\r\n\r\n--b%d\r\nContent-Type: text/csv; name=f%d.csv\r\nContent-Disposition: attachment\r\n\r\n1;2\r\n--b%d\r\n", i, i, i, i)
	}
	b.WriteString("Content-Type: text/plain\r\n\r\n")
	b.Write(bytes.Repeat([]byte(line), size/len(line)))
	for i := depth - 1; i >= 0; i-- {
		fmt.Fprintf(&b, "--b%d--\r\n", i)
	}
	return b.Bytes()
}

// Nothing is left behind, however deep, and it doesn't take long.
func TestStripNested(t *testing.T) {
	for _, line := range []string{"Nothing out of the ordinary.\r\n", "\r\n", "--\r\n", "--b0x\r\n"} {
		raw := nested(45, 8<<20, line)
		pr, err := parse(bytes.NewReader(raw), false)
		if err != nil || len(pr.attachments) != 45 {
			t.Fatalf("%q: %v, %d files", line, err, len(pr.attachments))
		}
		start := time.Now()
		out, ok := without(raw, func() (gone [][]int) {
			for _, p := range pr.paths {
				gone = append(gone, p)
			}
			return gone
		}())
		if took := time.Since(start); took > 3*time.Second {
			t.Errorf("%q: took %v", line, took)
		}
		if !ok || bytes.Contains(out, []byte("text/csv")) {
			t.Errorf("%q: files are left", line)
		}
		if _, err := Strip(raw, pr.attachments, pr.attachments); err != nil {
			t.Errorf("%q: %v", line, err)
		}
	}
}

func BenchmarkStripNested(b *testing.B) {
	for name, line := range map[string]string{"text": "Nothing out of the ordinary in this line of the text.\r\n", "empty": "\r\n", "dashes": "--\r\n"} {
		b.Run(name, func(b *testing.B) { benchStrip(b, nested(45, 24<<20, line)) })
	}
}

func benchStrip(b *testing.B, raw []byte) {
	pr, err := parse(bytes.NewReader(raw), false)
	if err != nil {
		b.Fatal(err)
	}
	b.Run("parse", func(b *testing.B) {
		for b.Loop() {
			_, _ = parse(bytes.NewReader(raw), false)
		}
	})
	b.Run("without", func(b *testing.B) {
		gone := [][]int{}
		for _, a := range pr.attachments {
			gone = append(gone, pr.paths[a.ID])
		}
		for b.Loop() {
			if _, ok := without(raw, gone); !ok {
				b.Fatal("refused")
			}
		}
	})
	b.Run("strip", func(b *testing.B) {
		for b.Loop() {
			if _, err := Strip(raw, pr.attachments, pr.attachments); err != nil {
				b.Fatal(err)
			}
		}
	})
}
