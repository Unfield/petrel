package forgotpassword

import (
	"net/http"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

// Access lets anyone in: this is how people sign in.
var Access = kit.Public

type Page struct{}

func Load(ctx *kit.Ctx) (Page, error) {
	if app.Current.KeelOnly() {
		return Page{}, kit.Redirect(http.StatusSeeOther, "/login") // no passwords here
	}
	return Page{}, nil
}

type Request struct {
	Email string `form:"email" validate:"required,email"`
}

type Sent struct {
	Sent bool `json:"sent"`
}

var Actions = kit.Actions{
	// Known and unknown addresses get the same answer, so the form doesn't
	// tell who has an account.
	"default": kit.FormAction(func(ctx *kit.Ctx, in Request) (Sent, error) {
		if app.Current.KeelOnly() {
			return Sent{}, kit.NotFound()
		}
		if err := app.Current.Accounts.RequestPasswordReset(ctx, in.Email); err != nil {
			return Sent{}, err
		}
		return Sent{Sent: true}, nil
	}),
}
