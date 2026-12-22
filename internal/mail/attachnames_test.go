package mail

import (
	"slices"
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
	}}
	got := attachmentNames(bs)
	want := []string{"Rechnung.pdf", "photo.jpg", "text/calendar"}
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
	want := []string{"Rechnung.pdf", "text/calendar", "photo.jpg"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
