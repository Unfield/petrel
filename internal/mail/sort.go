package mail

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

// The orders a list can have. SortNewest is the usual one.
const (
	SortNewest  = ""
	SortOldest  = "oldest"
	SortFrom    = "from"    // the sender's name, A to Z
	SortSubject = "subject" // A to Z, without "Re:" and the like
	SortSize    = "size"    // the largest first
)

// SortName checks an order's name: an unknown one is the usual order.
func SortName(s string) string {
	switch s {
	case SortOldest, SortFrom, SortSubject, SortSize:
		return s
	}
	return SortNewest
}

// sortKey is what a message is put in order by.
type sortKey struct {
	date time.Time
	text string
	size int64
}

func textKey(order string, from []Address, subject string) string {
	switch order {
	case SortFrom:
		if len(from) == 0 {
			return ""
		}
		name := from[0].Name
		if name == "" {
			name = from[0].Email
		}
		return strings.ToLower(strings.Trim(name, ` "'`))
	case SortSubject:
		return strings.ToLower(strings.TrimSpace(replyPrefix.ReplaceAllString(subject, "")))
	}
	return ""
}

// compare puts a before b in the order; equals go by date, the newest first.
func (a sortKey) compare(b sortKey, order string) int {
	c := 0
	switch order {
	case SortOldest:
		return a.date.Compare(b.date)
	case SortFrom, SortSubject:
		c = cmp.Compare(a.text, b.text)
	case SortSize:
		c = cmp.Compare(b.size, a.size)
	}
	if c != 0 {
		return c
	}
	return b.date.Compare(a.date)
}

// SortSummaries puts messages in the order, as when merging mailboxes.
func SortSummaries(list []Summary, order string) {
	slices.SortStableFunc(list, func(a, b Summary) int { return a.Compare(b, order) })
}

// Compare tells which of two messages comes first in the order.
func (s Summary) Compare(b Summary, order string) int {
	key := func(s Summary) sortKey {
		return sortKey{s.Date, textKey(order, s.From, s.Subject), s.Size}
	}
	return key(s).compare(key(b), order)
}

// sortMax is the most messages Petrel puts in order itself, for servers
// that can't; beyond it, they stay as they arrived in the folder.
const sortMax = 20000

// boxKeys remembers a folder's messages' keys, so only new ones are asked for.
type boxKeys struct {
	validity uint32
	envelope bool
	keys     map[imap.UID]sortKey
	froms    map[imap.UID][2]string // sender and subject keys
}

// ordered finds a selected folder's messages in the list's order. A folder's
// own order is when messages came into it: an old one archived today would
// be on the first page.
func (p *imapProvider) ordered(cl *imapclient.Client, box string, crit *imap.SearchCriteria, order string) ([]imap.UID, error) {
	// The server's own From order goes by the address, not the name.
	if cl.Caps().Has(imap.CapSort) && order != SortFrom {
		by := map[string]imapclient.SortCriterion{
			SortNewest: {Key: imapclient.SortKeyDate, Reverse: true}, SortOldest: {Key: imapclient.SortKeyDate},
			SortSubject: {Key: imapclient.SortKeySubject}, SortSize: {Key: imapclient.SortKeySize, Reverse: true},
		}[order]
		keys := []imapclient.SortCriterion{by}
		if by.Key != imapclient.SortKeyDate {
			keys = append(keys, imapclient.SortCriterion{Key: imapclient.SortKeyDate, Reverse: true})
		}
		nums, err := cl.UIDSort(&imapclient.SortOptions{SearchCriteria: crit, SortCriteria: keys}).Wait()
		if err == nil {
			uids := make([]imap.UID, len(nums))
			for i, n := range nums {
				uids[i] = imap.UID(n)
			}
			return uids, nil
		}
		select {
		case <-cl.Closed():
			return nil, err
		default: // refused: put them in order here
		}
	}
	data, err := cl.UIDSearch(crit, nil).Wait()
	if err != nil {
		return nil, err
	}
	uids := data.AllUIDs()
	slices.SortFunc(uids, func(a, b imap.UID) int { return cmp.Compare(b, a) })
	if len(uids) > sortMax {
		if order == SortOldest {
			slices.Reverse(uids)
		}
		return uids, nil
	}
	envelope := order == SortFrom || order == SortSubject
	known := p.keys[box]
	if known == nil || known.validity != p.validity[box] || envelope && !known.envelope {
		known = &boxKeys{validity: p.validity[box], envelope: envelope, keys: map[imap.UID]sortKey{}, froms: map[imap.UID][2]string{}}
		p.keys[box] = known
	}
	var missing []imap.UID
	for _, u := range uids {
		if _, ok := known.keys[u]; !ok {
			missing = append(missing, u)
		}
	}
	if len(missing) > 0 {
		msgs, err := cl.Fetch(imap.UIDSetNum(missing...), &imap.FetchOptions{UID: true, InternalDate: true, RFC822Size: true, Envelope: known.envelope}).Collect()
		if err != nil {
			return nil, err
		}
		for _, m := range msgs {
			k := sortKey{date: m.InternalDate, size: m.RFC822Size}
			if e := m.Envelope; e != nil {
				if !e.Date.IsZero() {
					k.date = e.Date
				}
				from := envAddrs(e.From)
				known.froms[m.UID] = [2]string{textKey(SortFrom, from, ""), textKey(SortSubject, nil, e.Subject)}
			}
			known.keys[m.UID] = k
		}
	}
	key := func(u imap.UID) sortKey {
		k := known.keys[u]
		switch order {
		case SortFrom:
			k.text = known.froms[u][0]
		case SortSubject:
			k.text = known.froms[u][1]
		}
		return k
	}
	slices.SortStableFunc(uids, func(a, b imap.UID) int { return key(a).compare(key(b), order) })
	return uids, nil
}
