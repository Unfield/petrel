// Package file downloads a file that is inside an event, as Outlook sends
// them along with an invitation.
package file

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

func GET(ctx *kit.Ctx) error {
	q := ctx.URL().Query()
	return app.Current.Mail.EventFile(ctx, app.UserID(ctx), q.Get("event"), q.Get("file"))
}
