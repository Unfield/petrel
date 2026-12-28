// Package change removes several contacts at once, or puts them in a group
// or takes them out of one.
package change

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

func POST(ctx *kit.Ctx, in app.ContactsChange) (struct{}, error) {
	return struct{}{}, app.Current.Mail.ChangeContacts(ctx, app.UserID(ctx), in)
}
