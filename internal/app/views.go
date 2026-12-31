package app

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Unfield/Tern/accounts"
	"github.com/Unfield/Tern/kit"

	"petrel/internal/mail"
)

// The browser sees one ID space across accounts: "<account>~<id>".

// GlobalID joins an account and a provider's ID.
func GlobalID(account int64, id string) string { return strconv.FormatInt(account, 10) + "~" + id }

// SplitID splits a global ID.
func SplitID(id string) (int64, string, bool) {
	a, rest, ok := strings.Cut(id, "~")
	if !ok {
		return 0, "", false
	}
	n, err := strconv.ParseInt(a, 10, 64)
	return n, rest, err == nil
}

// MailboxView is a folder, for the sidebar.
type MailboxView struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Role   string `json:"role"`
	Total  int    `json:"total"`
	Unread int    `json:"unread"`
	// Path is the full name on the server, which filters use.
	Path string `json:"path,omitempty"`
	// Parent is the folder it is in.
	Parent string `json:"parent,omitempty"`
}

// AccountView is an account and its folders. Error is set when its server
// couldn't be reached, so the others still show.
type AccountView struct {
	MailAccount
	Mailboxes []MailboxView `json:"mailboxes"`
	Error     string        `json:"error,omitempty"`
	// Quota is how full the mailbox is, if its server says.
	Quota *mail.Quota `json:"quota,omitempty"`
	// Identities are the names and addresses it sends as, default first.
	Identities []Identity `json:"identities"`
}

// SummaryView is a message in the list.
type SummaryView struct {
	mail.Summary
	ID          string `json:"id"`
	ThreadID    string `json:"threadId"`
	MailboxID   string `json:"mailboxId"`
	MailboxRole string `json:"mailboxRole"`
	AccountID   int64  `json:"accountId"`
}

// AttachmentView is an attachment and where to download it.
type AttachmentView struct {
	mail.Attachment
	URL string `json:"url"`
}

// MessageView is a whole message, cleaned to show.
type MessageView struct {
	SummaryView
	ReplyTo     []mail.Address    `json:"replyTo"`
	Bcc         []mail.Address    `json:"bcc"`
	Attachments []AttachmentView  `json:"attachments"`
	Body        mail.Body         `json:"body"`
	Unsubscribe *mail.Unsubscribe `json:"unsubscribe,omitempty"`
	PGP         *PGPView          `json:"pgp,omitempty"`
	// SMIME: "encrypted" when it is so with S/MIME, which Petrel can't open.
	SMIME string `json:"smime,omitempty"`
	// Signed is what its S/MIME signature says.
	Signed  *mail.SMIMESignature `json:"signed,omitempty"`
	Invite  *InviteView          `json:"invite,omitempty"`
	Receipt *ReceiptView         `json:"receipt,omitempty"`
	// Reaction: the message is an emoji reaction, this one.
	Reaction string `json:"reaction,omitempty"`
	// ReadReceipt: the message says the one it answers was read.
	ReadReceipt bool `json:"readReceipt,omitempty"`
	// Bounce: the message says one the user sent didn't arrive.
	Bounce *mail.Bounce `json:"bounce,omitempty"`
	// Spoofed: the receiving server's checks failed; the sender may be forged.
	Spoofed bool `json:"spoofed,omitempty"`
	// Caution: the sender looks like someone else, or is new.
	Caution *CautionView `json:"caution,omitempty"`
	// Vote: the sender asks to vote between these; Poll: the votes, on a
	// message the user sent.
	Vote []string  `json:"vote,omitempty"`
	Poll *PollView `json:"poll,omitempty"`
}

// UserID is the signed-in user's ID.
func UserID(ctx *kit.Ctx) int64 { return accounts.Current(ctx).ID }

// MailError turns mail errors into answers the user can act on.
func MailError(ctx context.Context, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrNoAccount), errors.Is(err, mail.ErrNotFound):
		return kit.NotFound()
	case errors.Is(err, mail.ErrAuth):
		return kit.Error(http.StatusBadGateway, tr(ctx, "e.auth"))
	case errors.Is(err, mail.ErrThrottled):
		return kit.Error(http.StatusServiceUnavailable, tr(ctx, "e.throttled"))
	case errors.Is(err, mail.ErrUnsupported):
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.unsupported"))
	case errors.Is(err, mail.ErrBlocked):
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.blocked"))
	case errors.Is(err, context.Canceled):
		return err
	}
	var ke *kit.HTTPError
	if errors.As(err, &ke) {
		return err
	}
	return kit.Error(http.StatusBadGateway, tr(ctx, "e.server", map[string]any{"error": err.Error()}))
}

