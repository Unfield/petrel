// Package send sends a message from one of the user's accounts.
package send

import (
	"context"
	"net/http"
	"time"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
	"petrel/internal/mail"
)

var Access = kit.SignedIn

type Out struct {
	Sent bool `json:"sent"`
	// Copies is how many messages went out: one for each recipient when
	// sent separately.
	Copies int `json:"copies"`
}

func POST(ctx *kit.Ctx, in app.Draft) (Out, error) {
	user := app.UserID(ctx)
	p, m, err := app.Current.Mail.Outgoing(ctx, user, in, true)
	if err != nil {
		return Out{}, err
	}
	if len(m.To)+len(m.Cc)+len(m.Bcc) == 0 {
		return Out{}, kit.Error(http.StatusBadRequest, ctx.T("e.noRecipient"))
	}
	// Embedded images, such as a signature's logo, go as images of their own.
	var inline []mail.File
	m.HTML, inline = mail.InlineImages(m.HTML, m.From.Email)
	m.Attachments = append(m.Attachments, inline...)
	list := []mail.Outgoing{m}
	if in.Separately {
		if err := app.CheckSeparately(ctx, in, m); err != nil {
			return Out{}, err
		}
		list = app.Separately(m)
	}
	bg := context.WithoutCancel(ctx)
	for i := range list {
		if in.FollowUp > 0 {
			app.PrepareFollowUp(&list[i])
		}
		if err := p.Send(ctx, list[i]); err != nil {
			if i == 0 {
				return Out{}, app.MailError(ctx, err)
			}
			// Some went: those aren't sent again, the rest are named.
			return Out{}, kit.Error(http.StatusBadGateway, ctx.T("e.separatelyPart", map[string]any{"n": i, "x": list[i].To[0].Email, "err": err.Error()}))
		}
		_ = app.Current.Mail.AddFollowUp(bg, user, in.AccountID, list[i], time.Now(), in.FollowUp)
	}
	if a, id, ok := app.SplitID(in.DraftID); ok && a == in.AccountID {
		_ = p.Destroy(bg, []string{id}) // sent: the draft goes
	}
	if a, id, ok := app.SplitID(in.ReplyTo); ok && a == in.AccountID {
		_ = p.SetKeywords(bg, []string{id}, []string{"$answered"}, nil)
	}
	app.Current.Mail.Remember(bg, user, append(append(m.To, m.Cc...), m.Bcc...), 3)
	app.Current.Mail.DropUploads(bg, user, in.Attachments)
	return Out{Sent: true, Copies: len(list)}, nil
}
