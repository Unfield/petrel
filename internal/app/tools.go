package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/mail"
)

// The everyday tools around messages: folders, emptying the trash, the
// original message, unsubscribing and blocking.

func (m *MailAccounts) changed(userID, account int64) {
	m.forgetBoxes(account)
	_ = m.Hub.Publish("user:"+strconv.FormatInt(userID, 10), Change{AccountID: account})
}

// folders returns an account's FolderProvider and its mailboxes.
func (m *MailAccounts) folders(ctx context.Context, userID, account int64) (mail.FolderProvider, []mail.Mailbox, error) {
	p, _, err := m.Provider(ctx, userID, account)
	if err != nil {
		return nil, nil, MailError(ctx, err)
	}
	fp, ok := p.(mail.FolderProvider)
	if !ok {
		return nil, nil, kit.Error(http.StatusBadRequest, tr(ctx, "e.unsupported"))
	}
	boxes, err := m.Boxes(ctx, userID, account, true)
	if err != nil {
		return nil, nil, MailError(ctx, err)
	}
	return fp, boxes, nil
}

// ownFolder finds a folder the user made: the standard ones (Inbox,
// Trash…) can't be renamed or deleted.
func ownFolder(ctx context.Context, boxes []mail.Mailbox, id string) error {
	for _, b := range boxes {
		if b.ID == id {
			if b.Role != "" {
				return kit.Error(http.StatusBadRequest, tr(ctx, "e.standardFolder"))
			}
			return nil
		}
	}
	return kit.NotFound()
}

// folderIn is the user's own folder another one is in, or "": what is in
// the inbox or another standard one stands at the top.
func folderIn(boxes []mail.Mailbox, b mail.Mailbox) string {
	for _, p := range boxes {
		if p.ID == b.Parent && p.Role == "" {
			return p.ID
		}
	}
	return ""
}

// nameTaken says whether a folder of that name is there already, other than
// except.
func nameTaken(boxes []mail.Mailbox, parent, name, except string) bool {
	for _, b := range boxes {
		if b.ID != except && strings.EqualFold(b.Name, strings.TrimSpace(name)) && folderIn(boxes, b) == parent {
			return true
		}
	}
	return false
}

// inside lists the folders in a folder, the deepest first.
func inside(boxes []mail.Mailbox, id string) []mail.Mailbox {
	var out []mail.Mailbox
	for _, b := range boxes {
		if b.Parent == id && b.ID != id && len(out) < len(boxes) {
			out = append(append(out, inside(boxes, b.ID)...), b)
		}
	}
	return out
}

func folderError(ctx context.Context, err error) error {
	if errors.Is(err, mail.ErrName) {
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.folderName"))
	}
	return MailError(ctx, err)
}

// CreateFolder makes a folder in an account, inside parent (a global ID)
// if given, and returns its global ID.
func (m *MailAccounts) CreateFolder(ctx context.Context, userID, account int64, name, parent string) (string, error) {
	fp, boxes, err := m.folders(ctx, userID, account)
	if err != nil {
		return "", err
	}
	pid := ""
	if parent != "" {
		a, id, ok := SplitID(parent)
		if !ok || a != account {
			return "", kit.NotFound()
		}
		pid = id
	}
	if nameTaken(boxes, pid, name, "") {
		return "", kit.Error(http.StatusBadRequest, tr(ctx, "e.folderExists"))
	}
	id, err := fp.CreateMailbox(ctx, name, pid)
	if err != nil {
		return "", folderError(ctx, err)
	}
	m.changed(userID, account)
	return GlobalID(account, id), nil
}

// FolderChange is a folder's ID after a change, and how many filters
// followed it or were turned off. FiltersFailed: they should have, but the
// mail server didn't take them.
type FolderChange struct {
	Folder        string `json:"folder,omitempty"`
	Filters       int    `json:"filters,omitempty"`
	FiltersFailed bool   `json:"filtersFailed,omitempty"`
}

