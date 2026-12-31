package mail

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// within fails when reading a message made to be slow takes long, or much memory.
func within(t *testing.T, what string, raw string, check func(m *Message)) {
	t.Helper()
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	at := time.Now()
	m, _ := readPacked(t, raw)
	took := time.Since(at)
	runtime.ReadMemStats(&after)
	mb := (after.TotalAlloc - before.TotalAlloc) >> 20
	t.Logf("%s: %v, %d MB allocated for %d KB, %d files", what, took.Round(time.Millisecond), mb, len(raw)>>10, len(m.Attachments))
	if took > 3*time.Second || int(mb) > 40*(len(raw)>>20+1) {
		t.Errorf("%s: too much", what)
	}
	check(m)
}

func TestLimitsWhatIsUnpacked(t *testing.T) {
	few := func(what string) func(m *Message) {
		return func(m *Message) {
			if len(m.Attachments) > maxFiles+1 {
				t.Errorf("%s: %d files", what, len(m.Attachments))
			}
		}
	}
	const mb = 1 << 20
	one := slices.Concat(tnefAttr(2, attRendData, nil), tnefAttr(2, attTitle, []byte("winmail.dat\x00")), tnefAttr(2, attData, nil))
	within(t, "containers in winmail.dat", b64part("application/ms-tnef", "winmail.dat", tnefFileOf("IPM.Note", bytes.Repeat(one, 4*mb/len(one)))), func(m *Message) {
		few("containers")(m)
		// What isn't shown is still to be had.
		if m.Attachments[len(m.Attachments)-1].Name != "winmail.dat" || m.Attachments[len(m.Attachments)-1].ID != "1" {
			t.Errorf("the file itself is gone")
		}
	})
	nameless := slices.Concat(tnefAttr(2, attRendData, nil), tnefAttr(2, attData, nil))
	within(t, "files in winmail.dat", b64part("application/ms-tnef", "winmail.dat", tnefFileOf("IPM.Note", bytes.Repeat(nameless, 8*mb/len(nameless)))), few("files"))
	props := slices.Concat([]byte{0, 0, 0, 0x7f}, bytes.Repeat([]byte{3, 0, 1, 0x30, 0, 0, 0, 0}, mb))
	within(t, "properties", b64part("application/ms-tnef", "winmail.dat", tnefFileOf("IPM.Note", tnefAttr(1, attMessageProps, props))), few("properties"))
	within(t, "parts", "Content-Type: multipart/mixed; boundary=b\r\n\r\n"+strings.Repeat("--b\r\n\r\nx\r\n", 4*mb/11)+"--b--\r\n", few("parts"))
	within(t, "attached parts", "Content-Type: multipart/mixed; boundary=b\r\n\r\n"+strings.Repeat("--b\r\nContent-Type: a/b\r\n\r\nx\r\n", 4*mb/30)+"--b--\r\n", func(*Message) {})
	var deep strings.Builder
	for i := range 4 * mb / 60 {
		fmt.Fprintf(&deep, "Content-Type: multipart/mixed; boundary=b%d\r\n\r\n--b%d\r\n", i, i)
	}
	within(t, "parts in parts", deep.String(), few("deep"))
	var many strings.Builder
	many.WriteString("Content-Type: multipart/mixed; boundary=b\r\n\r\n")
	for range 300 {
		many.WriteString("--b\r\n" + b64part("application/ms-tnef", "winmail.dat", tnefFileOf("IPM.Note", tnefFile("a.txt", []byte("x")))))
	}
	within(t, "many containers", many.String()+"--b--\r\n", func(m *Message) {
		if got := names(m); len(got) != 300 || got[0] != "a.txt" || got[299] != "winmail.dat" {
			t.Errorf("many containers: %d files, %s … %s", len(got), got[0], got[len(got)-1])
		}
	})
}

// A message by JMAP with very many parts that each want fetching.
func TestLimitsWhatIsFetchedByJMAP(t *testing.T) {
	const n = 3000
	fetched := 0
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	mux.HandleFunc("/session", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"apiUrl":"%[1]s/api","downloadUrl":"%[1]s/blob/{blobId}","primaryAccounts":{"urn:ietf:params:jmap:mail":"a"}}`, srv.URL)
	})
	mux.HandleFunc("/blob/", func(w http.ResponseWriter, _ *http.Request) { fetched++; _, _ = w.Write([]byte("Gr\xfc\xdfe")) })
	mux.HandleFunc("/api", func(w http.ResponseWriter, _ *http.Request) {
		var parts, values []string
		for i := range n {
			parts = append(parts, fmt.Sprintf(`{"partId":"%d","blobId":"b%d","size":5,"type":"text/plain"}`, i, i))
			values = append(values, fmt.Sprintf(`"%d":{"value":"Gr��e","isEncodingProblem":true}`, i))
		}
		mdn := strings.TrimSuffix(strings.Repeat(`{"partId":"x","blobId":"m","size":5,"type":"message/disposition-notification"},`, n), ",")
		fmt.Fprintf(w, `{"methodResponses":[["Email/get",{"list":[{"id":"m","textBody":[%[1]s],"htmlBody":[%[1]s],"attachments":[%[3]s],"bodyValues":{%[2]s}}]},"g"]]}`, strings.Join(parts, ","), strings.Join(values, ","), mdn)
	})
	p := newJMAP(Settings{JMAPURL: srv.URL + "/session"}, Credentials{}, Options{AllowPrivate: true})
	m, err := p.Get(t.Context(), "m")
	if err != nil {
		t.Fatal(err)
	}
	if fetched != maxFetches || !strings.HasPrefix(m.Text, "Grüße\n") || strings.Count(m.Text, "\n") != maxParts-1 {
		t.Fatalf("%d fetched, %d lines, %.20q", fetched, strings.Count(m.Text, "\n"), m.Text)
	}
}
