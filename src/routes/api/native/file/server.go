// Package file serves an attachment the native app handed to the browser,
// to the page that passes it to the file picker.
package file

import (
	"io"
	"mime"
	"net/http"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

// Access: the browser may not be signed in to Petrel; the token is the proof.
var Access = kit.Public

func GET(ctx *kit.Ctx) error {
	h, ok := app.HandedOff(ctx.URL().Query().Get("t"))
	if !ok {
		return kit.NotFound()
	}
	att, body, err := app.Current.Mail.HandedOffBody(ctx, h)
	if err != nil {
		return err
	}
	defer body.Close()
	w := ctx.Writer()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": att.Name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, err = io.Copy(w, body)
	return err
}
