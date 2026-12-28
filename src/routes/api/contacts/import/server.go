// Package importer saves the people in a vCard file, or in the CSV that
// Gmail and Outlook export, to the address book.
package importer

import (
	"net/http"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type Out struct {
	N int `json:"n"`
}

func POST(ctx *kit.Ctx) error {
	r := ctx.Request
	r.Body = http.MaxBytesReader(ctx.Writer(), r.Body, 11<<20)
	f, _, err := r.FormFile("file")
	if err != nil {
		return kit.Error(http.StatusBadRequest, ctx.T("acc.c.noFile"))
	}
	defer f.Close()
	n, err := app.Current.Mail.ImportContacts(ctx, app.UserID(ctx), f)
	if err != nil {
		return kit.Error(http.StatusBadRequest, ctx.T("acc.c.badFile"))
	}
	return ctx.JSON(http.StatusOK, Out{N: n})
}
