// Package opened is told when a message fetched ahead of time (peek) is
// opened after all: what reading one does happens now.
package opened

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type In struct {
	ID string `json:"id" validate:"required"`
}

func POST(ctx *kit.Ctx, in In) (struct{}, error) {
	_, err := app.Current.Mail.Message(ctx, app.UserID(ctx), in.ID)
	return struct{}{}, err
}
