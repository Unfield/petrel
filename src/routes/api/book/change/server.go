// Package change moves or cancels a guest's booking.
package change

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

// Access lets anyone in: the token, which only the guest has, is the key.
var Access = kit.Public

func POST(ctx *kit.Ctx, in app.ChangeInput) (app.Booked, error) {
	return app.Current.Mail.ChangeBooking(ctx, in)
}
