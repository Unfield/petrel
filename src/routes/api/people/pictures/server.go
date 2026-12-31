// Package pictures lists the profile pictures of the user's colleagues.
package pictures

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

func GET(ctx *kit.Ctx) ([]app.Picture, error) {
	return app.Current.Mail.Pictures(ctx, app.UserID(ctx))
}
