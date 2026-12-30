// Package book books a time on a booking page.
package book

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

// Access lets anyone in: whoever has the page's address may book.
var Access = kit.Public

func POST(ctx *kit.Ctx, in app.BookingInput) (app.Booked, error) {
	return app.Current.Mail.Book(ctx, in)
}
