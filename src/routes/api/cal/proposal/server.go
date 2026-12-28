// Package proposal moves a meeting to the time a guest proposed by mail.
package proposal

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
	return struct{}{}, app.Current.Mail.TakeProposal(ctx, app.UserID(ctx), in.ID, in.Part)
}
