// Package blocked lists the senders whose mail goes to the trash, and
// unblocks one, as Gmail's Settings › Blocked addresses.
package blocked

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

func GET(ctx *kit.Ctx) ([]app.BlockedSender, error) {
	return app.Current.Mail.Blocked(ctx, app.UserID(ctx))
}

type Unblock struct {
	AccountID int64  `json:"accountId" validate:"required"`
	Email     string `json:"email" validate:"required,max=254"`
}

// POST unblocks.
func POST(ctx *kit.Ctx, in Unblock) (struct{}, error) {
	return struct{}{}, app.Current.Mail.Unblock(ctx, app.UserID(ctx), in.AccountID, in.Email)
}
