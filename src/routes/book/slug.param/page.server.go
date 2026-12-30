// Package bookpage is a booking page, for whoever has its address.
package bookpage

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

// Access lets anyone in: whoever has the page's address may book.
var Access = kit.Public

func Load(ctx *kit.Ctx) (app.BookingView, error) {
	ctx.SetHeader("X-Robots-Tag", "noindex")
	ctx.SetHeader("Cache-Control", "no-store")
	ctx.SetHeader("Referrer-Policy", "no-referrer") // the address is the key
	return app.Current.Mail.BookingView(ctx, ctx.Param("slug"), ctx.URL().Query().Get("booking"))
}
