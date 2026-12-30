// Package booking lists, keeps and deletes a user's booking pages.
package booking

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

func GET(ctx *kit.Ctx) ([]app.BookingPage, error) {
	return app.Current.Mail.BookingPages(ctx, app.UserID(ctx))
}

// In keeps a page (a new one without an ID), or with Delete set removes
// the one with ID.
type In struct {
	app.BookingPage
	Delete bool `json:"delete"`
}

func POST(ctx *kit.Ctx, in In) (app.BookingPage, error) {
	user := app.UserID(ctx)
	if in.Delete {
		return in.BookingPage, app.Current.Mail.DeleteBookingPage(ctx, user, in.ID)
	}
	return app.Current.Mail.SaveBookingPage(ctx, user, ctx.Locale(), in.BookingPage)
}
