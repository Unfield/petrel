// Package attachment downloads an attachment, or serves an inline image.
package attachment

import (
	"bytes"
	"io"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
	"petrel/internal/mail"
)

var Access = kit.SignedIn

func GET(ctx *kit.Ctx) error {
	q := ctx.URL().Query()
	account, id, ok := app.SplitID(q.Get("id"))
	if !ok {
		return kit.NotFound()
	}
	var att mail.Attachment
	var body io.ReadCloser
	if q.Get("pgp") != "" {
		// Inside an encrypted message: decrypted again for each download.
		a, data, err := app.Current.Mail.DecryptedPart(ctx, app.UserID(ctx), q.Get("id"), q.Get("part"))
		if err != nil {
			return err
		}
		att, body = a, io.NopCloser(bytes.NewReader(data))
		w := ctx.Writer()
		w.Header().Set("Cache-Control", "private, no-store")
	} else {
		p, _, err := app.Current.Mail.Provider(ctx, app.UserID(ctx), account)
		if err != nil {
			return app.MailError(ctx, err)
		}
		att, body, err = p.Attachment(ctx, id, q.Get("part"))
		if err != nil {
			return app.MailError(ctx, err)
		}
		if inner := q.Get("inner"); inner != "" {
			// A file inside an attached message (.eml).
			data, err := io.ReadAll(io.LimitReader(body, 25<<20))
			body.Close()
			if err != nil {
				return err
			}
			a, part, err := mail.EntityPart(data, inner)
			if err != nil {
				return kit.NotFound()
			}
			att, body = a, io.NopCloser(bytes.NewReader(part))
		}
	}
	defer body.Close()
	return app.ServeFile(ctx, att.Name, att.Type, body)
}
