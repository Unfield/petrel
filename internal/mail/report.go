package mail

import (
	"context"
	"slices"
	"strings"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

// PhishingKeyword marks a message its reader takes for fraud (IANA's
// registry of IMAP and JMAP keywords).
const PhishingKeyword = "$phishing"

// reporter is a Provider with a way of its own to report a message.
type reporter interface {
	report(ctx context.Context, id, junk string) (moved map[string]string, marked bool, err error)
}

// Report marks a message as phishing and moves it to junk. marked says
// whether the server kept the mark: without it, the message only moved.
func Report(ctx context.Context, p Provider, id, junk string) (moved map[string]string, marked bool, err error) {
	if r, ok := p.(reporter); ok {
		return r.report(ctx, id, junk)
	}
	moved, err = p.Move(ctx, []string{id}, junk)
	return moved, false, err
}

// report does both in one change, so a server that acts on reports sees the
// message where it belongs.
func (p *jmapProvider) report(ctx context.Context, id, junk string) (map[string]string, bool, error) {
	patch := map[string]any{"keywords/" + PhishingKeyword: true, "mailboxIds": map[string]bool{junk: true}}
	if err := p.set(ctx, map[string]any{"update": map[string]any{id: patch}}); err == nil {
		return nil, true, nil
	}
	moved, err := p.Move(ctx, []string{id}, junk)
	return moved, false, err
}

func (p *imapProvider) report(ctx context.Context, id, junk string) (map[string]string, bool, error) {
	marked := false
	err := p.do(ctx, func(cl *imapclient.Client) error {
		for box := range p.byBox([]string{id}) {
			// Selected anew: the answer says which flags the server keeps.
			data, err := cl.Select(box, nil).Wait()
			if err != nil {
				return err
			}
			p.selected, p.validity[box] = box, data.UIDValidity
			marked = keeps(data.PermanentFlags, PhishingKeyword)
		}
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	if marked {
		marked = p.SetKeywords(ctx, []string{id}, []string{PhishingKeyword}, nil) == nil
	}
	moved, err := p.Move(ctx, []string{id}, junk)
	if err != nil && marked {
		_ = p.SetKeywords(ctx, []string{id}, nil, []string{PhishingKeyword})
	}
	return moved, marked && err == nil, err
}

// keeps says whether a mailbox with these permanent flags keeps a keyword.
// A server that names none keeps all (RFC 9051, 7.1).
func keeps(permanent []imap.Flag, keyword string) bool {
	return len(permanent) == 0 || slices.ContainsFunc(permanent, func(f imap.Flag) bool {
		return f == imap.FlagWildcard || strings.EqualFold(string(f), keyword)
	})
}
