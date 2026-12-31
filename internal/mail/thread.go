package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

// Threader is a Provider that finds the rest of a message's conversation in
// the account's other folders: above all, the answers in Sent.
type Threader interface {
	// Thread returns the conversation's messages, the given one included,
	// oldest first. Trash, junk and drafts are left out.
	Thread(ctx context.Context, id string) ([]Summary, error)
}

// maxThread bounds how much of an endless conversation is looked up.
const maxThread = 200

func (p *jmapProvider) Thread(ctx context.Context, id string) ([]Summary, error) {
	acc, err := p.accountID(ctx)
	if err != nil {
		return nil, err
	}
	boxes, err := p.mailboxes(ctx)
	if err != nil {
		return nil, err
	}
	res, err := p.call(ctx, nil,
		invocation{"Email/get", map[string]any{"accountId": acc, "ids": []string{id}, "properties": []string{"threadId"}}, "e"},
		invocation{"Thread/get", map[string]any{
			"accountId": acc, "#ids": map[string]any{"resultOf": "e", "name": "Email/get", "path": "/list/*/threadId"},
		}, "t"},
		invocation{"Email/get", map[string]any{
			"accountId": acc, "properties": append(append([]string{}, summaryProps...), "attachments"),
			"bodyProperties": []string{"name", "type", "disposition", "cid", "blobId"},
			"#ids":           map[string]any{"resultOf": "t", "name": "Thread/get", "path": "/list/*/emailIds"},
		}, "g"},
	)
	if err != nil {
		return nil, err
	}
	var gr struct {
		List []jmapEmail `json:"list"`
	}
	if err := json.Unmarshal(res["g"], &gr); err != nil {
		return nil, err
	}
	hidden := map[string]bool{}
	for _, b := range boxes {
		hidden[b.ID] = b.Role == RoleTrash || b.Role == RoleJunk || b.Role == RoleDrafts
	}
	out, byID := []Summary{}, map[string]*jmapEmail{}
	for i := range gr.List {
		byID[gr.List[i].ID] = &gr.List[i]
		if s := gr.List[i].summary(); s.ID == id || !hidden[s.MailboxID] {
			out = append(out, s)
		}
	}
	SortSummaries(out, SortOldest)
	out = out[max(0, len(out)-maxThread):]
	p.previews.fill(ctx, p, out, byID)
	return out, nil
}

func (p *imapProvider) Thread(ctx context.Context, id string) ([]Summary, error) {
	box, _, uid, err := decID(id)
	if err != nil {
		return nil, ErrNotFound
	}
	out := []Summary{}
	err = p.do(ctx, func(cl *imapclient.Client) error {
		out = out[:0]
		_, byRole, err := p.listBoxes(cl)
		if err != nil {
			return err
		}
		if err := p.selectBox(cl, box); err != nil {
			return err
		}
		// The conversation goes by its first message, which every answer names.
		refs := &imap.FetchItemBodySection{Specifier: imap.PartSpecifierHeader, HeaderFields: []string{"References"}, Peek: true}
		msgs, err := cl.Fetch(imap.UIDSetNum(uid), &imap.FetchOptions{UID: true, Envelope: true, BodySection: []*imap.FetchItemBodySection{refs}}).Collect()
		if err != nil {
			return err
		}
		if len(msgs) == 0 || msgs[0].Envelope == nil {
			return ErrNotFound
		}
		e := msgs[0].Envelope
		var references []string
		if b := msgs[0].BodySection; len(b) > 0 {
			if pr, _ := parse(bytes.NewReader(b[0].Bytes), false); pr != nil {
				references = msgIDs(pr.header, "References")
			}
		}
		inReplyTo := ""
		if len(e.InReplyTo) > 0 {
			inReplyTo = e.InReplyTo[0]
		}
		root := strings.Trim(threadRoot(e.MessageID, inReplyTo, references), "<> ")
		thread := threadOf(e.MessageID, inReplyTo, references)
		if root == "" {
			return nil
		}
		names := []string{box}
		for _, r := range []string{RoleInbox, RoleSent, RoleArchive} {
			if n, ok := byRole[r]; ok && !slices.Contains(names, n) {
				names = append(names, n)
			}
		}
		seen := map[string]bool{} // one copy of each, also where a folder shows all mail
		header := func(key string) imap.SearchCriteria {
			return imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: key, Value: root}}}
		}
		for _, name := range names {
			if err := p.selectBox(cl, name); err != nil {
				if name == box {
					return err
				}
				continue
			}
			found, err := cl.UIDSearch(&imap.SearchCriteria{
				NotFlag: []imap.Flag{imap.FlagDeleted},
				Or: [][2]imap.SearchCriteria{{
					header("Message-ID"),
					{Or: [][2]imap.SearchCriteria{{header("References"), header("In-Reply-To")}}},
				}},
			}, nil).Wait()
			if err != nil {
				return err
			}
			uids := found.AllUIDs()
			if len(uids) == 0 {
				continue
			}
			list, err := p.summaries(cl, name, uids[max(0, len(uids)-maxThread):])
			if err != nil {
				return err
			}
			for _, s := range list {
				if s.ThreadID != thread || s.MessageID != "" && seen[s.MessageID] {
					continue
				}
				seen[s.MessageID] = true
				out = append(out, s)
			}
		}
		return nil
	})
	SortSummaries(out, SortOldest)
	return out, err
}
