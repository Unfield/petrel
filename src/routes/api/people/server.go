// Package people serves profile cards from keel's company directory.
package people

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

func POST(ctx *kit.Ctx, in app.PeopleInput) (app.Card, error) {
	return app.Current.Mail.People(ctx, app.UserID(ctx), in)
}
