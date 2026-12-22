// Package templates lists, keeps and deletes the user's templates.
package templates

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

func GET(ctx *kit.Ctx) ([]app.Template, error) {
	return app.Current.Mail.Templates(ctx, app.UserID(ctx))
}

// In keeps a template (by name, replacing one of the same name), or with
// Delete set removes the one with ID.
type In struct {
	app.Template
	Delete bool `json:"delete"`
}

func POST(ctx *kit.Ctx, in In) (app.Template, error) {
	user := app.UserID(ctx)
	if in.Delete {
		return in.Template, app.Current.Mail.DeleteTemplate(ctx, user, in.ID)
	}
	return app.Current.Mail.SaveTemplate(ctx, user, in.Template)
}
