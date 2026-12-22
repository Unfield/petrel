// Package attached saves the people in a vCard (.vcf) attached to a
// message to the address book.
package attached

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type In struct {
	ID   string `json:"id" validate:"required,max=1000"`
	Part string `json:"part" validate:"required,max=100"`
}

type Out struct {
	Added int `json:"added"`
}

func POST(ctx *kit.Ctx, in In) (Out, error) {
	n, err := app.Current.Mail.ImportAttachedContacts(ctx, app.UserID(ctx), in.ID, in.Part)
	return Out{Added: n}, err
}
