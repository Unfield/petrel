// Package calendars lists the calendars of all the user's mailboxes, and
// adds, renames and removes them.
package calendars

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

func GET(ctx *kit.Ctx) ([]app.CalendarView, error) {
	return app.Current.Mail.Calendars(ctx, app.UserID(ctx))
}

// In adds a calendar to Account, renames Calendar, or removes it.
type In struct {
	Calendar string `json:"calendar" validate:"max=1000"`
	Account  int64  `json:"account"`
	Name     string `json:"name" validate:"max=100"`
	Remove   bool   `json:"remove"`
}

type Out struct {
	ID string `json:"id"`
	// Kept: the server took the new name. If not, the page keeps it.
	Kept bool `json:"kept"`
}

func POST(ctx *kit.Ctx, in In) (Out, error) {
	user := app.UserID(ctx)
	switch {
	case in.Calendar == "":
		id, err := app.Current.Mail.CreateCalendar(ctx, user, in.Account, in.Name)
		return Out{ID: id, Kept: true}, err
	case in.Remove:
		return Out{ID: in.Calendar}, app.Current.Mail.DeleteCalendar(ctx, user, in.Calendar)
	}
	kept, err := app.Current.Mail.RenameCalendar(ctx, user, in.Calendar, in.Name)
	return Out{ID: in.Calendar, Kept: kept}, err
}
