package routes

import (
	"github.com/Unfield/Tern/accounts"
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

// Access lets anyone see it.
var Access = kit.Public

// Session is who is signed in, for every page: nil when no one is.
type Session struct {
	User *accounts.User `json:"user"`
	// Shared names the theme and language cookies other apps share, and
	// Theme is the shared theme now ("" for none).
	Shared *app.SharedPrefs `json:"shared,omitempty"`
	Theme  string           `json:"theme,omitempty"`
	// Name is the product's name (PETREL_NAME).
	Name string `json:"name"`
}

func LayoutLoad(ctx *kit.Ctx) (Session, error) {
	return Session{User: accounts.Current(ctx), Shared: app.Current.Shared, Theme: app.Current.Shared.Theme(ctx), Name: app.Current.Name}, nil
}
