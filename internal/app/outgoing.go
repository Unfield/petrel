package app

import (
	"context"
	"net/http"
	gomail "net/mail"
	netmail "net/mail"
	"strings"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/mail"
)

// Draft is a message being written, as the compose window sends it.
type Draft struct {
	AccountID   int64     `json:"accountId" validate:"required"`
	To          string    `json:"to"`
	Cc          string    `json:"cc"`
	Bcc         string    `json:"bcc"`
	Subject     string    `json:"subject" validate:"max=998"`
	HTML        string    `json:"html"`
	Text        string    `json:"text"`
	ReplyTo     string    `json:"replyTo"`                    // the global ID of the message this answers
	Attachments []FileRef `json:"attachments"`                // uploads, or parts of messages
	DraftID     string    `json:"draftId"`                    // the saved draft this replaces
	DraftKey    string    `json:"draftKey" validate:"max=64"` // the browser's name for the draft, over all its saves
	IdentityID  int64     `json:"identityId"`                 // who it's from: 0 for the mailbox's default
	Encrypt     bool      `json:"encrypt"`                    // OpenPGP: to every recipient's key
	Sign        bool      `json:"sign"`                       // OpenPGP: with the sender's unlocked key
	FollowUp    int       `json:"followUp"`                   // days to wait for a reply before reminding; 0: don't
	Important   bool      `json:"important"`                  // sent as high importance
	Receipt     bool      `json:"receipt"`                    // asks for a read receipt
	Reaction    string    `json:"reaction"`                   // sends an emoji reaction to ReplyTo
	Separately  bool      `json:"separately"`                 // one copy to each To recipient, placeholders filled in
	Vote        []string  `json:"vote"`                       // choices to vote between, as Outlook's voting buttons
	Key         string    `json:"key" validate:"max=64"`      // the browser's name for this send: sent once, however often it asks
}

// maxSeparately is how many copies one message may go out as.
const maxSeparately = 200

// CheckSeparately says why a draft can't go to each recipient on their own.
func CheckSeparately(ctx context.Context, d Draft, m mail.Outgoing) error {
	switch {
	case d.Encrypt || d.Sign:
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.separatelyPGP", nil))
	case len(m.Cc)+len(m.Bcc) > 0:
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.separatelyCc", nil))
	case len(m.To) > maxSeparately:
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.separatelyMany", map[string]any{"n": maxSeparately}))
	}
	return nil
}

func parseList(ctx context.Context, s, field string) ([]mail.Address, error) {
	s = strings.TrimSpace(strings.Trim(strings.ReplaceAll(s, ";", ","), ", "))
	if s == "" {
		return nil, nil
	}
	list, err := gomail.ParseAddressList(s)
	if err != nil {
		return nil, kit.Error(http.StatusBadRequest, tr(ctx, "e.addresses", map[string]any{"field": field}))
	}
	out := make([]mail.Address, 0, len(list))
	for _, a := range list {
		out = append(out, mail.Address{Name: a.Name, Email: a.Address})
	}
	return out, nil
}

