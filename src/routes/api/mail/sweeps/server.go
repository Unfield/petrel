// Package sweeps has the sweeps that go on: senders whose mail leaves the
// inbox but for the newest, or once it is some days old.
package sweeps

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

func GET(ctx *kit.Ctx) ([]app.Sweep, error) {
	return app.Current.Mail.Sweeps(ctx, app.UserID(ctx))
}

type In struct {
	app.Sweep
	// Off ends the sender's sweep.
	Off bool `json:"off"`
}

// POST starts a sweep, changes the sender's or ends it.
func POST(ctx *kit.Ctx, in In) (struct{}, error) {
	if in.Off {
		return struct{}{}, app.Current.Mail.DropSweep(ctx, app.UserID(ctx), in.AccountID, in.Email)
	}
	return struct{}{}, app.Current.Mail.SetSweep(ctx, app.UserID(ctx), in.Sweep)
}
