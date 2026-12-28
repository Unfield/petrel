// Package events lists the events of the calendars subscribed to.
package events

import (
	"time"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type In struct {
	From time.Time `query:"from"`
	To   time.Time `query:"to"`
}

func GET(ctx *kit.Ctx, in In) (app.FeedEvents, error) {
	return app.Current.Mail.FeedEvents(ctx, app.UserID(ctx), in.From, in.To)
}