// boxCache keeps each account's folders for a short while: queries need
// their roles, and asking the server every time would be slow.
var boxCache = struct {
	sync.Mutex
	m map[int64]boxEntry
}{m: map[int64]boxEntry{}}

type boxEntry struct {
	boxes []mail.Mailbox
	at    time.Time
}

// Boxes returns an account's folders, from the cache if fresh is false.
func (m *MailAccounts) Boxes(ctx context.Context, userID, id int64, fresh bool) ([]mail.Mailbox, error) {
	boxCache.Lock()
	e, ok := boxCache.m[id]
	boxCache.Unlock()
	if ok && !fresh && time.Since(e.at) < 30*time.Second {
		return e.boxes, nil
	}
	p, _, err := m.Provider(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	boxes, err := p.Mailboxes(ctx)
	if err != nil {
		return nil, err
	}
	for i := range boxes {
		if boxes[i].Role == "" && strings.EqualFold(boxes[i].Name, SnoozedName) {
			boxes[i].Role = "snoozed"
		}
	}
	boxCache.Lock()
	boxCache.m[id] = boxEntry{boxes: boxes, at: time.Now()}
	boxCache.Unlock()
	return boxes, nil
}

// Accounts returns every account of the user with its folders, asking the
// servers at once.
func (m *MailAccounts) Accounts(ctx context.Context, userID int64) ([]AccountView, error) {
	list, err := m.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	ids, err := m.Identities(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]AccountView, len(list))
	var wg sync.WaitGroup
	for i, a := range list {
		out[i] = AccountView{MailAccount: a, Mailboxes: []MailboxView{}, Identities: []Identity{}}
		for _, id := range ids {
			if id.AccountID == a.ID {
				out[i].Identities = append(out[i].Identities, id)
			}
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			defer cancel()
			boxes, err := m.Boxes(cctx, userID, a.ID, true)
			if err != nil {
				out[i].Error = MailError(ctx, err).Error()
				var ke *kit.HTTPError
				if errors.As(MailError(ctx, err), &ke) {
					out[i].Error = ke.Message
				}
				return
			}
			for _, b := range boxes {
				parent := ""
				if b.Parent != "" {
					parent = GlobalID(a.ID, b.Parent)
				}
				out[i].Mailboxes = append(out[i].Mailboxes, MailboxView{Parent: parent, ID: GlobalID(a.ID, b.ID), Name: b.Name, Role: b.Role, Total: b.Total, Unread: b.Unread, Path: b.Path})
			}
			out[i].Quota = m.quota(cctx, userID, a.ID)
		}()
	}
	wg.Wait()
	return out, nil
}

// RoleBox finds an account's folder with a role.
func (m *MailAccounts) RoleBox(ctx context.Context, userID, id int64, role string) (string, error) {
	boxes, err := m.Boxes(ctx, userID, id, false)
	if err != nil {
		return "", err
	}
	for _, b := range boxes {
		if b.Role == role {
			return b.ID, nil
		}
	}
	return "", kit.Error(http.StatusBadRequest, tr(ctx, "e.noFolder", map[string]any{"folder": tr(ctx, "m."+role)}))
}

func roleOfBox(boxes []mail.Mailbox, id string) string {
	for _, b := range boxes {
		if b.ID == id {
			return b.Role
		}
	}
	return ""
}

// View turns a provider's summary into the browser's.
func View(account int64, s mail.Summary, boxes []mail.Mailbox) SummaryView {
	return SummaryView{
		Summary: s, ID: GlobalID(account, s.ID), ThreadID: GlobalID(account, s.ThreadID),
		MailboxID: GlobalID(account, s.MailboxID), MailboxRole: roleOfBox(boxes, s.MailboxID), AccountID: account,
	}
}

// ListQuery is the message list's query.
type ListQuery struct {
	Account     string `query:"account"`
	Mailbox     string `query:"mailbox"`
	Search      string `query:"q"`
	Unread      bool   `query:"unread"`
	Flagged     bool   `query:"flagged"`
	Attachments bool   `query:"attachments"`
	Week        bool   `query:"week"`
	// ToMe: only mail sent to the mailbox's own address (To or Cc), as
	// Outlook's "To me" filter and Gmail's to:me.
	ToMe  bool   `query:"tome"`
	Label string `query:"label"`
	// Category is an inbox tab: primary, newsletters or notifications.
	Category string `query:"category"`
	// Sort is oldest, from, subject or size; newest first without it.
	Sort   string `query:"sort"`
	Offset int    `query:"offset"`
	Limit  int    `query:"limit"`

	// byHeaders leaves out what the user sorted by hand.
	byHeaders bool
}

