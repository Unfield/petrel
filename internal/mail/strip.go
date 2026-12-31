package mail

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/textproto"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

// ErrCantStrip is returned for a message whose files can't be taken out
// without changing the rest, such as a signed one.
var ErrCantStrip = errors.New("mail: the attachments can't be removed from this message")

// Strip takes attachments out of a raw message and leaves every other byte
// as it is. want are some of the attachments in all, the message's as the
// provider lists them. What comes out is read again: if anything else about
// the message changed, it is refused.
func Strip(raw []byte, all, want []Attachment) ([]byte, error) {
	before, err := parse(bytes.NewReader(raw), false)
	if err != nil || before.partial || len(want) == 0 {
		return nil, ErrCantStrip
	}
	// The providers number attachments each in their own way; their names,
	// in order, they have in common.
	type key struct {
		name   string
		inline bool
	}
	place := func(list []Attachment, i int) (n int) {
		for _, a := range list[:i] {
			if a.Name == list[i].Name && a.Inline == list[i].Inline {
				n++
			}
		}
		return n
	}
	count := func(list []Attachment, k key) (n int) {
		for _, a := range list {
			if (key{a.Name, a.Inline}) == k {
				n++
			}
		}
		return n
	}
	wanted := map[key][]int{}
	for i, a := range all {
		if slices.ContainsFunc(want, func(w Attachment) bool { return w.ID == a.ID }) {
			k := key{a.Name, a.Inline}
			if count(all, k) != count(before.attachments, k) {
				return nil, ErrCantStrip // which one is meant isn't certain
			}
			wanted[k] = append(wanted[k], place(all, i))
		}
	}
	var gone [][]int
	var left []Attachment
	for i, a := range before.attachments {
		if slices.Contains(wanted[key{a.Name, a.Inline}], place(before.attachments, i)) {
			gone = append(gone, before.paths[a.ID])
		} else {
			left = append(left, a)
		}
	}
	if len(gone) != len(want) {
		return nil, ErrCantStrip
	}
	out, ok := without(raw, gone)
	if !ok {
		return nil, ErrCantStrip
	}
	after, err := parse(bytes.NewReader(out), false)
	if err != nil || after.html != before.html || strings.TrimSpace(after.text) != strings.TrimSpace(before.text) ||
		!slices.EqualFunc(after.attachments, left, func(a, b Attachment) bool {
			return a.Type == b.Type && a.Size == b.Size && a.CID == b.CID && a.Inline == b.Inline
		}) {
		return nil, ErrCantStrip
	}
	return out, nil
}

// cut is a stretch of a message to leave out, and what goes in its place.
type cut struct {
	from, to int
	with     string
}

// without is a message without the parts at these paths. What to leave out
// is found first and the rest copied once: a message can have many parts
// inside each other, with a long text in the innermost.
func without(raw []byte, gone [][]int) ([]byte, bool) {
	// Where the lines are that could stand between parts.
	var dashes []int
	if bytes.HasPrefix(raw, []byte("--")) {
		dashes = append(dashes, 0)
	}
	for i := 0; ; {
		n := bytes.Index(raw[i:], []byte("\n--"))
		if n < 0 {
			break
		}
		i += n + 1
		dashes = append(dashes, i)
	}
	cuts, ok := cutsIn(raw, dashes, 0, len(raw), nil, gone)
	if !ok {
		return nil, false
	}
	out, at := make([]byte, 0, len(raw)), 0
	for _, c := range cuts {
		out = append(append(out, raw[at:c.from]...), c.with...)
		at = c.to
	}
	return append(out, raw[at:]...), true
}

// cutsIn finds what to leave out of the entity raw[from:to], the one at this
// path.
func cutsIn(raw []byte, dashes []int, from, to int, at []int, gone [][]int) ([]cut, bool) {
	typ, params, body := entityHead(raw[from:to])
	body += from
	boundary := params["boundary"]
	if !strings.HasPrefix(typ, "multipart/") || boundary == "" || typ == "multipart/signed" || typ == "multipart/encrypted" {
		// Nothing to take out in here, or nothing that can be.
		return nil, !slices.ContainsFunc(gone, func(g []int) bool { return len(g) >= len(at) && slices.Equal(g[:len(at)], at) })
	}
	// The lines between the parts: where each starts and ends.
	var lines [][2]int
	between, closed := []byte("--"+boundary), false
	first, _ := slices.BinarySearch(dashes, body)
	for _, i := range dashes[first:] {
		if i >= to || closed {
			break
		}
		rest, ok := bytes.CutPrefix(raw[i:to], between)
		if !ok {
			continue
		}
		end := to
		if n := bytes.IndexByte(rest, '\n'); n >= 0 {
			end = i + len(between) + n + 1
			rest = rest[:n]
		}
		switch string(bytes.TrimRight(rest, " \t\r")) {
		case "":
			lines = append(lines, [2]int{i, end})
		case "--":
			lines = append(lines, [2]int{i, end})
			closed = true
		}
	}
	if !closed {
		lines = append(lines, [2]int{to, to})
	}
	if len(lines) < 2 {
		return nil, false
	}
	var cuts []cut
	kept := 0
	for i := range lines[:len(lines)-1] {
		path := append(slices.Clone(at), i)
		if slices.ContainsFunc(gone, func(g []int) bool { return slices.Equal(g, path) }) {
			cuts = append(cuts, cut{from: lines[i][0], to: lines[i+1][0]})
			continue
		}
		inside, ok := cutsIn(raw, dashes, lines[i][1], lines[i+1][0], path, gone)
		if !ok {
			return nil, false
		}
		cuts = append(cuts, inside...)
		kept++
	}
	if kept == 0 { // a multipart has at least one part
		cuts[len(cuts)-1].with = "--" + boundary + "\r\nContent-Type: text/plain\r\n\r\n\r\n"
	}
	return cuts, true
}

