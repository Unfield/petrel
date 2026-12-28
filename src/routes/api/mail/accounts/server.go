// Package mailaccounts lists the user's mail accounts with their folders.
package mailaccounts

import (
	"context"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

func GET(ctx *kit.Ctx) ([]app.AccountView, error) {
	user := app.UserID(ctx)
	// Mailboxes added or removed in keel show up with the next refresh.
	go app.Current.Mail.SyncKeelSoon(context.WithoutCancel(ctx.Request.Context()), user)
	return app.Current.Mail.Accounts(ctx, user)
}
