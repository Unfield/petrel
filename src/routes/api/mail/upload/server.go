// Package upload keeps a file to attach to a message being written, and
// shows it to its writer until it's sent.
package upload

import (
	"bytes"
	"io"
	"net/http"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

func GET(ctx *kit.Ctx) error {
	f, err := app.Current.Mail.OpenUpload(ctx, app.UserID(ctx), ctx.URL().Query().Get("id"))
	if err != nil {
		return err
	}
	return app.ServeFile(ctx, f.Name, f.Type, bytes.NewReader(f.Data))
}

func POST(ctx *kit.Ctx) error {
	f, h, err := ctx.Request.FormFile("file")
	if err != nil {
		return kit.Error(http.StatusBadRequest, ctx.T("e.tooLarge"))
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, app.MaxUpload+1))
	if err != nil || len(data) > app.MaxUpload {
		return kit.Error(http.StatusRequestEntityTooLarge, ctx.T("e.tooLarge"))
	}
	typ := h.Header.Get("Content-Type")
	if typ == "" {
		typ = http.DetectContentType(data)
	}
	u, err := app.Current.Mail.SaveUpload(ctx, app.UserID(ctx), h.Filename, typ, data)
	if err != nil {
		return err
	}
	return ctx.JSON(http.StatusOK, u)
}
