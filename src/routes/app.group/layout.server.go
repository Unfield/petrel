// Package shell holds the pages for signed-in users. The app.group
// directory gives them one layout, with the sidebar, without adding to
// their URLs.
package shell

import (
	"github.com/Unfield/Tern/accounts"
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

// Access keeps these pages, and every directory below, to signed-in users:
// signed out, they go to the sign-in page.
var Access = kit.SignedIn

type Shell struct {
	User  accounts.User         `json:"user"`
	Team  accounts.Membership   `json:"team"`
	Teams []accounts.Membership `json:"teams"`
	// ShowTeams is whether this Petrel shows teams (PETREL_TEAMS).
	ShowTeams bool `json:"showTeams"`
	// Apps: the provider's other apps for the switcher (PETREL_APPS).
	Apps []app.AppLink `json:"apps"`
	// Mode is light, dark or system, as the mail app has it.
	Mode string `json:"mode"`
}

// LayoutLoad sends signed-out visitors to sign in, and back here after,
// and gives users without a team one of their own.
func LayoutLoad(ctx *kit.Ctx) (Shell, error) {
	acc := app.Current.Accounts
	m, err := app.PersonalTeam(ctx)
	if err != nil {
		return Shell{}, err
	}
	teams, err := acc.Teams(ctx)
	if err != nil {
		return Shell{}, err
	}
	return Shell{User: *accounts.Current(ctx), Team: *m, Teams: teams, ShowTeams: app.Current.Teams, Apps: app.Current.Apps, Mode: app.ThemeMode(ctx, app.UserID(ctx))}, nil
}
