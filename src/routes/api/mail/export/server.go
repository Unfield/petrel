// Package export downloads a folder as an mbox file, which Thunderbird,
// Apple Mail and other mail programs open.
package export

import (
	"io"
	"mime"
	"strconv"
	"strings"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

func GET(ctx *kit.Ctx) error {
	q := ctx.URL().Query()
	account, err := strconv.ParseInt(q.Get("account"), 10, 64)
	if err != nil {
		return kit.NotFound()
	}
	w := ctx.Writer()
	_, err = app.Current.Mail.ExportBox(ctx, app.UserID(ctx), account, q.Get("mailbox"), func(name string) io.Writer {
		h := w.Header()
		h.Set("Content-Type", "application/mbox")
		h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": strings.NewReplacer("/", "-", "\\", "-").Replace(name) + ".mbox"}))
		h.Set("Cache-Control", "private, no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		return w
	})
	return err
}
