// Package rooms lists the rooms and equipment an account can book.
package rooms

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
	"petrel/internal/cal"
)

var Access = kit.SignedIn

type In struct {
	Calendar string `query:"calendar" validate:"required"`
}

func GET(ctx *kit.Ctx, in In) ([]cal.Room, error) {
	return app.Current.Mail.Rooms(ctx, app.UserID(ctx), in.Calendar)
}
