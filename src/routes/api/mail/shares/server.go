// Package shares lists and changes who one of my mailboxes is shared with,
// as Outlook's shared mailboxes and delegates.
package shares

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type ListIn struct {
	Account int64 `query:"account" validate:"required"`
}

func GET(ctx *kit.Ctx, in ListIn) ([]app.Share, error) {
	return app.Current.Mail.Shares(ctx, app.UserID(ctx), in.Account)
}

type In struct {
	Account int64  `json:"account" validate:"required"`
	Email   string `json:"email" validate:"max=254"`
	// Send is none (read and sort only), as (send as the mailbox) or
	// behalf (send on its owner's behalf).
	Send string `json:"send" validate:"omitempty,oneof=none|as|behalf"`
	// Remove ends the share; on a mailbox shared with me, it leaves it.
	Remove bool `json:"remove"`
}

type Out struct {
	Shares []app.Share `json:"shares"`
}

func POST(ctx *kit.Ctx, in In) (Out, error) {
	user := app.UserID(ctx)
	if in.Remove {
		if err := app.Current.Mail.DropShare(ctx, user, in.Account, in.Email); err != nil {
			return Out{}, err
		}
		// Leaving a shared mailbox: there is no list to show.
		list, _ := app.Current.Mail.Shares(ctx, user, in.Account)
		return Out{Shares: list}, nil
	}
	if in.Send == "" {
		in.Send = "none"
	}
	if err := app.Current.Mail.SaveShare(ctx, user, in.Account, in.Email, in.Send); err != nil {
		return Out{}, err
	}
	list, err := app.Current.Mail.Shares(ctx, user, in.Account)
	return Out{Shares: list}, err
}
