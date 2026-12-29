// Package upload keeps a file to attach to a message being written, and
// shows it to its writer until it's sent.
package upload

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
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
	// It arrives on disk, however long that takes, and is in memory only
	// while it's stored.
	if err := ctx.Request.ParseMultipartForm(1 << 20); err != nil {
		var big *http.MaxBytesError
		if errors.As(err, &big) {
			return kit.Error(http.StatusRequestEntityTooLarge, ctx.T("e.tooLarge"))
		}
		if errors.As(err, new(*fs.PathError)) {
			return fmt.Errorf("keeping an upload: %w", err) // no room on disk, say
		}
		return kit.Error(http.StatusBadRequest, "invalid upload")
	}
	f, h, err := ctx.Request.FormFile("file")
	if err != nil {
		return kit.Error(http.StatusBadRequest, "no file")
	}
	defer f.Close()
	if h.Size > app.MaxUpload {
		return kit.Error(http.StatusRequestEntityTooLarge, ctx.T("e.tooLarge"))
	}
	release, err := app.FileRoom(ctx, h.Size)
	if err != nil {
		return err
	}
	defer release()
	data := make([]byte, h.Size)
	if _, err := io.ReadFull(f, data); err != nil {
		return err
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
