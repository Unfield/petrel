package mail

import (
	"slices"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"
)

func TestAttachmentNames(t *testing.T) {
	part := func(typ, sub, name, disp, id string) *imap.BodyStructureSinglePart {
		p := &imap.BodyStructureSinglePart{Type: typ, Subtype: sub, Params: map[string]string{}, ID: id}
		if name != "" {
			p.Params["name"] = name
		}
		if disp != "" {
			p.Extended = &imap.BodyStructureSinglePartExt{Disposition: &imap.BodyStructureDisposition{Value: disp, Params: map[string]string{}}}
		}
		return p
	}
	bs := &imap.BodyStructureMultiPart{Subtype: "mixed", Children: []imap.BodyStructure{
		&imap.BodyStructureMultiPart{Subtype: "alternative", Children: []imap.BodyStructure{
			part("text", "plain", "", "", ""),
			part("text", "html", "", "", ""),
		}},
		part("image", "png", "logo.png", "inline", "<logo@x>"),
		part("application", "pdf", "Rechnung.pdf", "attachment", ""),
		part("image", "jpeg", "photo.jpg", "", ""),
		part("text", "calendar", "", "attachment", ""),
		part("image", "jpeg", "", "attachment", ""),
		part("image", "jpeg", "", "attachment", ""),
		part("image", "jpeg", "IMG_1.jpeg", "inline", ""),
		part("application", "pdf", "Plan.pdf", "inline", "<plan@x>"),
	}}
	got := attachmentNames(bs)
	want := []string{"Rechnung.pdf", "photo.jpg", "attachment.ics", "attachment.jpg", "attachment-2.jpg", "IMG_1.jpeg", "Plan.pdf"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	if n := attachmentNames(part("text", "plain", "", "", "")); len(n) != 0 {
		t.Fatalf("plain text: %q", n)
	}
}

func TestJMAPSummaryFiles(t *testing.T) {
	e := jmapEmail{ID: "m1", Attachments: []jmapPart{
		{Name: "Rechnung.pdf", Type: "application/pdf", Disposition: "attachment"},
		{Name: "logo.png", Type: "image/png", Disposition: "inline", CID: "<logo>"},
		{Name: "pic.png", Type: "image/png", CID: "<pic>"},
		{Type: "text/calendar", Disposition: "attachment"},
		{Type: "message/disposition-notification"},
		{Name: "photo.jpg", Type: "image/jpeg"},
	}}
	got := e.summary().Files
	want := []string{"Rechnung.pdf", "attachment.ics", "photo.jpg"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// An attachment without a name has the same one in the message as in the
// list, which is how the files view finds it.
func TestUnnamedInMessage(t *testing.T) {
	raw := "Content-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nContent-Type: text/plain\r\n\r\nHi\r\n"
	for _, h := range []string{"image/jpeg\r\nContent-Disposition: inline", "text/calendar\r\nContent-Disposition: attachment", "image/jpeg\r\nContent-Disposition: attachment", "image/jpeg\r\nContent-Disposition: attachment"} {
		raw += "--b\r\nContent-Type: " + h + "\r\n\r\nx\r\n"
	}
	p, err := parse(strings.NewReader(raw+"--b--\r\n"), false)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, a := range p.attachments {
		if !a.Inline {
			got = append(got, a.Name)
		}
	}
	if want := []string{"attachment.ics", "attachment.jpg", "attachment-2.jpg"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
