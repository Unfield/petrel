// Package attachments downloads all of a message's attachments as one ZIP
// file, as Gmail and Outlook offer.
package attachments

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"strings"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
	"petrel/internal/mail"
)

var Access = kit.SignedIn

func GET(ctx *kit.Ctx) error {
	account, id, ok := app.SplitID(ctx.URL().Query().Get("id"))
	if !ok {
		return kit.NotFound()
	}
	p, _, err := app.Current.Mail.Provider(ctx, app.UserID(ctx), account)
	if err != nil {
		return app.MailError(ctx, err)
	}
	msg, err := p.Get(ctx, id)
	if err != nil {
		return app.MailError(ctx, err)
	}
	// What the reader lists: not the pictures the text shows.
	var files []int
	for i, a := range msg.Attachments {
		if !a.Inline || a.CID == "" {
			files = append(files, i)
		}
	}
	if len(files) == 0 {
		return kit.NotFound()
	}
	w := ctx.Writer()
	h := w.Header()
	h.Set("Content-Type", "application/zip")
	h.Set("Cache-Control", "private, no-store")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": ZipName(msg.Subject)}))
	z := zip.NewWriter(w)
	used := map[string]bool{}
	for _, i := range files {
		a := msg.Attachments[i]
		if err := add(ctx, z, p, msg, id, a.ID, i, used); err != nil {
			// Headers are out: the ZIP ends with what came so far.
			break
		}
	}
	return z.Close()
}

// add writes one attachment into the ZIP. An error with nothing written
// yet is errNotThere, and the ZIP can go on.
func add(ctx *kit.Ctx, z *zip.Writer, p mail.Provider, msg *mail.Message, id, part string, i int, used map[string]bool) error {
	att, body, err := p.Attachment(ctx, id, part)
	if err != nil {
		return errNotThere{err}
	}
	defer body.Close()
	f, err := z.CreateHeader(&zip.FileHeader{Name: Unique(FileName(att.Name, i), used), Method: zip.Deflate, Modified: msg.Date})
	if err != nil {
		return err
	}
	_, err = io.Copy(f, body)
	return err
}

type errNotThere struct{ error }

// maxFiles is how many files of several messages go into one ZIP.
const maxFiles = 200

// POST downloads files of several messages, chosen in Files, as one ZIP. The
// ZIP has those that are still there; the caller counts them.
func POST(ctx *kit.Ctx) error {
	var in []struct{ ID, Name string }
	if json.NewDecoder(ctx.Request.Body).Decode(&in) != nil || len(in) == 0 || len(in) > maxFiles {
		return kit.Error(http.StatusBadRequest, ctx.T("e.zipFiles", map[string]any{"n": maxFiles}))
	}
	type source struct {
		p   mail.Provider
		id  string
		msg *mail.Message
	}
	from := map[string]source{}
	for _, f := range in {
		if _, ok := from[f.ID]; ok {
			continue
		}
		account, id, ok := app.SplitID(f.ID)
		if !ok {
			return kit.NotFound()
		}
		p, _, err := app.Current.Mail.Provider(ctx, app.UserID(ctx), account)
		if err != nil {
			return app.MailError(ctx, err)
		}
		s := source{p: p, id: id}
		if s.msg, err = p.Get(ctx, id); err != nil && !errors.Is(err, mail.ErrNotFound) {
			return app.MailError(ctx, err)
		}
		from[f.ID] = s
	}
	w := ctx.Writer()
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Cache-Control", "private, no-store")
	z := zip.NewWriter(w)
	used := map[string]bool{}
	for i, f := range in {
		s := from[f.ID]
		if s.msg == nil {
			continue
		}
		for _, a := range s.msg.Attachments {
			if a.Name != f.Name {
				continue
			}
			err := add(ctx, z, s.p, s.msg, s.id, a.ID, i, used)
			var gone errNotThere
			if err != nil && !errors.As(err, &gone) {
				return nil // cut short: without its end it is no ZIP
			}
			break
		}
	}
	return z.Close()
}

// ZipName is the download's name: the subject, safe as a file name.
func ZipName(subject string) string {
	s := strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`\/:*?"<>|`, r) {
			return ' '
		}
		return r
	}, subject)), " ")
	if r := []rune(s); len(r) > 80 {
		s = string(r[:80])
	}
	if s == "" {
		s = "attachments"
	}
	return s + ".zip"
}

// FileName is an attachment's name inside the ZIP: no folders.
func FileName(name string, i int) string {
	name = path.Base(strings.ReplaceAll(name, `\`, "/"))
	if name == "" || name == "." || name == "/" || name == ".." {
		return fmt.Sprintf("attachment-%d", i+1)
	}
	return name
}

// Unique makes a name not yet used: report.pdf, report (2).pdf, …
func Unique(name string, used map[string]bool) string {
	ext := path.Ext(name)
	base := strings.TrimSuffix(name, ext)
	out := name
	for n := 2; used[strings.ToLower(out)]; n++ {
		out = fmt.Sprintf("%s (%d)%s", base, n, ext)
	}
	used[strings.ToLower(out)] = true
	return out
}
