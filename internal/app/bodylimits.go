package app

import (
	"context"

	"github.com/Unfield/Tern/kit"
)

// maxMessage is the largest message to send or save, as JSON: pictures in
// its text are base64 there, a third larger than the 25 MB that servers
// take. Attached files are uploaded on their own.
const maxMessage = 36 << 20

// bodyLimits are the requests that may be larger than Tern's 1 MB, and what
// they take up while they arrive.
var bodyLimits = map[string]struct {
	limit int64
	room  *room
}{
	"/api/mail/upload":     {MaxUpload + 1<<20, spool}, // the form around the file
	"/api/mail/send":       {maxMessage, arriving},
	"/api/mail/draft":      {maxMessage, arriving},
	"/api/mail/schedule":   {maxMessage, arriving},
	"/api/contacts/import": {11 << 20, arriving},
}

// BodyLimits is a hook that lets those requests be as large as they may.
// Typed routes read the body before they could say so themselves.
func BodyLimits(ctx *kit.Ctx) error {
	b, ok := bodyLimits[ctx.Request.URL.Path]
	if !ok {
		return nil
	}
	ctx.SetBodyLimit(b.limit)
	n := ctx.Request.ContentLength
	if n < 0 || n > b.limit {
		n = b.limit // unknown, or cut off there
	}
	release, err := b.room.take(ctx, n)
	if err != nil {
		return busy(ctx, err)
	}
	context.AfterFunc(ctx.Request.Context(), release) // done when the request is
	return nil
}
