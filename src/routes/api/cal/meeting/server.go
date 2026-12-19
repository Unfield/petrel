// Package meeting makes the video call of an event in keel Chat.
package meeting

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

func POST(ctx *kit.Ctx, in app.MeetingInput) (app.Meeting, error) {
	return app.Current.Mail.Meeting(ctx, app.UserID(ctx), in)
}
