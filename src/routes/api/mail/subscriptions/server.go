// Package subscriptions lists the newsletters one gets, by sender, to
// unsubscribe from them in one place.
package subscriptions

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

func GET(ctx *kit.Ctx) ([]app.Subscription, error) {
	return app.Current.Mail.Subscriptions(ctx, app.UserID(ctx))
}
