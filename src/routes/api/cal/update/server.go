// Package update takes over what the organizer of an event changed, from the
// mail that says so, into the calendar.
package update

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type In struct {
	ID   string `json:"id" validate:"required"`
	Part string `json:"part" validate:"required"`
}

// Out has my answer as the calendar has it now.
type Out struct {
	Status string `json:"status"`
}

func POST(ctx *kit.Ctx, in In) (Out, error) {
	status, err := app.Current.Mail.TakeUpdate(ctx, app.UserID(ctx), in.ID, in.Part)
	return Out{status}, err
}
