package mail

import (
	"mime"
	"strconv"
	"strings"
)

// extensions are the usual ones: mime.ExtensionsByType gives them sorted,
// which makes a photo a .jfif.
var extensions = map[string]string{
	"image/jpeg": ".jpg", "image/png": ".png", "image/gif": ".gif", "image/webp": ".webp", "image/heic": ".heic", "image/svg+xml": ".svg", "image/tiff": ".tiff",
	"application/pdf": ".pdf", "application/zip": ".zip", "text/calendar": ".ics", "text/plain": ".txt", "text/html": ".html", "text/csv": ".csv", "text/vcard": ".vcf",
	"message/rfc822": ".eml", "audio/mpeg": ".mp3", "audio/mp4": ".m4a", "video/mp4": ".mp4", "video/quicktime": ".mov",
}

// unnamed names a message's attachments that came without a name. The list
// and the message itself name them alike, so one finds the other.
type unnamed map[string]int

func (u unnamed) name(typ string) string {
	typ = strings.ToLower(strings.TrimSpace(typ))
	ext, ok := extensions[typ]
	if !ok {
		if exts, _ := mime.ExtensionsByType(typ); len(exts) > 0 {
			ext = exts[0]
		}
	}
	u[ext]++
	if n := u[ext]; n > 1 {
		return "attachment-" + strconv.Itoa(n) + ext
	}
	return "attachment" + ext
}
