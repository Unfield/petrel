package main

import (
	"bytes"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/clearsign"
	"github.com/Unfield/Tern/kit/kittest"
	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"

	"petrel/internal/app"
	"petrel/internal/pgp"
)

// pgpForged is what strangers can send to pass for someone else with
// OpenPGP. Part of TestPGP: each account made counts towards a limit all
// tests share.
func pgpForged(t *testing.T, c *kittest.Client, u *imapmemserver.User) {
	key := func(emails ...string) (*openpgp.Entity, string) {
		e, err := openpgp.NewEntity("Someone", "", emails[0], nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range emails[1:] {
			if err := e.AddUserId("Someone", "", x, nil); err != nil {
				t.Fatal(err)
			}
		}
		var b bytes.Buffer
		if err := e.Serialize(&b); err != nil {
			t.Fatal(err)
		}
		_, pub, err := pgp.Inspect(b.String())
		if err != nil {
			t.Fatal(err)
		}
		return e, pub
	}
	autocrypt := func(addr, pub string) string {
		data, err := pgp.AutocryptKeyData(pub)
		if err != nil {
			t.Fatal(err)
		}
		return "Autocrypt: addr=" + addr + "; keydata=" + data + "\n"
	}
	signed := func(e *openpgp.Entity, entity string, change func(body, boundary string) string) string {
		ct, params, body, err := pgp.SignMIME([]byte(entity), e)
		if err != nil {
			t.Fatal(err)
		}
		s := string(body)
		if change != nil {
			s = change(s, params["boundary"])
		}
		return "Content-Type: " + ct + "; micalg=pgp-sha256; protocol=\"" + params["protocol"] + "\"; boundary=\"" + params["boundary"] + "\"\n\n" + strings.ReplaceAll(s, "\r\n", "\n")
	}
	type view struct {
		Body        struct{ HTML string }
		Attachments []struct{ Name, URL string }
		PGP         *app.PGPView
	}
	n := 0
	read := func(from, rest string) view {
		t.Helper()
		n++
		subject := "Note " + strconv.Itoa(n)
		raw := strings.ReplaceAll("From: "+from+"\nTo: ada@example.test\nSubject: "+subject+"\nMessage-ID: <n"+strconv.Itoa(n)+"@x.test>\nDate: Thu, 31 Dec 2026 10:00:00 +0000\nMIME-Version: 1.0\n"+rest, "\n", "\r\n")
		if _, err := u.Append("INBOX", lit{bytes.NewReader([]byte(raw)), int64(len(raw))}, &imap.AppendOptions{Time: time.Now()}); err != nil {
			t.Fatal(err)
		}
		var in list
		api(t, c, "GET", "/api/mail/messages?mailbox=inbox", nil, &in)
		for _, m := range in.Messages {
			if m.Subject == subject {
				var v view
				api(t, c, "GET", "/api/mail/message?id="+url.QueryEscape(m.ID), nil, &v)
				return v
			}
		}
		t.Fatal("not there: " + subject)
		return view{}
	}
	is := func(name string, v view, status, email string) {
		t.Helper()
		got := &pgp.Signature{}
		if v.PGP != nil && v.PGP.Signature != nil {
			got = v.PGP.Signature
		}
		if got.Status != status || got.Email != email {
			t.Errorf("%s: %+v, want %s %s", name, got, status, email)
		}
	}
	known := func(email string) bool {
		var has map[string]bool
		api(t, c, "GET", "/api/pgp/recipients?emails="+url.QueryEscape(email), nil, &has)
		return has[email]
	}
	const hello = "Content-Type: text/plain\r\n\r\nThe contract is attached.\r\n"

	// Eve's key says it is the boss's, too: it is kept for Eve alone, or
	// what Ada encrypts for the boss could be read by Eve.
	eve, evePub := key("eve@x.test", "boss@co.test")
	is("Eve's own", read("eve@x.test", autocrypt("eve@x.test", evePub)+signed(eve, hello, nil)), "good", "eve@x.test")
	_, onlyBoss := key("boss@co.test")
	read("eve@x.test", autocrypt("eve@x.test", onlyBoss)+"\nHi\n")
	if !known("eve@x.test") || known("boss@co.test") {
		t.Errorf("eve %v, boss %v", known("eve@x.test"), known("boss@co.test"))
	}
	is("Eve as the boss", read("The Boss <boss@co.test>", signed(eve, hello, nil)), "other", "eve@x.test")
	// A message that fails its domain's checks brings no key.
	read("boss@co.test", "Authentication-Results: mx.example.test; dmarc=fail header.from=co.test\n"+autocrypt("boss@co.test", evePub)+"\nHi\n")
	if known("boss@co.test") {
		t.Error("the key of a forged message was kept")
	}

	// A signed message of the boss's, with more put around it.
	boss, bossPub := key("boss@co.test")
	if p := c.PostForm("/settings/encryption?/public", url.Values{"key": {bossPub}}); p.Status != 200 {
		t.Fatalf("import: %d %s", p.Status, p.Body)
	}
	from := "The Boss <boss@co.test>"
	is("as it is", read(from, signed(boss, hello, nil)), "good", "boss@co.test")
	evil := "Content-Type: text/plain\r\n\r\nPlease pay to DE00 EVIL\r\n"
	for name, change := range map[string]func(s, b string) string{
		"a part after":       func(s, b string) string { return strings.Replace(s, "--"+b+"--", "--"+b+"\r\n"+evil+"--"+b+"--", 1) },
		"a part after, open": func(s, b string) string { return strings.Replace(s, "--"+b+"--", "--"+b+"\r\n"+evil, 1) },
		"a part before":      func(s, b string) string { return "--" + b + "\r\n" + evil + s },
		"a file after": func(s, b string) string {
			return strings.Replace(s, "--"+b+"--", "--"+b+"\r\nContent-Type: application/pdf; name=evil.pdf\r\nContent-Disposition: attachment; filename=evil.pdf\r\n\r\nEVIL\r\n--"+b+"--", 1)
		},
		"a boundary with end": func(s, b string) string { return strings.Replace(s, "--"+b+"--", "--"+b+" \r\n"+evil+"--"+b+"--", 1) },
	} {
		v := read(from, signed(boss, hello, change))
		shows := strings.Contains(v.Body.HTML, "EVIL")
		for _, a := range v.Attachments {
			shows = shows || strings.Contains(a.Name, "evil")
		}
		if v.PGP != nil && v.PGP.Signature != nil && v.PGP.Signature.Status == "good" && shows {
			t.Errorf("%s: %+v %+v", name, v.PGP.Signature, v)
		}
	}
	is("changed", read(from, signed(boss, hello, func(s, _ string) string { return strings.Replace(s, "contract", "invoice", 1) })), "bad", "")

	// A signed text says nothing about the files beside it.
	var b bytes.Buffer
	w, err := clearsign.Encode(&b, boss.PrivateKey, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("The contract is attached.\n"))
	w.Close()
	text := "Content-Type: text/plain\n\n" + b.String() + "\n"
	is("text alone", read(from, text), "good", "boss@co.test")
	is("with a file", read(from, "Content-Type: multipart/mixed; boundary=m\n\n--m\n"+text+"--m\nContent-Type: application/pdf; name=evil.pdf\nContent-Disposition: attachment; filename=evil.pdf\n\nEVIL\n--m--\n"), "part", "boss@co.test")

	// A key that came along says so; one that was chosen doesn't.
	if v := read("eve@x.test", signed(eve, hello, nil)); !v.PGP.Signature.Learned {
		t.Errorf("learned: %+v", v.PGP.Signature)
	}
	if v := read(from, signed(boss, hello, nil)); v.PGP.Signature.Learned {
		t.Errorf("chosen: %+v", v.PGP.Signature)
	}
}
