// Package signedin hands the signed-in session to Petrel's native app
// (RFC 8252). The app opens this page in the system's sign-in window with
// a PKCE challenge; signed out, Petrel's sign-in page comes first and
// returns here. The page then sends the window back to the app with a
// one-time code, which the app trades at /api/native/session.
package signedin

import (
	"net/http"
	"net/url"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type Page struct {
	// URL takes the sign-in window back to the app.
	URL string `json:"url"`
}

func Load(ctx *kit.Ctx) (Page, error) {
	code, err := app.Current.Accounts.HandOff(ctx, ctx.URL().Query().Get("challenge"))
	if err != nil {
		return Page{}, kit.Error(http.StatusBadRequest, ctx.T("native.badRequest"))
	}
	return Page{URL: "petrel://signed-in?code=" + url.QueryEscape(code)}, nil
}
