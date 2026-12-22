// Package attachments downloads all of a message's attachments as one ZIP
// file, as Gmail and Outlook offer.
package attachments

import (
	"archive/zip"
	"fmt"
	"io"
	"mime"
	"path"
	"strings"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/app"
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
		att, body, err := p.Attachment(ctx, id, a.ID)
		if err != nil {
			// Headers are out: the ZIP ends with what came so far.
			break
		}
		name := Unique(FileName(att.Name, i), used)
		f, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: msg.Date})
		if err == nil {
			_, err = io.Copy(f, body)
		}
		body.Close()
		if err != nil {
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
