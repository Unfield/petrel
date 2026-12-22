// Package import puts the messages of mbox and .eml files into a folder:
// mail moved over from Gmail (Takeout), Thunderbird, Apple Mail or Outlook.
package importmail

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

// maxImport is the most one import takes, all files together.
const maxImport = 4 << 30

// slots: imports running at once on this server. Each holds up to a
// message (50 MB) and its upload in memory; more wait for a free slot.
var slots = make(chan struct{}, 2)

func POST(ctx *kit.Ctx) error {
	// Tern's limit for a request body is far lower: an mbox runs to gigabytes.
	ctx.SetBodyLimit(maxImport)
	r := ctx.Request
	q := ctx.URL().Query()
	account, err := strconv.ParseInt(q.Get("account"), 10, 64)
	if err != nil || q.Get("mailbox") == "" {
		return kit.NotFound()
	}
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	default:
		ctx.Writer().Header().Set("Retry-After", "30")
		return kit.Error(http.StatusTooManyRequests, ctx.T("e.importBusy"))
	}
	mr, err := r.MultipartReader()
	if err != nil {
		return kit.Error(http.StatusBadRequest, ctx.T("e.importFile"))
	}
	var res app.ImportResult
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			if _, big := errors.AsType[*http.MaxBytesError](err); big {
				return kit.Error(http.StatusRequestEntityTooLarge, ctx.T("e.importFile"))
			}
			return kit.Error(http.StatusBadRequest, ctx.T("e.importFile"))
		}
		if part.FormName() != "file" {
			continue
		}
		if err := app.Current.Mail.ImportBox(ctx, app.UserID(ctx), account, q.Get("mailbox"), part, &res); err != nil {
			if _, big := errors.AsType[*http.MaxBytesError](err); big {
				return kit.Error(http.StatusRequestEntityTooLarge, ctx.T("e.importFile"))
			}
			return err
		}
	}
	return ctx.JSON(http.StatusOK, res)
}
