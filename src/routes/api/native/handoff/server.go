// Package handoff gives the native app an address for the browser, to put
// an attachment into the provider's file picker (keel Office) there.
package handoff

import (
	"net/http"
	"net/url"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

var Access = kit.SignedIn

type In struct {
	ID   string `json:"id" validate:"required"`
	Part string `json:"part" validate:"required"`
	Mode string `json:"mode" validate:"required,oneof=save|edit"`
}

type Out struct {
	// Path is the page to open, under Petrel's address.
	Path string `json:"path"`
}

// Picker names the provider's file picker for the app's buttons; "" if
// this Petrel has none.
type Picker struct {
	Name string `json:"name"`
}

func GET(ctx *kit.Ctx) (Picker, error) {
	if app.Current.Files == nil {
		return Picker{}, nil
	}
	return Picker{Name: app.Current.Files.Name}, nil
}

func POST(ctx *kit.Ctx, in In) (Out, error) {
	if app.Current.Files == nil {
		return Out{}, kit.Error(http.StatusNotFound, ctx.T("native.noFiles"))
	}
	token, err := app.Current.Mail.HandOffFile(ctx, app.UserID(ctx), in.ID, in.Part, in.Mode)
	if err != nil {
		return Out{}, err
	}
	return Out{Path: "native/files?t=" + url.QueryEscape(token)}, nil
}
