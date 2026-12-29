package app

import "github.com/Unfield/Tern/kit"

// maxMessage is the largest message to send or save, as JSON: pictures in
// its text are base64 there, a third larger than the 25 MB that servers
// take. Attached files are uploaded on their own.
const maxMessage = 36 << 20

// bodyLimits are the requests that may be larger than Tern's 1 MB.
var bodyLimits = map[string]int64{
	"/api/mail/upload":     MaxUpload + 1<<20, // the form around the file
	"/api/mail/send":       maxMessage,
	"/api/mail/draft":      maxMessage,
	"/api/mail/schedule":   maxMessage,
	"/api/mail/templates":  4 << 20,
	"/api/mail/identity":   4 << 20,
	"/api/contacts/import": 11 << 20,
}

// BodyLimits is a hook that lets those requests be as large as they may.
// Typed routes read the body before they could say so themselves.
func BodyLimits(ctx *kit.Ctx) error {
	if n, ok := bodyLimits[ctx.Request.URL.Path]; ok {
		ctx.SetBodyLimit(n)
	}
	return nil
}
