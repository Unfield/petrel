package mail

import (
	"strings"
	"testing"
)

const bounced = "From: MAILER-DAEMON@mail.petrel.test\r\nTo: sam@petrel.test\r\nSubject: Undelivered Mail Returned to Sender\r\nAuto-Submitted: auto-replied\r\nMIME-Version: 1.0\r\n" +
	"Content-Type: multipart/report; report-type=delivery-status; boundary=b\r\n\r\n" +
	"--b\r\nContent-Type: text/plain\r\n\r\nI'm sorry to have to inform you.\r\n" +
	"--b\r\nContent-Type: message/delivery-status\r\n\r\n" +
	"Reporting-MTA: dns; mail.petrel.test\r\nArrival-Date: Mon, 28 Dec 2026 09:00:00 +0100\r\n\r\n" +
	"Final-Recipient: rfc822; mia.chne@northwind.test\r\nOriginal-Recipient: rfc822;mia.chne@northwind.test\r\nAction: failed\r\nStatus: 5.1.1\r\nDiagnostic-Code: smtp; 550 5.1.1 <mia.chne@northwind.test>:\r\n    User unknown\r\n\r\n" +
	"Final-Recipient: rfc822; ok@northwind.test\r\nAction: relayed\r\nStatus: 2.0.0\r\n\r\n" +
	"Final-Recipient: rfc822; full@northwind.test\r\nAction: failed\r\nStatus: 5.0.0\r\nDiagnostic-Code: smtp; 552 5.2.2 Over quota\r\n" +
	"--b\r\nContent-Type: message/rfc822\r\n\r\nFrom: sam@petrel.test\r\nMessage-ID: <orig-1@petrel.test>\r\nSubject: Plan\r\n\r\nHi\r\n--b--\r\n"

func TestBounce(t *testing.T) {
	p, err := parse(strings.NewReader(bounced), false)
	if err != nil {
		t.Fatal(err)
	}
	b := p.bounce
	if b == nil || b.Delayed || b.Original != "orig-1@petrel.test" || len(b.To) != 2 {
		t.Fatalf("got %+v", b)
	}
	if b.To[0] != (BounceTo{"mia.chne@northwind.test", WhyUnknown, "550 5.1.1 <mia.chne@northwind.test>: User unknown"}) {
		t.Errorf("got %+v", b.To[0])
	}
	if b.To[1].Email != "full@northwind.test" || b.To[1].Why != WhyFull {
		t.Errorf("got %+v", b.To[1])
	}
	if len(p.attachments) != 1 || p.attachments[0].Type != "message/rfc822" {
		t.Errorf("the returned message stays to open: %+v", p.attachments)
	}
	// Its headers alone, as many servers send them, are no file to open.
	p, _ = parse(strings.NewReader(strings.Replace(bounced, "message/rfc822", "text/rfc822-headers", 1)), false)
	if p.bounce == nil || p.bounce.Original != "orig-1@petrel.test" || len(p.attachments) != 0 {
		t.Errorf("headers only: %+v %+v", p.bounce, p.attachments)
	}
	// Forwarding a message as an attachment is no bounce.
	p, _ = parse(strings.NewReader(strings.Replace(bounced, "message/delivery-status", "text/x-notes", 1)), false)
	if p.bounce != nil {
		t.Errorf("got %+v", p.bounce)
	}
}

func TestBounceOf(t *testing.T) {
	late := bounceOf([]byte("Reporting-MTA: dns; a\n\nFinal-Recipient: rfc822; a@b.test\nAction: delayed\nStatus: 4.4.1\n"))
	if late == nil || !late.Delayed || late.To[0].Why != WhyUnreachable {
		t.Errorf("got %+v", late)
	}
	for _, none := range []string{"", "garbage", "Reporting-MTA: dns; a\r\n\r\nFinal-Recipient: rfc822; a@b.test\r\nAction: delivered\r\nStatus: 2.0.0\r\n", "Final-Recipient: rfc822; nobody\r\nAction: failed\r\n"} {
		if b := bounceOf([]byte(none)); b != nil {
			t.Errorf("%q: got %+v", none, b)
		}
	}
	for code, want := range map[string]string{"5.1.2": WhyDomain, "5.1.10": WhyDomain, "5.7.1": WhyRefused, "5.7.26": WhyRefused, "5.3.4": WhySize, "4.4.7": WhyUnreachable, "5.6.0": "", "": ""} {
		if got := why(code, ""); got != want {
			t.Errorf("%s: got %q, want %q", code, got, want)
		}
	}
}
