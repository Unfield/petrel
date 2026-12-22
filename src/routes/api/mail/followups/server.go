// Package followups lists sent messages waiting for a reply, and ends them.
package followups

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type ListIn struct {
	// Recheck looks again for replies to due ones first.
	Recheck bool `query:"recheck"`
}

func GET(ctx *kit.Ctx, in ListIn) ([]app.FollowUp, error) {
	user := app.UserID(ctx)
	if in.Recheck {
		app.Current.Mail.RecheckFollowUps(ctx, user)
	}
	return app.Current.Mail.FollowUps(ctx, user)
}

type In struct {
	ID int64 `json:"id" validate:"required"`
}

type Out struct {
	Done bool `json:"done"`
}

// POST dismisses one.
func POST(ctx *kit.Ctx, in In) (Out, error) {
	return Out{Done: true}, app.Current.Mail.DismissFollowUp(ctx, app.UserID(ctx), in.ID)
}
