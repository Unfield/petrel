package app

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"io"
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
	Mode    string // save or edit
	Name    string
	Type    string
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
func (m *MailAccounts) HandOffFile(ctx context.Context, userID int64, message, part, mode string) (string, error) {
	account, id, ok := SplitID(message)
	if !ok {
		return "", kit.NotFound()
	}
	p, _, err := m.Provider(ctx, userID, account)
	if err != nil {
		return "", MailError(ctx, err)
	}
	att, body, err := p.Attachment(ctx, id, part)
	if err != nil {
		return "", MailError(ctx, err)
	}
	body.Close()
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

// HandedOffBody opens the attachment a token stands for.
func (m *MailAccounts) HandedOffBody(ctx context.Context, h *FileHandOff) (mail.Attachment, io.ReadCloser, error) {
	account, id, ok := SplitID(h.Message)
	if !ok {
		return mail.Attachment{}, nil, kit.NotFound()
	}
	p, _, err := m.Provider(ctx, h.UserID, account)
	if err != nil {
		return mail.Attachment{}, nil, MailError(ctx, err)
	}
	return p.Attachment(ctx, id, h.Part)
}
