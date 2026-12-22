package mail

import (
	"bufio"
	"bytes"
	"strings"

	"github.com/emersion/go-message"
	gomail "github.com/emersion/go-message/mail"
)

// displayed says whether a disposition notification (RFC 8098) reports
// the message was shown, and not deleted or refused unread.
func displayed(body []byte) bool {
	s := bufio.NewScanner(bytes.NewReader(body))
	for s.Scan() {
		name, value, ok := strings.Cut(s.Text(), ":")
		if ok && strings.EqualFold(strings.TrimSpace(name), "Disposition") {
			_, kind, _ := strings.Cut(value, ";")
			return strings.EqualFold(strings.TrimSpace(strings.SplitN(kind, "/", 2)[0]), "displayed")
		}
	}
	return false
}

// writeReceipt writes a read receipt as RFC 8098 has it: the text for
// people, then the notification mail programs read.
func writeReceipt(buf *bytes.Buffer, h gomail.Header, m Outgoing) error {
	id := m.Displayed
	if !strings.HasPrefix(id, "<") {
		id = "<" + id + ">"
	}
	hdr := h.Header
	hdr.SetContentType("multipart/report", map[string]string{"report-type": "disposition-notification"})
	w, err := message.CreateWriter(buf, hdr)
	if err != nil {
		return err
	}
	if err := writePart(w, "text/plain", m.Text); err != nil {
		return err
	}
	var ph message.Header
	ph.SetContentType("message/disposition-notification", nil)
	ph.Set("Content-Transfer-Encoding", "7bit")
	report := "Reporting-UA: Petrel\r\n" +
		"Final-Recipient: rfc822;" + m.From.Email + "\r\n" +
		"Original-Message-ID: " + id + "\r\n" +
		"Disposition: manual-action/MDN-sent-manually; displayed\r\n"
	if err := writeBody(w, ph, []byte(report)); err != nil {
		return err
	}
	return w.Close()
}
