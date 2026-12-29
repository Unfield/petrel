// Package people serves profile cards from keel's company directory.
package people

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

func POST(ctx *kit.Ctx, in app.PeopleInput) (app.Card, error) {
	card, err := app.Current.Mail.People(ctx, app.UserID(ctx), in)
	if err != nil {
		return card, err
	}
	card.Contact, err = app.Current.Mail.SavedContact(ctx, app.UserID(ctx), in.Address)
	card.Saved = card.Contact != nil
	return card, err
}
