// Package contacts leads old links to the address book to where it is now,
// beside the mail.
package contacts

import (
	"net/http"
	"net/url"

	"github.com/Unfield/Tern/kit"
)

var Access = kit.SignedIn

func GET(ctx *kit.Ctx) error {
	to := "/mail?view=contacts"
	if q := ctx.URL().Query().Get("q"); q != "" {
		to += "&q=" + url.QueryEscape(q)
	}
	return kit.Redirect(http.StatusSeeOther, to)
}
