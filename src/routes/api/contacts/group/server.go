// Package group renames a contact group, or removes it when To is empty.
package group

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type In struct {
	Name string `json:"name" validate:"required,max=60"`
	To   string `json:"to" validate:"max=60"`
}

func POST(ctx *kit.Ctx, in In) (struct{}, error) {
	return struct{}{}, app.Current.Mail.RenameGroup(ctx, app.UserID(ctx), in.Name, in.To)
}
