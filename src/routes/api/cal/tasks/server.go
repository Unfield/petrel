// Package tasks lists and saves to-dos (VTODO) in the user's calendars:
// tasks made from messages, as in Gmail and Outlook. Deleting one is
// /api/cal/delete, as for an event.
package tasks

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type Out struct {
	ID string `json:"id"`
}

func GET(ctx *kit.Ctx, _ struct{}) ([]app.TaskView, error) {
	return app.Current.Mail.Tasks(ctx, app.UserID(ctx))
}

func POST(ctx *kit.Ctx, in app.TaskInput) (Out, error) {
	id, err := app.Current.Mail.SaveTask(ctx, app.UserID(ctx), in)
	return Out{ID: id}, err
}
