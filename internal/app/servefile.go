package app

import (
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/Unfield/Tern/kit"
)

// safeInline are the types a browser may show itself; anything else is
// downloaded, so a message can't run a page on Petrel's origin.
var safeInline = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true, "application/pdf": true, "text/plain": true}

// ServeFile answers with a file of a message or of one being written: shown
// by the browser if that's safe and ?download isn't set, else downloaded.
func ServeFile(ctx *kit.Ctx, name, typ string, body io.Reader) error {
	w := ctx.Writer()
	typ = strings.ToLower(typ)
	disposition := "attachment"
	if safeInline[typ] && ctx.URL().Query().Get("download") == "" {
		disposition = "inline"
	} else if !safeInline[typ] {
		typ = "application/octet-stream"
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'unsafe-inline'; sandbox")
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", "private, max-age=3600")
	}
	w.WriteHeader(http.StatusOK)
	_, err := io.Copy(w, body)
	return err
}
