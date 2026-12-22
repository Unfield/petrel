// Package files is where the native app sends the browser to put an
// attachment into the provider's file picker (keel Office): a button that
// opens the picker, as the web reader's buttons do.
package files

import (
	"net/http"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

// Access: the browser may not be signed in to Petrel; the token is the proof.
var Access = kit.Public

type Page struct {
	Token  string `json:"token"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Mode   string `json:"mode"`
	Picker string `json:"picker"`
	URL    string `json:"url"`
}

func Load(ctx *kit.Ctx) (Page, error) {
	t := ctx.URL().Query().Get("t")
	h, ok := app.HandedOff(t)
	if !ok || app.Current.Files == nil {
		return Page{}, kit.Error(http.StatusNotFound, ctx.T("native.fileGone"))
	}
	return Page{Token: t, Name: h.Name, Type: h.Type, Mode: h.Mode, Picker: app.Current.Files.Name, URL: app.Current.Files.URL}, nil
}
