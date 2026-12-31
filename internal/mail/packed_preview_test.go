package mail

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"petrel/internal/devpop3"
)

// der is an element around its content.
func der(tag byte, content ...[]byte) []byte {
	var c []byte
	for _, x := range content {
		c = append(c, x...)
	}
	return append([]byte{tag, 0x83, byte(len(c) >> 16), byte(len(c) >> 8), byte(len(c))}, c...)
}

// signedAs is S/MIME signed data around a message, its signature left out.
func signedAs(msg string) []byte {
	data := []byte{0x06, 0x09, 0x2a, 0x86, 0x48, 0x86, 0xf7, 0x0d, 0x01, 0x07, 0x01}
	return der(0x30, []byte{0x06, 0x09}, oidSigned, der(0xa0, der(0x30, []byte{2, 1, 1}, []byte{0x31, 0}, der(0x30, data, der(0xa0, der(0x04, []byte(msg)))), der(0x31))))
}

func TestPreviewOfPackedMessages(t *testing.T) {
	long := signedAs("Content-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nContent-Type: text/plain\r\n\r\nThe contract is attached.\r\n--b\r\nContent-Type: application/pdf; name=c.pdf\r\n\r\n" + strings.Repeat("0123456789\r\n", 20000) + "--b--\r\n")
	for name, c := range map[string]struct {
		file string
		b    []byte
		want string
	}{
		"DER":       {"signed.p7m", nil, "Signierte Grüße"},
		"BER":       {"signed-ber.p7m", nil, "Signierte Grüße"},
		"encrypted": {"encrypted.p7m", nil, ""},
		"long":      {"", long, "The contract is attached."},
		"twice":     {"", signedAs(b64part("application/pkcs7-mime", "smime.p7m", long)), "The contract is attached."},
	} {
		b := c.b
		if c.file != "" {
			var err error
			if b, err = os.ReadFile("testdata/" + c.file); err != nil {
				t.Fatal(err)
			}
		}
		raw := b64part("application/pkcs7-mime", "smime.p7m", b)
		if got := rawPreview([]byte(raw)); got != c.want {
			t.Errorf("%s: %q", name, got)
		}
		if got := rawPreview([]byte(raw[:min(len(raw), 8192)])); got != c.want {
			t.Errorf("%s, its beginning: %q", name, got)
		}
		for n := range min(len(b), 2000) { // cut off, or damaged
			signedStart(b[:n])
			x := append([]byte{}, b[:min(len(b), 2000)]...)
			x[n] ^= 0xff
			signedStart(x)
		}
	}
}

