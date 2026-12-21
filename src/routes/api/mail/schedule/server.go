// Package schedule keeps a message to send later.
package schedule

import (
	"net/http"
	"time"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

// In is a draft, as the send endpoint takes it, and when to send it.
type In struct {
	app.Draft
	SendAt time.Time `json:"sendAt"`
}

type Out struct {
	ID int64 `json:"id"`
}

func POST(ctx *kit.Ctx, in In) (Out, error) {
	if in.AccountID == 0 {
		return Out{}, kit.Error(http.StatusBadRequest, ctx.T("e.noRecipient"))
	}
	id, err := app.Current.Mail.Schedule(ctx, app.UserID(ctx), in.Draft, in.SendAt)
	if err != nil {
		return Out{}, err
	}
	return Out{ID: id}, nil
}
