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

func POST(ctx *kit.Ctx) error {
	r := ctx.Request
	r.Body = http.MaxBytesReader(ctx.Writer(), r.Body, maxImport)
	q := ctx.URL().Query()
	account, err := strconv.ParseInt(q.Get("account"), 10, 64)
	if err != nil || q.Get("mailbox") == "" {
		return kit.NotFound()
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
			return kit.Error(http.StatusBadRequest, ctx.T("e.importFile"))
		}
		if part.FormName() != "file" {
			continue
		}
		if err := app.Current.Mail.ImportBox(ctx, app.UserID(ctx), account, q.Get("mailbox"), part, &res); err != nil {
			return err
		}
	}
	return ctx.JSON(http.StatusOK, res)
}
