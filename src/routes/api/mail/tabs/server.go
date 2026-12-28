// Package tabs counts the unread messages in each tab of the inbox.
package tabs

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type In struct {
	Account string `query:"account" validate:"max=20"` // an ID, or "all"
}

func GET(ctx *kit.Ctx, in In) (map[string]int, error) {
	return app.Current.Mail.TabCounts(ctx, app.UserID(ctx), in.Account)
}