// RenameFolder renames one of the user's own folders.
func (m *MailAccounts) RenameFolder(ctx context.Context, userID int64, folder, name string) (out FolderChange, err error) {
	account, id, ok := SplitID(folder)
	if !ok {
		return out, kit.NotFound()
	}
	fp, boxes, err := m.folders(ctx, userID, account)
	if err != nil {
		return out, err
	}
	if err := ownFolder(ctx, boxes, id); err != nil {
		return out, err
	}
	for _, b := range boxes {
		if b.ID == id && nameTaken(boxes, folderIn(boxes, b), name, id) {
			return out, kit.Error(http.StatusBadRequest, tr(ctx, "e.folderExists"))
		}
	}
	now, err := fp.RenameMailbox(ctx, id, name)
	if err != nil {
		return out, folderError(ctx, err)
	}
	m.changed(userID, account)
	out.Folder = GlobalID(account, now)
	n, ferr := m.followPaths(ctx, userID, account, boxes, id, now)
	out.Filters, out.FiltersFailed = n, ferr != nil
	return out, nil
}

// MoveFolder puts one of the user's own folders inside another, or at the
// top if parent is "", with everything in it.
func (m *MailAccounts) MoveFolder(ctx context.Context, userID int64, folder, parent string) (out FolderChange, err error) {
	account, id, ok := SplitID(folder)
	if !ok {
		return out, kit.NotFound()
	}
	fp, boxes, err := m.folders(ctx, userID, account)
	if err != nil {
		return out, err
	}
	if err := ownFolder(ctx, boxes, id); err != nil {
		return out, err
	}
	pid := ""
	if parent != "" {
		a, p, ok := SplitID(parent)
		if !ok || a != account {
			return out, kit.NotFound()
		}
		if err := ownFolder(ctx, boxes, p); err != nil {
			return out, err
		}
		pid = p
	}
	for _, b := range append(inside(boxes, id), mail.Mailbox{ID: id}) {
		if b.ID == pid {
			return out, kit.Error(http.StatusBadRequest, tr(ctx, "e.folderInside"))
		}
	}
	for _, b := range boxes {
		if b.ID == id && nameTaken(boxes, pid, b.Name, id) {
			return out, kit.Error(http.StatusBadRequest, tr(ctx, "e.folderExists"))
		}
	}
	now, err := fp.MoveMailbox(ctx, id, pid)
	if err != nil {
		return out, folderError(ctx, err)
	}
	m.changed(userID, account)
	out.Folder = GlobalID(account, now)
	n, ferr := m.followPaths(ctx, userID, account, boxes, id, now)
	out.Filters, out.FiltersFailed = n, ferr != nil
	return out, nil
}

// DeleteFolder deletes one of the user's own folders, with the mail and the
// folders in it.
func (m *MailAccounts) DeleteFolder(ctx context.Context, userID int64, folder string) (out FolderChange, err error) {
	account, id, ok := SplitID(folder)
	if !ok {
		return out, kit.NotFound()
	}
	fp, boxes, err := m.folders(ctx, userID, account)
	if err != nil {
		return out, err
	}
	if err := ownFolder(ctx, boxes, id); err != nil {
		return out, err
	}
	within := inside(boxes, id)
	for _, b := range within {
		if b.Role != "" {
			return out, kit.Error(http.StatusBadRequest, tr(ctx, "e.standardFolder"))
		}
	}
	defer m.changed(userID, account)
	gone := map[string]string{}
	for _, b := range boxes {
		if b.ID == id {
			gone[b.Path] = ""
		}
	}
	for _, b := range within {
		gone[b.Path] = ""
	}
	for _, b := range append(within, mail.Mailbox{ID: id}) {
		if err := fp.DeleteMailbox(ctx, b.ID); err != nil {
			return out, MailError(ctx, err)
		}
	}
	n, ferr := m.followFolder(ctx, userID, account, gone)
	out.Filters, out.FiltersFailed = n, ferr != nil
	return out, nil
}

