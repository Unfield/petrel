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
//
// It reads in pieces of at most 64 KiB, so a file without line breaks
// takes no more memory than one message: a message over MaxImportMessage
// is skipped as it is read and handed on as nil (counted as failed), and
// the file goes on with the next one. raw is only valid during each: it is
// the reader's own buffer, not a copy.
func SplitMbox(r io.Reader, each func(raw []byte) error) error {
	br := bufio.NewReaderSize(r, 64<<10)
	var cur bytes.Buffer
	started, mbox, first := false, false, true
	over := false     // the message is too large; the rest of it is skipped
	atStart := true   // the next piece begins a line
	skipLine := false // the rest of this line is the "From " separator
	cr := false       // a CR held back from the end of the last piece
	write := func(b []byte) {
		if over {
			return
		}
		if cur.Len()+len(b) > MaxImportMessage {
			over = true
			cur.Reset()
			return
		}
		cur.Write(b)
	}
	flush := func() error {
		if !started {
			return nil
		}
		started = false
		if over {
			over = false
			cur.Reset()
			return each(nil) // too large: counted as failed
		}
		b := bytes.TrimRight(cur.Bytes(), "\r\n")
		if len(bytes.TrimSpace(b)) == 0 {
			cur.Reset()
			return nil
		}
		err := each(append(b, '\r', '\n'))
		cur.Reset()
		return err
	}
	for {
		piece, err := br.ReadSlice('\n')
		whole := err == nil || err == io.EOF // the piece ends its line
		if err != nil && err != io.EOF && err != bufio.ErrBufferFull {
			return err
		}
		if len(piece) > 0 {
			if atStart {
				cr = false
				if first {
					first = false
					mbox = bytes.HasPrefix(piece, []byte("From "))
					started = true
					skipLine = mbox
				} else if mbox && bytes.HasPrefix(piece, []byte("From ")) {
					if e := flush(); e != nil {
						return e
					}
					started = true
					skipLine = true
				} else if mbox && fromLine.Match(piece) {
					piece = piece[1:] // ">From " was "From " (mboxrd)
				}
			}
			if !skipLine {
				text := piece
				if whole {
					text = bytes.TrimRight(text, "\r\n")
				}
				if cr && !(whole && len(text) == 0) {
					write([]byte{'\r'})
				}
				cr = false
				if !whole && len(text) > 0 && text[len(text)-1] == '\r' {
					text, cr = text[:len(text)-1], true
				}
				write(text)
				if whole {
					write([]byte("\r\n"))
				}
			}
			if whole {
				skipLine = false
			}
		}
		atStart = whole
		if err == io.EOF {
			return flush()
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
