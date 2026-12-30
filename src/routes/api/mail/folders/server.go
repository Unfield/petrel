// Package folders makes, renames, deletes and empties folders.
package folders

import (
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type In struct {
	Op string `json:"op" validate:"required,oneof=create|rename|move|delete|empty|readAll"`
	// Account is where a folder is created.
	Account int64 `json:"account"`
	// Folder is the global ID of the folder to change.
	Folder string `json:"folder"`
	// Parent is the folder to create one in, or move it to, if any.
	Parent string `json:"parent"`
	Name   string `json:"name" validate:"max=200"`
}

type Out struct {
	app.FolderChange
	Changed int `json:"changed"`
}

func POST(ctx *kit.Ctx, in In) (Out, error) {
	m, user := app.Current.Mail, app.UserID(ctx)
	switch in.Op {
	case "create":
		id, err := m.CreateFolder(ctx, user, in.Account, in.Name, in.Parent)
		return Out{FolderChange: app.FolderChange{Folder: id}}, err
	case "rename":
		c, err := m.RenameFolder(ctx, user, in.Folder, in.Name)
		return Out{FolderChange: c}, err
	case "move":
		c, err := m.MoveFolder(ctx, user, in.Folder, in.Parent)
		return Out{FolderChange: c}, err
	case "delete":
		c, err := m.DeleteFolder(ctx, user, in.Folder)
		return Out{FolderChange: c}, err
	case "empty":
		n, err := m.EmptyFolder(ctx, user, in.Folder)
		return Out{Changed: n}, err
	default:
		n, err := m.MarkAllRead(ctx, user, in.Folder)
		return Out{Changed: n}, err
	}
}
