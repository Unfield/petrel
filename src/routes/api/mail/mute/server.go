// Package mute mutes conversations: their new messages skip the inbox.
package mute

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

// GET lists the muted conversations' thread IDs.
func GET(ctx *kit.Ctx) ([]string, error) {
	return app.Current.Mail.Muted(ctx, app.UserID(ctx))
}

type In struct {
	Threads []string `json:"threads" validate:"required,max=500"`
	Mute    bool     `json:"mute"`
}

type Out struct {
	Done bool `json:"done"`
}

func POST(ctx *kit.Ctx, in In) (Out, error) {
	return Out{Done: true}, app.Current.Mail.Mute(ctx, app.UserID(ctx), in.Threads, in.Mute)
}
