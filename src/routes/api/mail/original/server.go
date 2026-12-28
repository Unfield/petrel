// Package original finds the sent message a delivery report is about.
package original

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type Out struct {
	ID string `json:"id"`
}

func GET(ctx *kit.Ctx) (Out, error) {
	id, err := app.Current.Mail.Original(ctx, app.UserID(ctx), ctx.URL().Query().Get("id"))
	return Out{ID: id}, err
}
