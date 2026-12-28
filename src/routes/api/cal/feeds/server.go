// Package feeds lists, adds, changes and removes the calendars the user
// subscribed to by address.
package feeds

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

func GET(ctx *kit.Ctx) ([]app.FeedView, error) {
	return app.Current.Mail.Feeds(ctx, app.UserID(ctx))
}

func POST(ctx *kit.Ctx, in app.FeedInput) ([]app.FeedView, error) {
	if err := app.Current.Mail.SaveFeed(ctx, app.UserID(ctx), in); err != nil {
		return nil, err
	}
	return app.Current.Mail.Feeds(ctx, app.UserID(ctx))
}