// Outgoing turns a draft into a message to send or save, with its
// threading headers and attachments.
func (m *MailAccounts) Outgoing(ctx *kit.Ctx, userID int64, d Draft, strict bool) (mail.Provider, mail.Outgoing, error) {
	if d.FollowUp < 0 || d.FollowUp > MaxFollowUpDays {
		return nil, mail.Outgoing{}, kit.Error(http.StatusBadRequest, tr(ctx, "e.followUp", map[string]any{"n": MaxFollowUpDays}))
	}
	p, acc, err := m.Provider(ctx, userID, d.AccountID)
	if err != nil {
		return nil, mail.Outgoing{}, MailError(ctx, err)
	}
	out := mail.Outgoing{From: mail.Address{Name: acc.DisplayName, Email: acc.Email}, Subject: d.Subject, HTML: d.HTML, Text: d.Text}
	if acc.Shared != nil && acc.Shared.Send == "none" && strict {
		return nil, out, kit.Error(http.StatusForbidden, tr(ctx, "e.shareNoSend"))
	}
	if id, err := m.fromIdentity(ctx, userID, d); err != nil {
		return nil, out, err
	} else if id != nil {
		out.From = mail.Address{Name: id.Name, Email: id.Email}
		out.ReplyTo, _ = parseList(ctx, id.ReplyTo, "Reply-To")
	}
	if acc.Shared != nil && acc.Shared.Send == "behalf" {
		// On behalf: the mailbox in From, the person who wrote in Sender,
		// as Outlook shows "X on behalf of Y".
		var name, email string
		if m.db.QueryRowContext(ctx, `SELECT name, email FROM tern_users WHERE id = ?`, userID).Scan(&name, &email) == nil {
			if out.Headers == nil {
				out.Headers = map[string]string{}
			}
			out.Headers["Sender"] = (&netmail.Address{Name: name, Address: email}).String()
		}
	}
	for _, f := range []struct {
		raw, name string
		into      *[]mail.Address
	}{{d.To, "To", &out.To}, {d.Cc, "Cc", &out.Cc}, {d.Bcc, "Bcc", &out.Bcc}} {
		list, err := parseList(ctx, f.raw, f.name)
		if err != nil && strict {
			return nil, out, err
		}
		*f.into = list
	}
	if a, id, ok := SplitID(d.ReplyTo); ok && a == d.AccountID {
		if orig, err := p.Get(ctx, id); err == nil && orig.MessageID != "" {
			out.InReplyTo = orig.MessageID
			out.References = append(append([]string{}, orig.References...), orig.MessageID)
		}
	}
	if d.Reaction != "" {
		if out.Reaction = mail.Reaction(d.Reaction); out.Reaction == "" || out.InReplyTo == "" {
			return nil, out, kit.Error(http.StatusBadRequest, tr(ctx, "e.reaction", nil))
		}
	}
	if len(d.Vote) > 0 {
		choices := mail.ParseVote(strings.Join(d.Vote, ";"))
		if choices == nil {
			return nil, out, kit.Error(http.StatusBadRequest, tr(ctx, "e.vote", map[string]any{"n": mail.MaxVote}))
		}
		if out.Headers == nil {
			out.Headers = map[string]string{}
		}
		out.Headers[mail.VoteHeader] = strings.Join(choices, "; ")
		h, t := mail.VoteLinks(tr(ctx, "vote.label"), tr(ctx, "vote.hint"), out.From.Email, out.Subject, choices)
		out.HTML += h
		out.Text += t
	}
	if out.Attachments, err = m.Files(ctx, userID, d.Attachments); err != nil {
		return nil, out, MailError(ctx, err)
	}
	// OpenPGP is for sending; drafts stay as they are.
	if strict {
		if err := m.seal(ctx, userID, &out, d.Encrypt, d.Sign); err != nil {
			return nil, out, err
		}
	}
	if d.Receipt {
		if out.Headers == nil {
			out.Headers = map[string]string{}
		}
		for k, v := range ReceiptHeaders(out.From.Email) {
			out.Headers[k] = v
		}
	}
	if d.Important {
		if out.Headers == nil {
			out.Headers = map[string]string{}
		}
		for k, v := range mail.ImportantHeaders {
			out.Headers[k] = v
		}
	}
	return p, out, nil
}

// fromIdentity is the identity a draft is from: the one chosen, which must
// be of the draft's mailbox, or the mailbox's default.
func (m *MailAccounts) fromIdentity(ctx context.Context, userID int64, d Draft) (*Identity, error) {
	if d.IdentityID != 0 {
		id, err := m.Identity(ctx, userID, d.IdentityID)
		if err != nil {
			return nil, err
		}
		if id.AccountID != d.AccountID {
			return nil, kit.Error(http.StatusBadRequest, tr(ctx, "e.identityAccount"))
		}
		return id, nil
	}
	ids, err := m.Identities(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if id.AccountID == d.AccountID && id.Default {
			return &id, nil
		}
	}
	return nil, nil
}
