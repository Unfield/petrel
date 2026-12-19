// Package shares lists and changes who one of my calendars is shared with.
package shares

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
	"petrel/internal/cal"
)

var Access = kit.SignedIn

type ListIn struct {
	Calendar string `query:"calendar" validate:"required"`
}

func GET(ctx *kit.Ctx, in ListIn) ([]cal.Share, error) {
	return app.Current.Mail.CalendarShares(ctx, app.UserID(ctx), in.Calendar)
}

type In struct {
	Calendar string `json:"calendar" validate:"required"`
	Email    string `json:"email" validate:"required,email,max=254"`
	// Write lets them add and change events; else they only read.
	Write bool `json:"write"`
	// Remove ends the share.
	Remove bool `json:"remove"`
}

type Out struct {
	OK bool `json:"ok"`
}

func POST(ctx *kit.Ctx, in In) (Out, error) {
	err := app.Current.Mail.ShareCalendar(ctx, app.UserID(ctx), in.Calendar, in.Email, in.Write, in.Remove)
	return Out{OK: err == nil}, err
}
