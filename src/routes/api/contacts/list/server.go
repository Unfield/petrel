// Package list is the address book for the native app: the people saved
// and those learned from mail, and saving or removing one, as the web
// app's Contacts page does.
package list

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
	"petrel/internal/mail"
)

var Access = kit.SignedIn

type In struct {
	Q string `query:"q"`
}

type Out struct {
	Saved   []app.Contact `json:"saved"`
	Learned []app.Contact `json:"learned"`
	// Directory is who else matches the search in the accounts' address
	// books (keel's team directory).
	Directory []mail.Address `json:"directory"`
}

func GET(ctx *kit.Ctx, in In) (Out, error) {
	user := app.UserID(ctx)
	saved, err := app.Current.Mail.Contacts(ctx, user, true, in.Q, 2000)
	if err != nil {
		return Out{}, err
	}
	learned, err := app.Current.Mail.Contacts(ctx, user, false, in.Q, 200)
	if err != nil {
		return Out{}, err
	}
	return Out{Saved: saved, Learned: learned, Directory: app.Current.Mail.DirectoryOthers(ctx, user, in.Q, saved, learned)}, nil
}

// Save is a contact to save, Was the address it had before (when it
// changed); Remove deletes the one at Email instead.
type Save struct {
	Was     string   `json:"was" validate:"max=254"`
	Email   string   `json:"email" validate:"required,email,max=254"`
	Name    string   `json:"name" validate:"max=200"`
	Phone   string   `json:"phone" validate:"max=50"`
	Company string   `json:"company" validate:"max=200"`
	Notes   string   `json:"notes" validate:"max=4000"`
	Groups  []string `json:"groups" validate:"max=20"`
	// Others are further addresses; left out, they stay.
	Others []string `json:"others" validate:"max=20"`
	// Birthday is 1990-05-12, --05-12 or "" for none; left out, it stays.
	Birthday *string `json:"birthday"`
	// More is what else is known; left out, it stays.
	More   *app.Details `json:"more"`
	Remove bool         `json:"remove"`
	// IsNew says that it's someone new: whoever has the address already is
	// not written over.
	IsNew bool `json:"isNew"`
}

func POST(ctx *kit.Ctx, in Save) (struct{}, error) {
	user := app.UserID(ctx)
	if in.Remove {
		return struct{}{}, app.Current.Mail.DeleteContact(ctx, user, in.Email)
	}
	c := app.Contact{Email: in.Email, Name: in.Name, Phone: in.Phone, Company: in.Company, Notes: in.Notes, Groups: in.Groups, Birthday: in.Birthday, Others: in.Others, More: in.More}
	if in.IsNew {
		return struct{}{}, app.Current.Mail.NewContact(ctx, user, c)
	}
	return struct{}{}, app.Current.Mail.SaveContact(ctx, user, c, in.Was)
}
