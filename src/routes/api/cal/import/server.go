// Package importcal adds the events of an iCalendar file to a calendar: the
// request's body, or a file attached to a message (?id=…&part=…).
package importcal

import (
	"io"
	"net/http"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

// maxFile is the largest calendar file.
const maxFile = 10 << 20

func POST(ctx *kit.Ctx) error {
	ctx.SetBodyLimit(maxFile)
	q := ctx.URL().Query()
	data, err := io.ReadAll(ctx.Request.Body)
	if err != nil {
		return kit.Error(http.StatusRequestEntityTooLarge, ctx.T("e.calImportBig"))
	}
	res, err := app.Current.Mail.ImportEvents(ctx, app.UserID(ctx), q.Get("calendar"), data, q.Get("id"), q.Get("part"))
	if err != nil {
		return err
	}
	return ctx.JSON(http.StatusOK, res)
}
