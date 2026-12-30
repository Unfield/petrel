// Package signatures lists, keeps and deletes the signatures a user has
// besides those of the addresses.
package signatures

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

func GET(ctx *kit.Ctx) ([]app.Signature, error) {
	return app.Current.Mail.Signatures(ctx, app.UserID(ctx))
}

// In keeps a signature (a new one without an ID), or with Delete set
// removes the one with ID.
type In struct {
	app.Signature
	Delete bool `json:"delete"`
}

func POST(ctx *kit.Ctx, in In) (app.Signature, error) {
	user := app.UserID(ctx)
	if in.Delete {
		return in.Signature, app.Current.Mail.DeleteSignature(ctx, user, in.ID)
	}
	return app.Current.Mail.SaveSignature(ctx, user, in.Signature)
}
