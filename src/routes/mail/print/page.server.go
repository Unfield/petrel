// Package print is a message, or a whole conversation, laid out for paper.
package print

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type Page struct {
	Messages []app.MessageView `json:"messages"`
	Images   bool              `json:"images"`
}

// Load takes one id, or several (id=…&id=…) for a conversation, oldest first.
func Load(ctx *kit.Ctx) (Page, error) {
	q := ctx.URL().Query()
	ids := q["id"]
	if len(ids) > 100 {
		ids = ids[:100]
	}
	p := Page{Messages: make([]app.MessageView, 0, len(ids)), Images: q.Get("images") == "1"}
	for _, id := range ids {
		v, err := app.Current.Mail.Message(ctx, app.UserID(ctx), id)
		if err != nil {
			return Page{}, err
		}
		p.Messages = append(p.Messages, *v)
	}
	return p, nil
}
