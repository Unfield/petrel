package app

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/mail"
)

// FileHandOff is an attachment the native app passes to the browser, to
// save in the provider's file picker (keel Office) or open a copy of in
// its editor: the picker talks to web pages only, and the browser has
// the user's sign-in there.
type FileHandOff struct {
	UserID  int64
	Message string
	Part    string
	Mode    string // save, edit, or open (picking files for the app)
	Name    string
	Type    string
	// What the browser picked, for open.
	Picked  []Upload
	Links   []PickedLink
	Done    bool
	expires time.Time
}

// fileHandOffTTL is how long the browser has to take the file.
const fileHandOffTTL = 15 * time.Minute

var fileHandOffs = struct {
	sync.Mutex
	m map[string]*FileHandOff
}{m: map[string]*FileHandOff{}}

// HandOffFile gives an attachment of the user's a token the browser can
// fetch it with for a while, without the user's session.
// For RawPart, subject names the .eml file.
func (m *MailAccounts) HandOffFile(ctx context.Context, userID int64, message, part, mode, subject string) (string, error) {
	account, id, ok := SplitID(message)
	if !ok {
		return "", kit.NotFound()
	}
	p, _, err := m.Provider(ctx, userID, account)
	if err != nil {
		return "", MailError(ctx, err)
	}
	var att mail.Attachment
	if part == RawPart {
		// The whole message, as an .eml file named after its subject.
		r, err := m.Raw(ctx, userID, message)
		if err != nil {
			return "", MailError(ctx, err)
		}
		r.Close()
		att = mail.Attachment{Name: EMLName(subject), Type: "message/rfc822"}
	} else {
		a, body, err := p.Attachment(ctx, id, part)
		if err != nil {
			return "", MailError(ctx, err)
		}
		body.Close()
		att = a
	}
	// Invoices are PDF or XML (e-invoices), up to 25 MB, as the web's button.
	if mode == "invoice" && (att.Size > MaxInvoice || !invoiceName.MatchString(att.Name)) {
		return "", kit.Error(http.StatusBadRequest, tr(ctx, "native.notInvoice"))
	}
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	now := time.Now()
	fileHandOffs.Lock()
	defer fileHandOffs.Unlock()
	for k, h := range fileHandOffs.m {
		if now.After(h.expires) {
			delete(fileHandOffs.m, k)
		}
	}
	fileHandOffs.m[token] = &FileHandOff{UserID: userID, Message: message, Part: part, Mode: mode, Name: att.Name, Type: att.Type, expires: now.Add(fileHandOffTTL)}
	return token, nil
}

// HandedOff is the file a token stands for, while it is good.
func HandedOff(token string) (*FileHandOff, bool) {
	fileHandOffs.Lock()
	defer fileHandOffs.Unlock()
	h, ok := fileHandOffs.m[token]
	if !ok || time.Now().After(h.expires) {
		return nil, false
	}
	return h, true
}

// RawPart hands off the whole message rather than an attachment.
const RawPart = "raw"

// EMLName is a file name for a message: its subject, without what file
// systems refuse, and .eml.
func EMLName(subject string) string {
	name := strings.Map(func(r rune) rune {
		if r < 0x20 || strings.ContainsRune(`\/:*?"<>|`, r) {
			return ' '
		}
		return r
	}, subject)
	name = strings.Join(strings.Fields(name), " ")
	if r := []rune(name); len(r) > 120 {
		name = string(r[:120])
	}
	if name == "" {
		name = "message"
	}
	return name + ".eml"
}

// HandedOffBody opens the attachment a token stands for.
func (m *MailAccounts) HandedOffBody(ctx context.Context, h *FileHandOff) (mail.Attachment, io.ReadCloser, error) {
	account, id, ok := SplitID(h.Message)
	if !ok {
		return mail.Attachment{}, nil, kit.NotFound()
	}
	if h.Part == RawPart {
		r, err := m.Raw(ctx, h.UserID, h.Message)
		return mail.Attachment{Name: h.Name, Type: h.Type}, r, err
	}
	p, _, err := m.Provider(ctx, h.UserID, account)
	if err != nil {
		return mail.Attachment{}, nil, MailError(ctx, err)
	}
	return p.Attachment(ctx, id, h.Part)
}

// PickedLink is a link to a file the picker shared instead of the file.
type PickedLink struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// HandOffPick gives the native app a token for the browser to pick files
// in the provider's file picker with (mode "open").
func HandOffPick(userID int64) (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	fileHandOffs.Lock()
	defer fileHandOffs.Unlock()
	fileHandOffs.m[token] = &FileHandOff{UserID: userID, Mode: "open", expires: time.Now().Add(fileHandOffTTL)}
	return token, nil
}

// Picking is the pick a token stands for, while it is good.
func Picking(token string) (*FileHandOff, bool) {
	h, ok := HandedOff(token)
	if !ok || h.Mode != "open" {
		return nil, false
	}
	return h, true
}

// AddPicked keeps what the browser picked for the app: files it saved as
// the user's uploads, or links. Done says the picking has ended.
func AddPicked(token string, files []Upload, links []PickedLink, done bool) bool {
	fileHandOffs.Lock()
	defer fileHandOffs.Unlock()
	h, ok := fileHandOffs.m[token]
	if !ok || h.Mode != "open" || time.Now().After(h.expires) {
		return false
	}
	h.Picked = append(h.Picked, files...)
	h.Links = append(h.Links, links...)
	h.Done = h.Done || done
	return true
}

// TakePicked hands the app what was picked with its token, once: the
// token ends when the picking has. Only the user who asked may.
func TakePicked(token string, userID int64) (files []Upload, links []PickedLink, done, ok bool) {
	fileHandOffs.Lock()
	defer fileHandOffs.Unlock()
	h, found := fileHandOffs.m[token]
	if !found || h.Mode != "open" || h.UserID != userID || time.Now().After(h.expires) {
		return nil, nil, false, false
	}
	if !h.Done {
		return nil, nil, false, true
	}
	delete(fileHandOffs.m, token)
	return h.Picked, h.Links, true, true
}

// MaxInvoice is the largest attachment filed as an invoice.
const MaxInvoice = 25 << 20

var invoiceName = regexp.MustCompile(`(?i)\.(pdf|xml)$`)