func TestListPreviewOfPackedMessages(t *testing.T) {
	s, c, u := testServer(t)
	head := "From: Eva <eva@example.test>\r\nSubject: Signed\r\nMessage-ID: <s@x>\r\nMIME-Version: 1.0\r\nDate: Mon, 16 Nov 2026 10:00:00 +0000\r\n"
	style := "Content-Type: text/html\r\n\r\n<style>" + strings.Repeat(".a{color:red}\r\n", 1000) + "</style><p>After the styles</p>"
	add := func(raw string) { appendRaw(t, u, "INBOX", strings.ReplaceAll(raw, "\r\n", "\n")) }
	add(head + b64part("application/pkcs7-mime", "smime.p7m", signedAs("Content-Type: text/plain\r\n\r\nShort and signed.\r\n")))
	add(strings.Replace(head, "16 Nov", "15 Nov", 1) + b64part("application/pkcs7-mime", "smime.p7m", signedAs(style)))
	p, err := Open(s, c, Options{AllowPrivate: true})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	page, err := p.Query(t.Context(), Query{MailboxID: encBox("INBOX"), Limit: 10})
	if err != nil || len(page.Messages) != 2 {
		t.Fatalf("%+v %v", page, err)
	}
	if a, b := page.Messages[0].Preview, page.Messages[1].Preview; a != "Short and signed." || b != "After the styles" {
		t.Errorf("IMAP: %q, %q", a, b)
	}
	if m, err := p.Get(t.Context(), page.Messages[0].ID); err != nil || m.Preview != "Short and signed." {
		t.Errorf("opened: %+v %v", m, err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go devpop3.Serve(ln, addr(s.Incoming))
	s.Protocol, s.Incoming = POP3, Server{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Security: Plain}
	pop, err := Open(s, c, Options{AllowPrivate: true, Flags: &memFlags{m: map[string][2]bool{}}})
	if err != nil {
		t.Fatal(err)
	}
	if page, err = pop.Query(t.Context(), Query{Limit: 10}); err != nil || len(page.Messages) != 2 || page.Messages[1].Preview != "Short and signed." {
		t.Errorf("POP3: %+v %v", page, err)
	}
}

// By JMAP the file is asked for once, and not where the list says something.
func TestJMAPPreviewOfPackedMessages(t *testing.T) {
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	mux.HandleFunc("/session", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"apiUrl":"%[1]s/api","downloadUrl":"%[1]s/blob/{blobId}","primaryAccounts":{"urn:ietf:params:jmap:mail":"a"}}`, srv.URL)
	})
	var asked atomic.Int32
	mux.HandleFunc("/blob/one", func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		_, _ = w.Write(signedAs("Content-Type: text/plain\r\n\r\nSigned words\r\n"))
	})
	mux.HandleFunc("/blob/", func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(100)
		http.NotFound(w, nil)
	})
	list := []map[string]any{
		{"id": "a", "attachments": []map[string]any{{"blobId": "one", "type": "application/pkcs7-mime", "name": "smime.p7m"}}},
		{"id": "b", "preview": "Known", "attachments": []map[string]any{{"blobId": "two", "type": "application/pkcs7-mime", "name": "smime.p7m"}}},
		{"id": "c", "attachments": []map[string]any{{"blobId": "three", "type": "application/pdf", "name": "a.pdf"}}},
	}
	// As a real server, it answers what is asked for and says nothing of the rest.
	only := func(m map[string]any, asked any) map[string]any {
		out := map[string]any{}
		for _, k := range asked.([]any) {
			if v, ok := m[k.(string)]; ok {
				out[k.(string)] = v
			}
		}
		return out
	}
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ MethodCalls [][]any }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Error(err)
		}
		out := [][]any{}
		for _, c := range in.MethodCalls {
			args, res := c[1].(map[string]any), map[string]any{"list": []any{}}
			switch c[0] {
			case "Email/query":
				res = map[string]any{"ids": []string{"a", "b", "c"}, "total": 3}
			case "Email/get":
				got := []any{}
				for _, m := range list {
					e := only(m, args["properties"])
					if parts, ok := e["attachments"].([]map[string]any); ok {
						some := []any{}
						for _, x := range parts {
							some = append(some, only(x, args["bodyProperties"]))
						}
						e["attachments"] = some
					}
					got = append(got, e)
				}
				res = map[string]any{"list": got}
			}
			out = append(out, []any{c[0], res, c[2]})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"methodResponses": out})
	})
	check := func(where string, list []Summary, err error) {
		t.Helper()
		got := map[string]string{}
		for _, s := range list {
			got[s.ID] = s.Preview
		}
		if err != nil || len(list) != 3 || got["a"] != "Signed words" || got["b"] != "Known" || got["c"] != "" {
			t.Errorf("%s: %q %v", where, got, err)
		}
	}
	for _, conversation := range []bool{false, true} {
		asked.Store(0)
		p := newJMAP(Settings{JMAPURL: srv.URL + "/session"}, Credentials{}, Options{AllowPrivate: true})
		for range 2 {
			if conversation {
				list, err := p.Thread(t.Context(), "a")
				check("conversation", list, err)
			} else {
				page, err := p.Query(t.Context(), Query{Limit: 10})
				check("list", page.Messages, err)
			}
		}
		if n := asked.Load(); n != 1 {
			t.Errorf("conversation %v: asked for files: %d", conversation, n)
		}
	}
}
