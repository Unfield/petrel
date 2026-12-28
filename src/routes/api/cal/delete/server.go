// Package delete deletes an event, or some occurrences of a series.
package delete

import (
	"time"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type In struct {
	ID string `json:"id" validate:"required"`
	// Occurrence and Scope say which of a series; without, all of them.
	Occurrence *time.Time `json:"occurrence"`
	Scope      string     `json:"scope" validate:"omitempty,oneof=this|following"`
}

func POST(ctx *kit.Ctx, in In) (struct{}, error) {
	return struct{}{}, app.Current.Mail.DeleteEvent(ctx, app.UserID(ctx), in.ID, in.Occurrence, in.Scope)
}
