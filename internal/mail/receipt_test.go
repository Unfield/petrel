package mail

import (
	"bytes"
	"strings"
	"testing"
)

func TestReadReceiptRoundTrip(t *testing.T) {
	raw, _, err := build(Outgoing{
		From:      Address{Email: "sam@petrel.test"},
		To:        []Address{{Email: "jonas@example.test"}},
		Subject:   "Gelesen: Plan",
		Text:      "Your message was read.",
		InReplyTo: "<abc@example.test>",
		Displayed: "abc@example.test",
	}, "petrel.test")
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	for _, want := range []string{"multipart/report", "report-type=disposition-notification", "Original-Message-ID: <abc@example.test>", "Disposition: manual-action/MDN-sent-manually; displayed"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in\n%s", want, s)
		}
	}
	p, err := parse(bytes.NewReader(raw), false)
	if err != nil {
		t.Fatal(err)
	}
	if !p.receipt || p.text == "" || len(p.attachments) != 0 {
		t.Errorf("receipt=%v text=%q attachments=%d", p.receipt, p.text, len(p.attachments))
	}
}

func TestDisplayed(t *testing.T) {
	for body, want := range map[string]bool{
		"Reporting-UA: Outlook\r\nDisposition: automatic-action/MDN-sent-automatically; displayed\r\n": true,
		"Disposition: manual-action/MDN-sent-manually;displayed/error\r\n":                             true,
		"Disposition: automatic-action/MDN-sent-automatically; deleted\r\n":                            false,
		"Final-Recipient: rfc822;a@b\r\n":                                                              false,
	} {
		if got := displayed([]byte(body)); got != want {
			t.Errorf("displayed(%q) = %v", body, got)
		}
	}
}
