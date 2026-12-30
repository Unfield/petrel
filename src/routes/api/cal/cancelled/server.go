// Package cancelled takes an event its organizer called off by mail out of
// the calendar.
package cancelled

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type In struct {
	ID   string `json:"id" validate:"required"`
	Part string `json:"part" validate:"required"`
}

func POST(ctx *kit.Ctx, in In) (struct{}, error) {
	return struct{}{}, app.Current.Mail.DropCancelled(ctx, app.UserID(ctx), in.ID, in.Part)
}
