// Package subscribe turns on notifications of new mail for this device.
package subscribe

import (
	"errors"
	"net/http"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

func POST(ctx *kit.Ctx, in app.PushSubscription) (struct{}, error) {
	err := app.Current.Push.Subscribe(ctx, app.UserID(ctx), in, ctx.Locale())
	if errors.Is(err, app.ErrPushEndpoint) {
		return struct{}{}, kit.Error(http.StatusBadRequest, err.Error())
	}
	return struct{}{}, err
}
