package pgp

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
)

func keys(t *testing.T, name, email string) (*openpgp.Entity, string) {
	t.Helper()
	priv, pub, k, err := Generate(name, email, "secret "+name)
	if err != nil {
		t.Fatal(err)
	}
	if k.Emails[0] != email || !k.CanEncrypt || !k.Private {
		t.Fatalf("key: %+v", k)
	}
	if _, err := Unlock(priv, "wrong"); err != ErrPassphrase {
		t.Errorf("wrong passphrase: %v", err)
	}
	e, err := Unlock(priv, "secret "+name)
	if err != nil {
		t.Fatal(err)
	}
	return e, pub
}

func TestRoundTrip(t *testing.T) {
	ada, adaPub := keys(t, "Ada", "ada@example.test")
	bob, bobPub := keys(t, "Bob", "bob@example.test")
	adaKey, _ := Read(adaPub)
	bobKey, _ := Read(bobPub)
	entity := []byte("Content-Type: text/plain; charset=utf-8\r\n\r\nHello Bob,\r\nthe plan is on.\r\n")

	// Encrypted to Bob (and Ada, for her Sent), signed by Ada.
	ct, params, body, err := EncryptMIME(entity, openpgp.EntityList{bobKey, adaKey}, ada)
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte("From: ada@example.test\r\nContent-Type: " + ct + "; protocol=\"" + params["protocol"] + "\"; boundary=\"" + params["boundary"] + "\"\r\n\r\n")
	raw = append(raw, body...)
	o := Open(raw, openpgp.EntityList{bob}, openpgp.EntityList{adaKey})
	if o.Kind != "encrypted" || o.Err != nil || !bytes.Equal(o.Inner, entity) {
		t.Fatalf("decrypt: %+v %q", o, o.Inner)
	}
	if o.Signature == nil || o.Signature.Status != "good" || o.Signature.Fingerprint != describe(ada).Fingerprint {
		t.Errorf("signature: %+v", o.Signature)
	}
	if o := Open(raw, nil, nil); o.Kind != "encrypted" || o.Err != ErrNoKey {
		t.Errorf("locked: %+v", o)
	}
	eve, _ := keys(t, "Eve", "eve@example.test")
	if o := Open(raw, openpgp.EntityList{eve}, nil); o.Err == nil {
		t.Error("someone else read it")
	}

	// Signed only.
	ct, params, body, err = SignMIME(entity, ada)
	if err != nil {
		t.Fatal(err)
	}
	raw = []byte("Content-Type: " + ct + "; micalg=pgp-sha256; protocol=\"" + params["protocol"] + "\"; boundary=\"" + params["boundary"] + "\"\r\n\r\n")
	raw = append(raw, body...)
	if o := Open(raw, nil, openpgp.EntityList{adaKey}); o.Kind != "signed" || o.Signature.Status != "good" || !bytes.Equal(o.Inner, entity) {
		t.Errorf("signed: %+v", o)
	}
	if o := Open(raw, nil, nil); o.Signature.Status != "unknown" {
		t.Errorf("unknown signer: %+v", o.Signature)
	}
	tampered := bytes.Replace(raw, []byte("plan is on"), []byte("plan is off"), 1)
	if o := Open(tampered, nil, openpgp.EntityList{adaKey}); o.Signature.Status != "bad" {
		t.Errorf("tampered: %+v", o.Signature)
	}

	// Autocrypt.
	data, err := AutocryptKeyData(bobPub)
	if err != nil {
		t.Fatal(err)
	}
	email, pub, err := FromAutocrypt("addr=bob@example.test; prefer-encrypt=mutual; keydata=" + data)
	if err != nil || email != "bob@example.test" || !strings.Contains(pub, "PUBLIC KEY") {
		t.Errorf("autocrypt: %q %v", email, err)
	}
	_ = bob
}

// A message is only as good as its end: that is where its signature is
// checked. One too large to be read whole isn't shown as signed.
func TestTooLarge(t *testing.T) {
	ada, adaPub := keys(t, "Ada", "ada@example.test")
	adaKey, _ := Read(adaPub)
	for _, size := range []int{1000, maxSize + 1} {
		var b bytes.Buffer
		w, err := openpgp.Encrypt(&b, openpgp.EntityList{adaKey}, ada, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(bytes.Repeat([]byte("a"), size)); err != nil {
			t.Fatal(err)
		}
		w.Close()
		plain, sig, err := Decrypt(b.Bytes(), openpgp.EntityList{ada}, openpgp.EntityList{adaKey})
		if ok := size <= maxSize; ok != (err == nil) || ok && (len(plain) != size || sig.Status != "good") || !ok && sig != nil {
			t.Errorf("%d bytes: %d, %+v, %v", size, len(plain), sig, err)
		}
		// Cut short, or changed: nothing of it is shown.
		for _, broken := range [][]byte{b.Bytes()[:b.Len()-30], append(bytes.Clone(b.Bytes()[:b.Len()-5]), 1, 2, 3, 4, 5)} {
			if plain, sig, err := Decrypt(broken, openpgp.EntityList{ada}, openpgp.EntityList{adaKey}); err == nil {
				t.Errorf("broken: %d bytes, %+v", len(plain), sig)
			}
		}
	}
}

func TestExpiredKey(t *testing.T) {
	past := time.Now().AddDate(-2, 0, 0)
	c := config()
	c.Time, c.KeyLifetimeSecs = func() time.Time { return past }, 24*60*60
	e, err := openpgp.NewEntity("Old", "", "old@example.test", c)
	if err != nil {
		t.Fatal(err)
	}
	var sig bytes.Buffer
	if err := openpgp.ArmoredDetachSign(&sig, e, strings.NewReader("Hi"), c); err != nil {
		t.Fatal(err)
	}
	if s := VerifyDetached([]byte("Hi"), sig.Bytes(), openpgp.EntityList{e}); s.Status != "expired" {
		t.Errorf("%+v", s)
	}
	if s := VerifyDetached([]byte("Ho"), sig.Bytes(), openpgp.EntityList{e}); s.Status == "good" || s.Status == "expired" {
		t.Errorf("changed: %+v", s)
	}
}
