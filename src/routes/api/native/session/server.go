// Package session gives Petrel's native app its own session for the
// one-time code /native/signed-in sent it, with the PKCE verifier only the
// app that asked has.
package session

import (
	"errors"
	"net/http"

	"github.com/Unfield/Tern/accounts"
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

// Access: the app has no session yet; the code and verifier are the proof.
var Access = kit.Public

type HandOff struct {
	Code     string `json:"code"`
	Verifier string `json:"verifier"`
}

func POST(ctx *kit.Ctx, in HandOff) (struct{}, error) {
	_, err := app.Current.Accounts.TakeHandOff(ctx, in.Code, in.Verifier)
	if errors.Is(err, accounts.ErrInvalidCredentials) {
		return struct{}{}, kit.Error(http.StatusBadRequest, ctx.T("native.expired"))
	}
	return struct{}{}, err
}
