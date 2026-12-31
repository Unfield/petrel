// Package strip takes attachments out of a message.
package strip

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type In struct {
	ID    string   `json:"id" validate:"required,max=1000"`
	Files []string `json:"files" validate:"required,min=1,max=1000"`
}

func POST(ctx *kit.Ctx, in In) (*app.Stripped, error) {
	return app.Current.Mail.StripAttachments(ctx, app.UserID(ctx), in.ID, in.Files)
}
