// Package key hands out the VAPID public key devices subscribe with.
package key

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type Out struct {
	Key string `json:"key"`
}

func GET(ctx *kit.Ctx) (Out, error) {
	if app.Current.Push.Public == "" {
		return Out{}, kit.NotFound()
	}
	return Out{Key: app.Current.Push.Public}, nil
}
