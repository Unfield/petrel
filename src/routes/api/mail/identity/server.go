// Package identity changes a sending identity's name and signature, for
// the native app's settings (the web app's mailbox page does it by form).
package identity

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type In struct {
	ID        int64  `json:"id" validate:"required"`
	AccountID int64  `json:"accountId" validate:"required"`
	Name      string `json:"name" validate:"max=200"`
	// Signature is HTML; it is cleaned before it is kept.
	Signature string `json:"signature" validate:"max=1000000"`
}

// POST keeps the identity's address and Reply-To as they are.
func POST(ctx *kit.Ctx, in In) (app.Identity, error) {
	user := app.UserID(ctx)
	all, err := app.Current.Mail.Identities(ctx, user)
	if err != nil {
		return app.Identity{}, err
	}
	for _, i := range all {
		if i.ID == in.ID && i.AccountID == in.AccountID {
			i.Name, i.Signature = in.Name, in.Signature
			saved, err := app.Current.Mail.SaveIdentity(ctx, user, i)
			if err != nil {
				return app.Identity{}, err
			}
			return *saved, nil
		}
	}
	return app.Identity{}, kit.NotFound()
}
