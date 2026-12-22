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

// In names an attachment to save or edit, or, for open, nothing: the
// browser picks files for the app to attach.
type In struct {
	ID   string `json:"id"`
	Part string `json:"part"`
	Mode string `json:"mode" validate:"required,oneof=save|edit|open|invoice"`
	// Subject names the file when Part is "raw": the whole message.
	Subject string `json:"subject"`
}

type Out struct {
	// Path is the page to open, under Petrel's address.
	Path string `json:"path"`
	// Token is what the app asks for picked files with (open).
	Token string `json:"token,omitempty"`
}

// Picker names the provider's file picker for the app's buttons; "" if
// this Petrel has none.
type Picker struct {
	Name string `json:"name"`
	// Invoices: it also files invoices (PETREL_FILES_INVOICES).
	Invoices bool `json:"invoices"`
}

func GET(ctx *kit.Ctx) (Picker, error) {
	if app.Current.Files == nil {
		return Picker{}, nil
	}
	return Picker{Name: app.Current.Files.Name, Invoices: app.Current.Files.Invoices}, nil
}

func POST(ctx *kit.Ctx, in In) (Out, error) {
	if app.Current.Files == nil {
		return Out{}, kit.Error(http.StatusNotFound, ctx.T("native.noFiles"))
	}
	var token string
	var err error
	if in.Mode == "open" {
		token, err = app.HandOffPick(app.UserID(ctx))
	} else if in.Mode == "invoice" && !app.Current.Files.Invoices {
		return Out{}, kit.Error(http.StatusNotFound, ctx.T("native.noFiles"))
	} else if in.ID == "" || in.Part == "" || in.Part == app.RawPart && (in.Mode == "edit" || in.Mode == "invoice") {
		return Out{}, kit.Error(http.StatusBadRequest, ctx.T("native.fileGone"))
	} else {
		token, err = app.Current.Mail.HandOffFile(ctx, app.UserID(ctx), in.ID, in.Part, in.Mode, in.Subject)
	}
	if err != nil {
		return Out{}, err
	}
	return Out{Path: "native/files?t=" + url.QueryEscape(token), Token: token}, nil
}