// each runs fn on the IDs in a folder, a page at a time, newest first.
// Only matching messages count when unread is set.
func (m *MailAccounts) each(ctx context.Context, userID int64, folder string, unread bool, fn func(p mail.Provider, ids []string) error) (int64, int, error) {
	account, box, ok := SplitID(folder)
	if !ok {
		return 0, 0, kit.NotFound()
	}
	p, _, err := m.Provider(ctx, userID, account)
	if err != nil {
		return 0, 0, MailError(ctx, err)
	}
	n := 0
	for range 100 { // 50,000 messages at most
		page, err := p.Query(ctx, mail.Query{MailboxID: box, Unread: unread, Limit: 500})
		if err != nil {
			return account, n, MailError(ctx, err)
		}
		if len(page.Messages) == 0 {
			break
		}
		ids := make([]string, len(page.Messages))
		for i, s := range page.Messages {
			ids[i] = s.ID
		}
		if err := fn(p, ids); err != nil {
			return account, n, MailError(ctx, err)
		}
		n += len(ids)
	}
	return account, n, nil
}

// EmptyFolder deletes everything in a Trash or Junk folder for good.
func (m *MailAccounts) EmptyFolder(ctx context.Context, userID int64, folder string) (int, error) {
	account, box, ok := SplitID(folder)
	if !ok {
		return 0, kit.NotFound()
	}
	boxes, err := m.Boxes(ctx, userID, account, false)
	if err != nil {
		return 0, MailError(ctx, err)
	}
	allowed := false
	for _, b := range boxes {
		allowed = allowed || (b.ID == box && (b.Role == mail.RoleTrash || b.Role == mail.RoleJunk))
	}
	if !allowed {
		return 0, kit.Error(http.StatusBadRequest, tr(ctx, "e.emptyOnly"))
	}
	_, n, err := m.each(ctx, userID, folder, false, func(p mail.Provider, ids []string) error { return p.Destroy(ctx, ids) })
	m.changed(userID, account)
	return n, err
}

// MarkAllRead marks every unread message in a folder as read.
func (m *MailAccounts) MarkAllRead(ctx context.Context, userID int64, folder string) (int, error) {
	yes := true
	account, n, err := m.each(ctx, userID, folder, true, func(p mail.Provider, ids []string) error { return p.SetFlags(ctx, ids, &yes, nil) })
	if account != 0 {
		m.changed(userID, account)
	}
	return n, err
}

// Raw returns a message as it was sent.
func (m *MailAccounts) Raw(ctx context.Context, userID int64, message string) (io.ReadCloser, error) {
	account, id, ok := SplitID(message)
	if !ok {
		return nil, kit.NotFound()
	}
	p, _, err := m.Provider(ctx, userID, account)
	if err != nil {
		return nil, MailError(ctx, err)
	}
	rp, ok := p.(mail.RawProvider)
	if !ok {
		return nil, kit.Error(http.StatusBadRequest, tr(ctx, "e.unsupported"))
	}
	r, err := rp.Raw(ctx, id)
	if err != nil {
		return nil, MailError(ctx, err)
	}
	return r, nil
}

// Unsubscribed says how unsubscribing went: done, or a page to open.
type Unsubscribed struct {
	Done bool   `json:"done"`
	URL  string `json:"url,omitempty"`
}