// entityHead reads the type of an entity, and where its body starts.
func entityHead(entity []byte) (typ string, params map[string]string, body int) {
	r := bufio.NewReader(bytes.NewReader(entity))
	h, _ := textproto.NewReader(r).ReadMIMEHeader()
	body = len(entity)
	for i := 0; i < len(entity); {
		n := bytes.IndexByte(entity[i:], '\n')
		if n < 0 {
			break
		}
		if len(bytes.TrimRight(entity[i:i+n], "\r")) == 0 {
			body = i + n + 1
			break
		}
		i += n + 1
	}
	typ, params, err := mime.ParseMediaType(h.Get("Content-Type"))
	if err != nil {
		typ, params = mediaType(h.Get("Content-Type"))
	}
	return strings.ToLower(typ), params, body
}

// Copier files a changed copy of a message beside it, with its flags,
// labels and date, and returns the copy's ID.
type Copier interface {
	CopyAs(ctx context.Context, id string, raw []byte) (string, error)
}

func (p *imapProvider) CopyAs(ctx context.Context, id string, raw []byte) (string, error) {
	var now string
	err := p.do(ctx, func(cl *imapclient.Client) error {
		box, buf, _, err := p.fetchRaw(cl, id)
		if err != nil {
			return err
		}
		msgID := ""
		if buf.Envelope != nil {
			msgID = buf.Envelope.MessageID
		}
		if msgID == "" && !cl.Caps().Has(imap.CapUIDPlus) && !cl.Caps().Has(imap.CapIMAP4rev2) {
			return ErrUnsupported // no way to tell which one the copy is
		}
		flags := slices.DeleteFunc(slices.Clone(buf.Flags), func(f imap.Flag) bool {
			return strings.EqualFold(string(f), `\Recent`) || f == imap.FlagDeleted
		})
		cmd := cl.Append(box, int64(len(raw)), &imap.AppendOptions{Flags: flags, Time: buf.InternalDate})
		if _, err := cmd.Write(raw); err != nil {
			return err
		}
		if err := cmd.Close(); err != nil {
			return err
		}
		data, err := cmd.Wait()
		if err != nil {
			return err
		}
		if data != nil && data.UID != 0 {
			now = encID(box, data.UIDValidity, data.UID)
		} else if msgID != "" {
			now = p.findDraft(cl, box, msgID) // the newest with its Message-ID
		}
		if now == "" || now == id {
			now = ""
			return errors.New("mail: the server didn't say where the copy is")
		}
		return nil
	})
	return now, err
}

func (p *jmapProvider) CopyAs(ctx context.Context, id string, raw []byte) (string, error) {
	acc, err := p.accountID(ctx)
	if err != nil {
		return "", err
	}
	res, err := p.call(ctx, nil, invocation{"Email/get", map[string]any{"accountId": acc, "ids": []string{id}, "properties": []string{"mailboxIds", "keywords", "receivedAt"}}, "g"})
	if err != nil {
		return "", err
	}
	var gr struct {
		List []struct {
			MailboxIDs map[string]bool `json:"mailboxIds"`
			Keywords   map[string]bool `json:"keywords"`
			ReceivedAt time.Time       `json:"receivedAt"`
		} `json:"list"`
	}
	if err := json.Unmarshal(res["g"], &gr); err != nil {
		return "", err
	}
	if len(gr.List) == 0 {
		return "", ErrNotFound
	}
	e := gr.List[0]
	if e.Keywords == nil {
		e.Keywords = map[string]bool{}
	}
	blob, err := p.upload(ctx, File{Name: "message.eml", Type: "message/rfc822", Data: raw})
	if err != nil {
		return "", err
	}
	email := map[string]any{"blobId": blob, "mailboxIds": e.MailboxIDs, "keywords": e.Keywords}
	if !e.ReceivedAt.IsZero() {
		email["receivedAt"] = e.ReceivedAt.UTC().Format(time.RFC3339)
	}
	res, err = p.call(ctx, nil, invocation{"Email/import", map[string]any{"accountId": acc, "emails": map[string]any{"i": email}}, "i"})
	if err != nil {
		return "", err
	}
	var ir struct {
		Created    map[string]struct{ ID string } `json:"created"`
		NotCreated map[string]json.RawMessage     `json:"notCreated"`
	}
	_ = json.Unmarshal(res["i"], &ir)
	if now := ir.Created["i"].ID; now != "" && now != id {
		return now, nil
	}
	return "", fmt.Errorf("mail: JMAP couldn't file the copy: %s", ir.NotCreated["i"])
}
