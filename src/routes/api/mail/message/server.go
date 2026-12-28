// Package message reads one message, cleaned to show.
package message

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type In struct {
	ID string `query:"id" validate:"required"`
	// Peek fetches ahead of the reader: nothing counts as read, or its
	// sender as known, until api/mail/opened says so.
	Peek bool `query:"peek"`
}

func GET(ctx *kit.Ctx, in In) (app.MessageView, error) {
	read := app.Current.Mail.Message
	if in.Peek {
		read = app.Current.Mail.Peek
	}
	v, err := read(ctx, app.UserID(ctx), in.ID)
	if err != nil {
		return app.MessageView{}, err
	}
	return *v, nil
}
