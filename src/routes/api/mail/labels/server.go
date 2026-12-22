// Package labels renames a label on the messages that have it, so it keeps
// them under its new name. The list of labels itself is in the settings.
package labels

import (
	"net/http"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
	"petrel/internal/mail"
)

var Access = kit.SignedIn

// In names the label as it was and as it is now.
type In struct {
	From string `json:"from" validate:"required,max=200"`
	To   string `json:"to" validate:"required,max=200"`
}

type Out struct {
	Changed int `json:"changed"`
}

func POST(ctx *kit.Ctx, in In) (Out, error) {
	from, to := mail.LabelKeyword(in.From), mail.LabelKeyword(in.To)
	if from == "" || to == "" {
		return Out{}, kit.Error(http.StatusBadRequest, ctx.T("e.labelName"))
	}
	if from == to {
		return Out{}, nil
	}
	n, err := app.Current.Mail.RenameLabel(ctx, app.UserID(ctx), from, to)
	if err != nil {
		return Out{Changed: n}, app.MailError(ctx, err)
	}
	return Out{Changed: n}, nil
}
