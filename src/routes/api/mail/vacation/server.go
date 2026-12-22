// Package vacation reads and sets a mailbox's vacation reply (out of
// office), for the native apps; the web sets it on the mailbox's settings
// page.
package vacation

import (
	"net/http"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
	"petrel/internal/mail"
)

var Access = kit.SignedIn

type GetIn struct {
	Account int64 `query:"account" validate:"required"`
}

type Out struct {
	Vacation mail.Vacation `json:"vacation"`
	// Supported: the mailbox's server can send vacation replies.
	Supported bool `json:"supported"`
}

func GET(ctx *kit.Ctx, in GetIn) (Out, error) {
	if _, err := app.Current.Mail.Account(ctx, app.UserID(ctx), in.Account); err != nil {
		return Out{}, err
	}
	f, err := app.Current.Mail.Filters(ctx, app.UserID(ctx), in.Account)
	if err != nil {
		return Out{}, err
	}
	return Out{Vacation: f.Vacation, Supported: f.VacationSupported}, nil
}

type In struct {
	Account int64  `json:"account" validate:"required"`
	Enabled bool   `json:"enabled"`
	From    string `json:"from" validate:"max=10"`
	Until   string `json:"until" validate:"max=10"`
	Subject string `json:"subject" validate:"max=200"`
	Text    string `json:"text" validate:"max=10000"`
}

// POST saves the reply; the mailbox's filters stay as they are.
func POST(ctx *kit.Ctx, in In) (Out, error) {
	user := app.UserID(ctx)
	if _, err := app.Current.Mail.Account(ctx, user, in.Account); err != nil {
		return Out{}, err
	}
	f, err := app.Current.Mail.Filters(ctx, user, in.Account)
	if err != nil {
		return Out{}, err
	}
	if !f.VacationSupported {
		return Out{}, kit.Error(http.StatusBadRequest, ctx.T("e.noSieve"))
	}
	v := mail.Vacation{Enabled: in.Enabled, From: in.From, Until: in.Until, Subject: in.Subject, Text: in.Text, Days: 1}
	if err := app.Current.Mail.SaveFilters(ctx, user, in.Account, f.Rules, v); err != nil {
		return Out{}, err
	}
	return Out{Vacation: v, Supported: f.VacationSupported}, nil
}