// ListResult is a page of the list.
type ListResult struct {
	Messages []SummaryView `json:"messages"`
	// Pinned are the inbox's pinned messages, shown above the rest as
	// Outlook does: on the first page of the inbox, without a search. They
	// can be in Messages too.
	Pinned []SummaryView `json:"pinned,omitempty"`
	Total  int           `json:"total"`
	// Next is the offset the next page starts at.
	Next   int      `json:"next"`
	Errors []string `json:"errors"`
}

// Query runs the list's query over one account or all of them, merging
// their newest messages. Mailbox is a folder's global ID, or a role
// ("inbox", "sent", …) or "starred" to span accounts.
func (m *MailAccounts) Query(ctx context.Context, userID int64, in ListQuery) (ListResult, error) {
	if in.Limit <= 0 || in.Limit > 250 {
		in.Limit = 50
	}
	q := mail.Query{Unread: in.Unread, Flagged: in.Flagged, HasAttachment: in.Attachments, Keyword: in.Label, Limit: in.Offset + in.Limit, Sort: mail.SortName(in.Sort)}
	if in.Week {
		q.Since = time.Now().AddDate(0, 0, -7)
	}
	search := mail.ParseSearch(in.Search, time.Now())
	search.Apply(&q)
	role, one := search.Role()
	if role != "" { // in:sent
		in.Mailbox = role
	} else if !one { // in:sent OR from:ada, -in:archive, in:clients
		in.Mailbox = "all"
	}
	if c := mail.CategoryName(in.Category); c != "" {
		q.Category = c
	}
	if !in.byHeaders {
		q.Tabs = m.senderTabs(ctx, userID)
	}
	type target struct {
		account int64
		box     string
	}
	var targets []target
	if acc, box, ok := SplitID(in.Mailbox); ok {
		targets = append(targets, target{acc, box})
	} else {
		list, err := m.List(ctx, userID)
		if err != nil {
			return ListResult{}, err
		}
		for _, a := range list {
			if in.Account != "" && in.Account != "all" && in.Account != strconv.FormatInt(a.ID, 10) {
				continue
			}
			targets = append(targets, target{a.ID, ""})
		}
	}
	// One account's one folder (or its own merge, as starred): the
	// provider pages itself, so a deep page doesn't fetch all before it.
	// Labels and All Mail merge folders here and need every one's top.
	paged := len(targets) == 1 && in.Mailbox != "all" && !strings.HasPrefix(in.Mailbox, "label:")
	if paged {
		q.Offset, q.Limit = in.Offset, in.Limit
	}
	// "me" is every address the user writes from in a mailbox.
	own := map[int64][]string{}
	if low := strings.ToLower(in.Search); in.ToMe || strings.Contains(low, "me") || strings.Contains(low, "mi") {
		ids, _ := m.Identities(ctx, userID) // else the mailbox's own alone
		for _, id := range ids {
			own[id.AccountID] = append(own[id.AccountID], id.Email)
		}
	}
	res := ListResult{Messages: []SummaryView{}, Errors: []string{}}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, t := range targets {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fail := func(err error) {
				mu.Lock()
				defer mu.Unlock()
				var ke *kit.HTTPError
				if errors.As(MailError(ctx, err), &ke) {
					res.Errors = append(res.Errors, ke.Message)
				}
			}
			p, acc, err := m.Provider(ctx, userID, t.account)
			if err != nil {
				fail(err)
				return
			}
			boxes, err := m.Boxes(ctx, userID, t.account, false)
			if err != nil {
				fail(err)
				return
			}
			mine := own[t.account]
			if !slices.ContainsFunc(mine, func(e string) bool { return strings.EqualFold(e, acc.Email) }) {
				mine = append(slices.Clone(mine), acc.Email)
			}
			asked := q
			if in.ToMe {
				asked.To = append(slices.Clone(q.To), "me")
			}
			tq := asked.Me(mine...)
			switch {
			case t.box != "":
				tq.MailboxID = t.box
			case in.Mailbox == "starred":
				tq.Flagged = true
			case strings.HasPrefix(in.Mailbox, "label:"), in.Mailbox == "all":
				// Labels span the inbox, the archive and Sent, like starred;
				// "all" is every folder but Trash and Spam, as Gmail's All Mail.
				everywhere := in.Mailbox == "all"
				if !everywhere {
					tq.Keyword = mail.ServerKeyword(strings.TrimPrefix(in.Mailbox, "label:"))
				}
				ids := []string{}
				byBox := map[string]mail.Search{}
				for _, b := range boxes {
					if !one {
						if left, ok := search.InBox(b); ok {
							byBox[b.ID] = left
							ids = append(ids, b.ID)
						}
						continue
					}
					if everywhere && b.Role != mail.RoleTrash && b.Role != mail.RoleJunk ||
						b.Role == mail.RoleInbox || b.Role == mail.RoleArchive || b.Role == mail.RoleSent {
						ids = append(ids, b.ID)
					}
				}
				var all []mail.Summary
				total := 0
				for _, id := range ids {
					lq := tq
					if left, ok := byBox[id]; ok {
						lq = asked
						lq.Any = left.Alternatives()
						lq = lq.Me(mine...)
					}
					lq.MailboxID = id
					page, err := p.Query(ctx, lq)
					if err != nil {
						fail(err)
						return
					}
					all = append(all, page.Messages...)
					total += page.Total
				}
				mu.Lock()
				defer mu.Unlock()
				res.Total += total
				for _, s := range all {
					res.Messages = append(res.Messages, View(acc.ID, s, boxes))
				}
				return
			default:
				role := in.Mailbox
				if role == "" {
					role = mail.RoleInbox
				}
				id := ""
				for _, b := range boxes {
					if b.Role == role {
						id = b.ID
					}
				}
				if id == "" {
					return // this account has no such folder
				}
				tq.MailboxID = id
				if role == mail.RoleInbox && in.Offset == 0 && in.Search == "" && !in.Unread && !in.Flagged && !in.Attachments && in.Label == "" &&
					(q.Category == "" || q.Category == mail.CategoryPrimary) {
					pq := mail.Query{MailboxID: id, Keyword: mail.PinnedKeyword, Limit: 50, Tabs: q.Tabs}
					if pinned, err := p.Query(ctx, pq); err == nil {
						mu.Lock()
						for _, s := range pinned.Messages {
							res.Pinned = append(res.Pinned, View(acc.ID, s, boxes))
						}
						mu.Unlock()
					}
				}
			}
			page, err := p.Query(ctx, tq)
			if err != nil {
				fail(err)
				return
			}
			// Senders become address suggestions.
			var from []mail.Address
			for _, s := range page.Messages {
				from = append(from, s.From...)
			}
			go m.Remember(context.WithoutCancel(ctx), userID, from, 0)
			mu.Lock()
			defer mu.Unlock()
			res.Total += page.Total
			if paged {
				res.Next = page.Next
			}
			for _, s := range page.Messages {
				res.Messages = append(res.Messages, View(acc.ID, s, boxes))
			}
		}()
	}
	wg.Wait()
	if !paged { // else in order already
		sort.SliceStable(res.Messages, func(i, j int) bool { return res.Messages[i].Compare(res.Messages[j].Summary, q.Sort) < 0 })
	}
	sort.SliceStable(res.Pinned, func(i, j int) bool { return res.Pinned[i].Date.After(res.Pinned[j].Date) })
	if !paged { // else the provider paged already
		if in.Offset < len(res.Messages) {
			res.Messages = res.Messages[in.Offset:]
		} else {
			res.Messages = []SummaryView{}
		}
	}
	if len(res.Messages) > in.Limit {
		res.Messages = res.Messages[:in.Limit]
	}
	res.Next = max(res.Next, in.Offset+len(res.Messages))
	return res, nil
}

// Quotas change slowly: ask each server at most every five minutes.
var quotaCache = struct {
	sync.Mutex
	m map[int64]quotaEntry
}{m: map[int64]quotaEntry{}}

type quotaEntry struct {
	q  *mail.Quota
	at time.Time
}

func (m *MailAccounts) quota(ctx context.Context, userID, id int64) *mail.Quota {
	quotaCache.Lock()
	e, ok := quotaCache.m[id]
	quotaCache.Unlock()
	if ok && time.Since(e.at) < 5*time.Minute {
		return e.q
	}
	p, _, err := m.Provider(ctx, userID, id)
	if err != nil {
		return nil
	}
	var q *mail.Quota
	if qp, ok := p.(mail.QuotaProvider); ok {
		if q, err = qp.Quota(ctx); err != nil && !errors.Is(err, mail.ErrUnsupported) {
			return e.q // a hiccup: keep showing the last answer
		}
	}
	quotaCache.Lock()
	quotaCache.m[id] = quotaEntry{q: q, at: time.Now()}
	quotaCache.Unlock()
	return q
}
