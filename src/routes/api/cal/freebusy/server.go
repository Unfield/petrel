// Package freebusy tells when colleagues and rooms are busy.
package freebusy

import (
	"net/http"
	"time"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
	"petrel/internal/cal"
)

var Access = kit.SignedIn

type In struct {
	// Calendar is the calendar the meeting goes into; its account asks.
	Calendar string    `json:"calendar" validate:"required"`
	Emails   []string  `json:"emails" validate:"required,max=50,dive,email,max=254"`
	From     time.Time `json:"from" validate:"required"`
	To       time.Time `json:"to" validate:"required"`
}

func POST(ctx *kit.Ctx, in In) (map[string][]cal.Busy, error) {
	if !in.To.After(in.From) || in.To.Sub(in.From) > 62*24*time.Hour {
		return nil, kit.Error(http.StatusBadRequest, "from and to, at most two months apart")
	}
	return app.Current.Mail.FreeBusy(ctx, app.UserID(ctx), in.Calendar, in.Emails, in.From, in.To)
}
