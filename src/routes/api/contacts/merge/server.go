// Package merge makes one contact of several.
package merge

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

// In names the contacts; the first is the one that stays.
type In struct {
	Emails []string `json:"emails" validate:"min=2,max=20"`
}

func POST(ctx *kit.Ctx, in In) (struct{}, error) {
	return struct{}{}, app.Current.Mail.MergeContacts(ctx, app.UserID(ctx), in.Emails)
}
