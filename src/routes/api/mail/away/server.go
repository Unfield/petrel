// Package away lists the mailboxes whose vacation reply is on, for the
// reminder above the list.
package away

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

func GET(ctx *kit.Ctx) ([]app.Away, error) {
	return app.Current.Mail.Away(ctx, app.UserID(ctx))
}
