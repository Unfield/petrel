// Package receipt answers a read receipt a message asks for: sends it, or
// ignores it, so Petrel asks only once.
package receipt

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type In struct {
	ID   string `json:"id" validate:"required"`
	Send bool   `json:"send"`
}

type Out struct {
	Done bool `json:"done"`
}

func POST(ctx *kit.Ctx, in In) (Out, error) {
	return Out{Done: true}, app.Current.Mail.AnswerReceipt(ctx, app.UserID(ctx), in.ID, in.Send)
}
