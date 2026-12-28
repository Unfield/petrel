// Package forget takes an address out of the suggestions, such as one
// that was mistyped once. The address book stays as it is.
package forget

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type In struct {
	Email string `json:"email" validate:"required,max=254"`
}

func POST(ctx *kit.Ctx, in In) (struct{}, error) {
	return struct{}{}, app.Current.Mail.ForgetAddress(ctx, app.UserID(ctx), in.Email)
}
