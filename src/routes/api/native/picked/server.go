// Package picked passes files between the browser, where the user picks
// them in the provider's file picker (keel Office), and the native app,
// which attaches them. The browser keeps each file as the user's upload,
// as the app's own attachments are, and the app takes their IDs.
package picked

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/Unfield/Tern/accounts"
	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
)

// Access: the browser may not be signed in to Petrel, so its token is the
// proof; GET checks the signed-in user itself.
var Access = kit.Public

type Out struct {
	// Done: the picking has ended; the token with it.
	Done  bool             `json:"done"`
	Files []app.Upload     `json:"files"`
	Links []app.PickedLink `json:"links"`
}

// GET is the app asking whether the browser picked something yet.
func GET(ctx *kit.Ctx) error {
	u := accounts.Current(ctx)
	if u == nil {
		return kit.Error(http.StatusUnauthorized, ctx.T("native.fileGone"))
	}
	files, links, done, ok := app.TakePicked(ctx.URL().Query().Get("t"), u.ID)
	if !ok {
		return kit.Error(http.StatusNotFound, ctx.T("native.fileGone"))
	}
	if files == nil {
		files = []app.Upload{}
	}
	if links == nil {
		links = []app.PickedLink{}
	}
	return ctx.JSON(http.StatusOK, Out{Done: done, Files: files, Links: links})
}

// POST is the browser page passing on what the picker gave it: one file
// as the body (?name=…), or, with ?done=1, the links as JSON and the end
// of the picking.
func POST(ctx *kit.Ctx) error {
	q := ctx.URL().Query()
	h, ok := app.Picking(q.Get("t"))
	if !ok {
		return kit.Error(http.StatusNotFound, ctx.T("native.fileGone"))
	}
	r := ctx.Request
	if q.Get("done") != "" {
		var links []app.PickedLink
		var in struct {
			Links []app.PickedLink `json:"links"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in); err == nil {
			for _, l := range in.Links {
				if strings.HasPrefix(l.URL, "https://") {
					links = append(links, l)
				}
			}
		}
		app.AddPicked(q.Get("t"), nil, links, true)
		return ctx.JSON(http.StatusOK, struct{}{})
	}
	ctx.SetBodyLimit(app.MaxUpload + 1)
	data, err := io.ReadAll(io.LimitReader(r.Body, app.MaxUpload+1))
	if err != nil || len(data) > app.MaxUpload {
		return kit.Error(http.StatusRequestEntityTooLarge, ctx.T("e.tooLarge"))
	}
	name := q.Get("name")
	if name == "" {
		name = "file"
	}
	typ := r.Header.Get("Content-Type")
	if typ == "" || typ == "application/octet-stream" {
		typ = http.DetectContentType(data)
	}
	up, err := app.Current.Mail.SaveUpload(ctx, h.UserID, name, typ, data)
	if err != nil {
		return err
	}
	if !app.AddPicked(q.Get("t"), []app.Upload{up}, nil, false) {
		return kit.Error(http.StatusNotFound, ctx.T("native.fileGone"))
	}
	return ctx.JSON(http.StatusOK, up)
}