// Unsubscribe leaves the mailing list a message came from: with one click
// if the list allows it, else by email, else by opening its page.
func (m *MailAccounts) Unsubscribe(ctx context.Context, userID int64, message string) (*Unsubscribed, error) {
	account, id, ok := SplitID(message)
	if !ok {
		return nil, kit.NotFound()
	}
	p, acc, err := m.Provider(ctx, userID, account)
	if err != nil {
		return nil, MailError(ctx, err)
	}
	msg, err := p.Get(ctx, id)
	if err != nil {
		return nil, MailError(ctx, err)
	}
	u := msg.Unsubscribe
	if u == nil {
		return nil, kit.Error(http.StatusBadRequest, tr(ctx, "e.noList"))
	}
	if u.OneClick {
		if err := mail.OneClickUnsubscribe(ctx, u.URL, m.opts); err == nil {
			return &Unsubscribed{Done: true}, nil
		}
		// The list's server failed: fall back to email or its page.
	}
	if u.Mailto != "" {
		mu, err := url.Parse(u.Mailto)
		if err == nil && mu.Opaque != "" {
			q := mu.Query()
			subject := q.Get("subject")
			if subject == "" {
				subject = "unsubscribe"
			}
			out := mail.Outgoing{From: mail.Address{Name: acc.DisplayName, Email: acc.Email}, To: []mail.Address{{Email: mu.Opaque}}, Subject: subject, Text: q.Get("body")}
			if out.Text == "" {
				out.Text = "unsubscribe"
			}
			if err := p.Send(ctx, out); err == nil {
				return &Unsubscribed{Done: true}, nil
			}
		}
	}
	if u.URL != "" {
		return &Unsubscribed{URL: u.URL}, nil
	}
	return nil, kit.Error(http.StatusBadGateway, tr(ctx, "e.unsubscribe"))
}

// Block makes a filter that sends a message's sender to the trash from now
// on, and returns the address.
func (m *MailAccounts) Block(ctx context.Context, userID int64, message string) (email string, known bool, err error) {
	account, id, ok := SplitID(message)
	if !ok {
		return "", false, kit.NotFound()
	}
	p, _, err := m.Provider(ctx, userID, account)
	if err != nil {
		return "", false, MailError(ctx, err)
	}
	msg, err := p.Get(ctx, id)
	if err != nil {
		return "", false, MailError(ctx, err)
	}
	if len(msg.From) == 0 || msg.From[0].Email == "" {
		return "", false, kit.Error(http.StatusBadRequest, tr(ctx, "e.noSender"))
	}
	from := strings.ToLower(msg.From[0].Email)
	f, err := m.Filters(ctx, userID, account)
	if err != nil {
		return "", false, err
	}
	if !f.Supported {
		return "", false, kit.Error(http.StatusBadRequest, tr(ctx, "e.noSieve"))
	}
	for _, r := range f.Rules {
		if len(r.If) == 1 && r.If[0].Field == "from" && r.If[0].Value == from && r.Enabled {
			return from, true, nil
		}
	}
	rule := mail.Rule{Name: tr(ctx, "acc.f.blocked", map[string]any{"email": from}), Enabled: true,
		If: []mail.Condition{{Field: "from", Op: "contains", Value: from}}, Then: []mail.Action{{Type: "delete"}, {Type: "stop"}}}
	if err := m.SaveFilters(ctx, userID, account, append([]mail.Rule{rule}, f.Rules...), f.Vacation); err != nil {
		return "", false, kit.Error(http.StatusBadGateway, err.Error())
	}
	return from, false, nil
}

// Message reads one message, cleaned to show, and learns its sender as a
// contact.
func (m *MailAccounts) Message(ctx context.Context, userID int64, message string) (*MessageView, error) {
	return m.message(ctx, userID, message, false)
}

// Peek is Message without its traces: the sender doesn't become a contact,
// nor is their key kept, so the caution about a new sender is still there
// when the message is opened.
func (m *MailAccounts) Peek(ctx context.Context, userID int64, message string) (*MessageView, error) {
	return m.message(ctx, userID, message, true)
}

