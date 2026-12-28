// Package thread lists a message's whole conversation, from every folder.
package thread

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type In struct {
	ID string `query:"id" validate:"required"`
}

type Out struct {
	Messages []app.SummaryView `json:"messages"`
}

func GET(ctx *kit.Ctx, in In) (Out, error) {
	list, err := app.Current.Mail.Thread(ctx, app.UserID(ctx), in.ID)
	return Out{Messages: list}, err
}
