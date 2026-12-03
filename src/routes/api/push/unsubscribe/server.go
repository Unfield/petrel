// Package unsubscribe turns off notifications of new mail for this device.
package unsubscribe

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type In struct {
	Endpoint string `json:"endpoint" validate:"required"`
}

func POST(ctx *kit.Ctx, in In) (struct{}, error) {
	return struct{}{}, app.Current.Push.Unsubscribe(ctx, app.UserID(ctx), in.Endpoint)
}
