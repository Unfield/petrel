// Package event creates or changes an event.
package event

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

func POST(ctx *kit.Ctx, in app.EventInput) (app.SavedEvent, error) {
	return app.Current.Mail.SaveEvent(ctx, app.UserID(ctx), in)
}

type Restore struct {
	ID     string `json:"id" validate:"required"`
	Before string `json:"before" validate:"required,max=500000"`
	// Split is the series split off from it, to take away again.
	Split string `json:"split"`
}

type Out struct {
	ID string `json:"id"`
}

// PUT undoes a change of a series.
func PUT(ctx *kit.Ctx, in Restore) (Out, error) {
	return Out{ID: in.ID}, app.Current.Mail.RestoreEvent(ctx, app.UserID(ctx), in.ID, in.Before, in.Split)
}
