package mail

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/mail"
	"regexp"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

// Importer puts whole messages into a mailbox, as they came: to move mail
// over from another program (IMAP APPEND, JMAP Email/import).
type Importer interface {
	Import(ctx context.Context, mailboxID string, raw []byte, seen bool, at time.Time) error
}

// MaxImportMessage is the largest message an import takes.
const MaxImportMessage = 50 << 20

var fromLine = regexp.MustCompile(`^>*From `)

// SplitMbox reads an mbox file (mboxo or mboxrd, as Thunderbird, Apple Mail
// and Gmail's Takeout write them) and hands each message to each, with CRLF
// line ends. A file without a "From " line is one message (an .eml).
func SplitMbox(r io.Reader, each func(raw []byte) error) error {
	br := bufio.NewReaderSize(r, 64<<10)
	var cur bytes.Buffer
	started, mbox, first := false, false, true
	flush := func() error {
		if !started {
			return nil
		}
		b := bytes.TrimRight(cur.Bytes(), "\r\n")
		cur.Reset()
		started = false
		if len(bytes.TrimSpace(b)) == 0 {
			return nil
		}
		if len(b) > MaxImportMessage {
			return each(nil) // too large: counted as failed
		}
		return each(append(append([]byte{}, b...), '\r', '\n'))
	}
	for {
		line, err := br.ReadBytes('\n')
		if len(line) > 0 {
			line = bytes.TrimRight(line, "\r\n")
			if first {
				first = false
				mbox = bytes.HasPrefix(line, []byte("From "))
				if mbox {
					started = true
					goto next
				}
				started = true
			}
			if mbox && bytes.HasPrefix(line, []byte("From ")) {
				if e := flush(); e != nil {
					return e
				}
				started = true
				goto next
			}
			if mbox && fromLine.Match(line) {
				line = line[1:] // ">From " was "From " (mboxrd)
			}
			if cur.Len() <= MaxImportMessage {
				cur.Write(line)
				cur.WriteString("\r\n")
			}
		}
	next:
		if err == io.EOF {
			return flush()
		}
		if err != nil {
			return err
		}
	}
}

// WriteMbox adds one message to an mbox file (mboxrd).
func WriteMbox(w io.Writer, raw []byte) error {
	sender, at := "MAILER-DAEMON", time.Now()
	if m, err := mail.ReadMessage(bytes.NewReader(raw)); err == nil {
		if a, err := mail.ParseAddress(m.Header.Get("From")); err == nil {
			sender = a.Address
		}
		if d, err := m.Header.Date(); err == nil {
			at = d
		}
	}
	bw := bufio.NewWriter(w)
	fmt.Fprintf(bw, "From %s %s\n", sender, at.UTC().Format(time.ANSIC))
	for _, line := range bytes.Split(bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n")), []byte("\n")) {
		if fromLine.Match(line) {
			bw.WriteByte('>')
		}
		bw.Write(line)
		bw.WriteByte('\n')
	}
	bw.WriteByte('\n')
	return bw.Flush()
}

// DateOf is when a raw message was written, or zero.
func DateOf(raw []byte) time.Time {
	if m, err := mail.ReadMessage(bytes.NewReader(raw)); err == nil {
		if d, err := m.Header.Date(); err == nil {
			return d
		}
	}
	return time.Time{}
}

func (p *imapProvider) Import(ctx context.Context, mailboxID string, raw []byte, seen bool, at time.Time) error {
	box, err := decBox(mailboxID)
	if err != nil {
		return ErrNotFound
	}
	var flags []imap.Flag
	if seen {
		flags = append(flags, imap.FlagSeen)
	}
	return p.do(ctx, func(cl *imapclient.Client) error {
		cmd := cl.Append(box, int64(len(raw)), &imap.AppendOptions{Flags: flags, Time: at})
		if _, err := cmd.Write(raw); err != nil {
			return err
		}
		if err := cmd.Close(); err != nil {
			return err
		}
		_, err := cmd.Wait()
		return err
	})
}

func (p *jmapProvider) Import(ctx context.Context, mailboxID string, raw []byte, seen bool, at time.Time) error {
	acc, err := p.accountID(ctx)
	if err != nil {
		return err
	}
	blob, err := p.upload(ctx, File{Name: "message.eml", Type: "message/rfc822", Data: raw})
	if err != nil {
		return err
	}
	keywords := map[string]bool{}
	if seen {
		keywords["$seen"] = true
	}
	email := map[string]any{"blobId": blob, "mailboxIds": map[string]bool{mailboxID: true}, "keywords": keywords}
	if !at.IsZero() {
		email["receivedAt"] = at.UTC().Format(time.RFC3339)
	}
	res, err := p.call(ctx, nil, invocation{"Email/import", map[string]any{"accountId": acc, "emails": map[string]any{"i": email}}, "i"})
	if err != nil {
		return err
	}
	var ir struct {
		NotCreated map[string]json.RawMessage `json:"notCreated"`
	}
	_ = json.Unmarshal(res["i"], &ir)
	for _, e := range ir.NotCreated {
		return fmt.Errorf("mail: JMAP couldn't import the message: %s", e)
	}
	return nil
}
