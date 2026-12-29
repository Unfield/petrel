// Package prefs saves the user's appearance settings and labels.
package prefs

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

// GET gives the saved settings back, for the native app's labels.
func GET(ctx *kit.Ctx) error {
	prefs := app.Current.Mail.Prefs(ctx, app.UserID(ctx))
	if prefs == "" {
		prefs = "{}"
	}
	return ctx.JSON(http.StatusOK, json.RawMessage(prefs))
}

// POST replaces all settings.
func POST(ctx *kit.Ctx) error {
	body, err := io.ReadAll(io.LimitReader(ctx.Request.Body, app.MaxPrefs+1))
	if err != nil || len(body) > app.MaxPrefs || !json.Valid(body) {
		return kit.Error(http.StatusBadRequest, ctx.T("e.prefs"))
	}
	if err := app.Current.Mail.SavePrefs(ctx, app.UserID(ctx), string(body)); err != nil {
		return err
	}
	return ctx.JSON(http.StatusOK, map[string]bool{"saved": true})
}

// PATCH changes only the settings sent, null taking one away: other devices'
// changes to the rest stay.
func PATCH(ctx *kit.Ctx) error {
	body, err := io.ReadAll(io.LimitReader(ctx.Request.Body, app.MaxPrefs+1))
	var changes map[string]json.RawMessage
	if err != nil || len(body) > app.MaxPrefs || json.Unmarshal(body, &changes) != nil {
		return kit.Error(http.StatusBadRequest, ctx.T("e.prefs"))
	}
	if err := app.Current.Mail.ChangePrefs(ctx, app.UserID(ctx), changes); errors.Is(err, app.ErrPrefsTooBig) {
		return kit.Error(http.StatusBadRequest, ctx.T("e.prefs"))
	} else if err != nil {
		return err
	}
	return ctx.JSON(http.StatusOK, map[string]bool{"saved": true})
}
