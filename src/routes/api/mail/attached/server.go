// Package attached opens a message attached to another (an .eml file, as
// Outlook's and Gmail's "forward as attachment" send them), to read it in
// Petrel instead of downloading it.
package attached

import (
	"io"
	"net/url"
	"regexp"
	"time"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
	"petrel/internal/mail"
)

var Access = kit.SignedIn

// View is the attached message, cleaned to show.
type View struct {
	Subject     string               `json:"subject"`
	From        []mail.Address       `json:"from"`
	To          []mail.Address       `json:"to"`
	Cc          []mail.Address       `json:"cc"`
	Date        time.Time            `json:"date"`
	Body        mail.Body            `json:"body"`
	Attachments []app.AttachmentView `json:"attachments"`
}

var reCID = regexp.MustCompile(`(?i)(src\s*=\s*["']?)cid:([^"'\s>]+)`)

type In struct {
	ID   string `query:"id" validate:"required"`
	Part string `query:"part" validate:"required"`
}

func GET(ctx *kit.Ctx, in In) (View, error) {
	id, part := in.ID, in.Part
	account, local, ok := app.SplitID(id)
	if !ok {
		return View{}, kit.NotFound()
	}
	p, _, err := app.Current.Mail.Provider(ctx, app.UserID(ctx), account)
	if err != nil {
		return View{}, app.MailError(ctx, err)
	}
	_, body, err := p.Attachment(ctx, local, part)
	if err != nil {
		return View{}, app.MailError(ctx, err)
	}
	data, err := io.ReadAll(io.LimitReader(body, 25<<20))
	body.Close()
	if err != nil {
		return View{}, err
	}
	m, err := mail.ParseAttached(data)
	if err != nil {
		return View{}, kit.NotFound()
	}
	base := "/api/mail/attachment?id=" + url.QueryEscape(id) + "&part=" + url.QueryEscape(part) + "&inner="
	v := View{Subject: m.Subject, From: m.From, To: m.To, Cc: m.Cc, Date: m.Date, Body: mail.Clean(m), Attachments: []app.AttachmentView{}}
	// Its inline pictures come from inside the attachment.
	v.Body.HTML = reCID.ReplaceAllStringFunc(v.Body.HTML, func(s string) string {
		g := reCID.FindStringSubmatch(s)
		return g[1] + base + url.QueryEscape("cid:"+g[2])
	})
	for _, a := range m.Attachments {
		if a.Inline && a.CID != "" {
			continue
		}
		v.Attachments = append(v.Attachments, app.AttachmentView{Attachment: a, URL: base + url.QueryEscape(a.ID)})
	}
	return v, nil
}
