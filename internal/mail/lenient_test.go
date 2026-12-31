package mail

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// Messages as they come, with mistakes in them: their text, and their files.
func TestReadsWhatBreaksTheRules(t *testing.T) {
	mixed := func(parts ...string) string {
		return "Content-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\n" + strings.Join(parts, "\r\n--b\r\n") + "\r\n--b--\r\n"
	}
	hi, pdf := "Content-Type: text/plain\r\n\r\nHi", "Content-Type: application/pdf\r\nContent-Disposition: attachment; filename="
	for name, c := range map[string]struct {
		raw, text, html string
		files           []string
	}{
		"no charset named":          {raw: "Content-Type: text/plain\r\n\r\nGr\xfc\xdfe", text: "Grüße"},
		"unknown charset":           {raw: "Content-Type: text/plain; charset=x-none\r\n\r\nGr\xfc\xdfe", text: "Grüße"},
		"unknown charset in a part": {raw: mixed("Content-Type: text/plain; charset=x-none\r\n\r\nGr\xfc\xdfe"), text: "Grüße"},
		"charset in the HTML":       {raw: "Content-Type: text/html\r\n\r\n<meta charset=\"iso-8859-2\"><p>\xb1</p>", html: "<meta charset=\"iso-8859-2\"><p>ą</p>"},
		"UTF-8, partly broken":      {raw: "Content-Type: text/plain; charset=utf-8\r\n\r\nGrüße für \xfc dich", text: "Grüße für � dich"},
		"Windows as ISO 8859-1":     {raw: "Content-Type: text/plain; charset=iso-8859-1\r\n\r\n\x84Hallo\x93 5 \x80", text: "„Hallo“ 5 €"},
		"stray word in the type":    {raw: "Content-Type: text/html; charset=\"iso-8859-1\"; foo\r\n\r\n<p>\xfc</p>", html: "<p>ü</p>"},
		"half a type":               {raw: "Content-Type: text\r\n\r\nHi", text: "Hi"},
		"no boundary":               {raw: "Content-Type: multipart/mixed\r\n\r\nHi", text: "Hi"},
		"stray word in the parts":   {raw: "Content-Type: multipart/mixed; boundary=b; foo\r\n\r\n--b\r\n" + hi + "\r\n--b--\r\n", text: "Hi"},
		"text with a name":          {raw: mixed("Content-Type: text/plain; name=text.txt\r\nContent-Disposition: inline; filename=text.txt\r\n\r\nHi", pdf+"a.pdf\r\n\r\nx"), text: "Hi", files: []string{"a.pdf"}},
		"a text file":               {raw: mixed(hi, "Content-Type: text/plain; name=log.txt\r\n\r\nlog"), text: "Hi", files: []string{"log.txt"}},
		"name with spaces":          {raw: mixed(hi, pdf+"Meine Rechnung.pdf\r\n\r\nx"), text: "Hi", files: []string{"Meine Rechnung.pdf"}},
		"name in Windows-1252":      {raw: mixed(hi, pdf+"\"M\xfcller.pdf\"\r\n\r\nx"), text: "Hi", files: []string{"Müller.pdf"}},
		"flowed":                    {raw: "Content-Type: text/plain; format=flowed\r\n\r\nOne line \r\ngoes on.\r\n\r\n> quoted \r\n> too\r\n answered\r\n-- \r\nSam", text: "One line goes on.\n\n> quoted too\nanswered\n-- \nSam"},
		"flowed, DelSp":             {raw: "Content-Type: text/plain; format=flowed; delsp=yes\r\n\r\nhttps://a.test/lo \r\nng", text: "https://a.test/long"},
		"broken lines, not flowed":  {raw: "Content-Type: text/plain\r\n\r\nOne \r\ntwo", text: "One \r\ntwo"},
	} {
		p, err := parse(strings.NewReader(c.raw), true)
		if p == nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		var files []string
		for _, a := range p.attachments {
			files = append(files, a.Name)
		}
		if p.text != c.text || p.html != c.html || !slices.Equal(files, c.files) {
			t.Errorf("%s: text %q, HTML %q, files %q", name, p.text, p.html, files)
		}
	}
}

func TestLooseAddresses(t *testing.T) {
	for raw, want := range map[string][]Address{
		"Meier, Hans <h@x.test>; b@x.test":                         {{Name: "Meier, Hans", Email: "h@x.test"}, {Email: "b@x.test"}},
		`"Meier; Hans" <h@x.test>, =?utf-8?q?J=C3=B6?= <j@x.test>`: {{Name: "Meier; Hans", Email: "h@x.test"}, {Name: "Jö", Email: "j@x.test"}},
		"@bad, c@x.test, nobody":                                   {{Email: "c@x.test"}},
	} {
		if got := looseAddresses(raw); !slices.Equal(got, want) {
			t.Errorf("%q: %+v", raw, got)
		}
	}
	// As a JMAP server reads the same.
	got := addrs([]jmapAddr{{Name: "Meier"}, {Name: "Hans", Email: "h@x.test"}, {Email: "a@x.test; b@x.test"}})
	if want := []Address{{Name: "Meier, Hans", Email: "h@x.test"}, {Email: "a@x.test"}, {Email: "b@x.test"}}; !slices.Equal(got, want) {
		t.Errorf("JMAP: %+v", got)
	}
}

// A server that couldn't read the characters of a text: its bytes are read
// again. Text broken for terminals is joined.
func TestJMAPReadsTextAgain(t *testing.T) {
	var asked struct {
		MethodCalls [][]json.RawMessage `json:"methodCalls"`
	}
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	mux.HandleFunc("/session", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"apiUrl":"%[1]s/api","downloadUrl":"%[1]s/blob/{blobId}","primaryAccounts":{"urn:ietf:params:jmap:mail":"a"}}`, srv.URL)
	})
	mux.HandleFunc("/blob/b1", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("Gr\xfc\xdfe")) })
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&asked)
		fmt.Fprint(w, `{"methodResponses":[["Email/get",{"list":[{"id":"m",
			"textBody":[{"partId":"1","blobId":"b1","size":5,"type":"text/plain"},{"partId":"2","blobId":"b2","size":9,"type":"text/plain","headers":[{"name":"Content-Type","value":" text/plain; format=flowed"}]}],
			"htmlBody":[{"partId":"1","blobId":"b1","size":5,"type":"text/plain"},{"partId":"2","blobId":"b2","size":9,"type":"text/plain","headers":[{"name":"Content-Type","value":" text/plain; format=flowed"}]}],
			"attachments":[],"bodyValues":{"1":{"value":"Gr��e","isEncodingProblem":true},"2":{"value":"One \nline"}}}]},"g"]]}`)
	})
	p := newJMAP(Settings{JMAPURL: srv.URL + "/session"}, Credentials{}, Options{AllowPrivate: true})
	m, err := p.Get(t.Context(), "m")
	if err != nil {
		t.Fatal(err)
	}
	if m.Text != "Grüße\nOne line" || m.HTML != "" {
		t.Fatalf("text %q, HTML %q", m.Text, m.HTML)
	}
	if !strings.Contains(string(asked.MethodCalls[0][1]), `"headers"`) {
		t.Fatal("doesn't ask for the parts' headers")
	}
}