func (m *MailAccounts) message(ctx context.Context, userID int64, message string, peek bool) (*MessageView, error) {
	account, id, ok := SplitID(message)
	if !ok {
		return nil, kit.NotFound()
	}
	p, _, err := m.Provider(ctx, userID, account)
	if err != nil {
		return nil, MailError(ctx, err)
	}
	msg, err := p.Get(ctx, id)
	if err != nil {
		return nil, MailError(ctx, err)
	}
	boxes, _ := m.Boxes(ctx, userID, account, false)
	sv := View(account, msg.Summary, boxes)
	// Looked at before reading it makes the sender known.
	var caution *CautionView
	if !msg.Spoofed {
		caution = m.caution(ctx, userID, msg, sv.MailboxRole)
	}
	// A sender that pretends to be someone isn't learned by being read:
	// reading it again would make it known and quiet the warning.
	if !peek && (caution == nil || caution.Kind == "first") {
		m.Remember(ctx, userID, msg.From, 1)
	}
	// The vote links are for mail programs without buttons: Petrel has its own.
	if len(msg.Vote) > 0 {
		msg.HTML = mail.StripVoteLinks(msg.HTML)
	}
	// Nobody knows a mail server that returns mail: not worth a word.
	if msg.Bounce != nil && caution != nil && caution.Kind == "first" {
		caution = nil
	}
	v := &MessageView{
		SummaryView: sv, Caution: caution, Vote: msg.Vote,
		ReplyTo: msg.ReplyTo, Bcc: msg.Bcc, Body: mail.Clean(msg), Attachments: []AttachmentView{},
		Unsubscribe: msg.Unsubscribe, Reaction: msg.Reaction, ReadReceipt: msg.ReadReceipt, Bounce: msg.Bounce, Spoofed: msg.Spoofed,
	}
	for _, a := range msg.Attachments {
		v.Attachments = append(v.Attachments, AttachmentView{
			Attachment: a,
			URL:        "/api/mail/attachment?id=" + url.QueryEscape(message) + "&part=" + url.QueryEscape(a.ID),
		})
	}
	if !peek {
		m.keepAutocrypt(ctx, userID, msg)
	}
	if msg.SMIMEEncrypted {
		v.SMIME = "encrypted"
	} else if msg.SMIMESigned {
		v.Signed = checkSMIME(ctx, p, id, msg)
	}
	m.openPGP(ctx, userID, p, id, msg, v, message)
	me := []string{}
	if ids, err := m.Identities(ctx, userID); err == nil {
		for _, i := range ids {
			me = append(me, i.Email)
		}
	}
	v.Receipt = m.receiptPending(ctx, userID, account, msg, me, v.MailboxRole)
	if len(msg.Vote) > 0 && len(msg.From) > 0 {
		for _, e := range me {
			if strings.EqualFold(e, msg.From[0].Email) {
				v.Poll = poll(ctx, p, boxes, msg)
				break
			}
		}
	}
	if v.Invite == nil {
		v.Invite = m.invite(ctx, p, id, msg.Attachments, me)
		if v.Invite != nil {
			m.answeredInvite(ctx, userID, account, msg, v.Invite)
			m.conflicts(ctx, userID, v.Invite)
			m.heldCancelled(ctx, userID, account, v.Invite)
			m.answersSoFar(ctx, userID, account, msg, v.MailboxRole, me, v.Invite)
			m.changedInvite(ctx, userID, account, msg, v.MailboxRole, v.Invite)
		}
	}
	return v, nil
}

// maxSigned is the largest message whose S/MIME signature is checked.
const maxSigned = 50 << 20

// checkSMIME checks a message's S/MIME signature, which takes its original.
func checkSMIME(ctx context.Context, p mail.Provider, id string, msg *mail.Message) *mail.SMIMESignature {
	rp, ok := p.(mail.RawProvider)
	if !ok {
		return nil
	}
	r, err := rp.Raw(ctx, id)
	if err != nil {
		return &mail.SMIMESignature{Status: "unknown"}
	}
	raw, err := io.ReadAll(io.LimitReader(r, maxSigned+1))
	r.Close()
	if err != nil || len(raw) > maxSigned {
		return &mail.SMIMESignature{Status: "unknown"}
	}
	return mail.CheckSMIME(raw, msg.From, msg.Date, nil)
}
