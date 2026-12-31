// Package picture serves one profile picture, from keel.
package picture

import (
	"strconv"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

func GET(ctx *kit.Ctx) error {
	q := ctx.URL().Query()
	account, _ := strconv.ParseInt(q.Get("account"), 10, 64)
	b, err := app.Current.Mail.PersonPicture(ctx, app.UserID(ctx), account, q.Get("user"), q.Get("v"))
	if err != nil {
		return err
	}
	w := ctx.Writer()
	h := w.Header()
	h.Set("Content-Type", "image/jpeg")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	// A new picture has a new address.
	h.Set("Cache-Control", "private, max-age=2592000, immutable")
	_, err = w.Write(b)
	return err
}
