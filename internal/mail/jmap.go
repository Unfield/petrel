package mail

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

// jmapProvider speaks JMAP (RFC 8620, 8621): JSON over HTTPS, many method
// calls in one request.
type jmapProvider struct {
	s    Settings
	c    Credentials
	o    Options
	http *http.Client

	mu      sync.Mutex
	session *jmapSession

	previews previews
}

type jmapSession struct {
	APIURL          string                     `json:"apiUrl"`
	DownloadURL     string                     `json:"downloadUrl"`
	UploadURL       string                     `json:"uploadUrl"`
	EventSourceURL  string                     `json:"eventSourceUrl"`
	PrimaryAccounts map[string]string          `json:"primaryAccounts"`
	Accounts        map[string]jmapAccount     `json:"accounts"`
	Capabilities    map[string]json.RawMessage `json:"capabilities"`
	Username        string                     `json:"username"`
	account         string
}

type jmapAccount struct {
	Name                string                     `json:"name"`
	IsPersonal          bool                       `json:"isPersonal"`
	IsReadOnly          bool                       `json:"isReadOnly"`
	AccountCapabilities map[string]json.RawMessage `json:"accountCapabilities"`
}

// JMAPAccount is a mail account a JMAP login reaches.
type JMAPAccount struct {
	ID string
	// Name is the account's name, the mailbox's address on keel-mail.
	Name string
}

const (
	capCore       = "urn:ietf:params:jmap:core"
	capMail       = "urn:ietf:params:jmap:mail"
	capSubmission = "urn:ietf:params:jmap:submission"
)

func newJMAP(s Settings, c Credentials, o Options) *jmapProvider {
	h := httpClient(o.AllowPrivate, 60*time.Second)
	if o.TLS != nil {
		h.Transport.(*http.Transport).TLSClientConfig = o.TLS.Clone()
	}
	if o.Transport != nil {
		h.Transport = o.Transport
	}
	return &jmapProvider{s: s, c: c, o: o, http: h}
}

func (p *jmapProvider) auth(req *http.Request) error {
	req.Header.Set("User-Agent", "Petrel")
	if p.c.OAuth != nil {
		tok, err := token(req.Context(), &p.c, p.o)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		return nil
	}
	req.SetBasicAuth(p.c.Username, p.c.Password)
	return nil
}

func (p *jmapProvider) getSession(ctx context.Context) (*jmapSession, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.session != nil {
		return p.session, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.s.JMAPURL, nil)
	if err != nil {
		return nil, err
	}
	if err := p.auth(req); err != nil {
		return nil, err
	}
	res, err := p.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
		return nil, ErrAuth
	}
	if res.StatusCode == http.StatusTooManyRequests {
		return nil, ErrThrottled
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("mail: JMAP session: %s", res.Status)
	}
	var s jmapSession
	if err := json.NewDecoder(limited(res.Body, 1<<20)).Decode(&s); err != nil {
		return nil, fmt.Errorf("mail: JMAP session: %w", err)
	}
	s.account = s.PrimaryAccounts[capMail]
	if p.s.AccountID != "" {
		if _, ok := s.Accounts[p.s.AccountID]; !ok {
			// The login no longer reaches this mailbox.
			return nil, ErrAuth
		}
		s.account = p.s.AccountID
	}
	if s.account == "" || s.APIURL == "" {
		return nil, errors.New("mail: this JMAP server offers no mail account")
	}
	// Relative URLs are resolved against the session's address. They're
	// templates ({accountId}, {blobId}…), so they're joined as text: url.URL
	// would percent-encode the braces and the placeholders would stay.
	base, _ := url.Parse(p.s.JMAPURL)
	for _, u := range []*string{&s.APIURL, &s.DownloadURL, &s.UploadURL, &s.EventSourceURL} {
		if strings.HasPrefix(*u, "/") {
			*u = base.Scheme + "://" + base.Host + *u
		}
	}
	p.session = &s
	return p.session, nil
}

// JMAPAccounts lists the mail accounts of a JMAP login, by name: every
// mailbox a keel sign-in reaches.
func JMAPAccounts(ctx context.Context, s Settings, c Credentials, o Options) ([]JMAPAccount, error) {
	s.AccountID = ""
	p := newJMAP(s, c, o)
	sess, err := p.getSession(ctx)
	if err != nil {
		return nil, err
	}
	var out []JMAPAccount
	for id, a := range sess.Accounts {
		if _, ok := a.AccountCapabilities[capMail]; ok {
			out = append(out, JMAPAccount{ID: id, Name: a.Name})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

type invocation [3]any

// call sends method calls and returns each response's arguments by call ID.
func (p *jmapProvider) call(ctx context.Context, using []string, calls ...invocation) (map[string]json.RawMessage, error) {
	s, err := p.getSession(ctx)
	if err != nil {
		return nil, err
	}
	body, _ := json.Marshal(map[string]any{"using": append([]string{capCore, capMail}, using...), "methodCalls": calls})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.APIURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if err := p.auth(req); err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := p.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized {
		return nil, ErrAuth
	}
	if res.StatusCode == http.StatusTooManyRequests {
		return nil, ErrThrottled
	}
	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(limited(res.Body, 4096))
		return nil, fmt.Errorf("mail: JMAP: %s: %s", res.Status, b)
	}
	var out struct {
		MethodResponses []struct {
			Name string
			Args json.RawMessage
			ID   string
		} `json:"-"`
		Raw [][3]json.RawMessage `json:"methodResponses"`
	}
	if err := json.NewDecoder(limited(res.Body, 64<<20)).Decode(&out); err != nil {
		return nil, err
	}
	results := map[string]json.RawMessage{}
	for _, r := range out.Raw {
		var name, id string
		_ = json.Unmarshal(r[0], &name)
		_ = json.Unmarshal(r[2], &id)
		if name == "error" {
			var e struct {
				Type        string `json:"type"`
				Description string `json:"description"`
			}
			_ = json.Unmarshal(r[1], &e)
			return nil, fmt.Errorf("mail: JMAP %s: %s %s", id, e.Type, e.Description)
		}
		results[id] = r[1]
	}
	return results, nil
}

func (p *jmapProvider) accountID(ctx context.Context) (string, error) {
	s, err := p.getSession(ctx)
	if err != nil {
		return "", err
	}
	return s.account, nil
}

type jmapMailbox struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Role         string `json:"role"`
	ParentID     string `json:"parentId"`
	TotalEmails  int    `json:"totalEmails"`
	UnreadEmails int    `json:"unreadEmails"`
	SortOrder    int    `json:"sortOrder"`
}

func (p *jmapProvider) mailboxes(ctx context.Context) ([]jmapMailbox, error) {
	acc, err := p.accountID(ctx)
	if err != nil {
		return nil, err
	}
	res, err := p.call(ctx, nil, invocation{"Mailbox/get", map[string]any{"accountId": acc}, "m"})
	if err != nil {
		return nil, err
	}
	var got struct {
		List []jmapMailbox `json:"list"`
	}
	if err := json.Unmarshal(res["m"], &got); err != nil {
		return nil, err
	}
	return got.List, nil
}

func (p *jmapProvider) Mailboxes(ctx context.Context) ([]Mailbox, error) {
	list, err := p.mailboxes(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Mailbox, 0, len(list))
	byID := map[string]jmapMailbox{}
	for _, m := range list {
		byID[m.ID] = m
	}
	path := func(m jmapMailbox) string {
		p := m.Name
		for i := 0; m.ParentID != "" && i < 20; i++ {
			m = byID[m.ParentID]
			p = m.Name + "/" + p
		}
		return p
	}
	for _, m := range list {
		role := m.Role
		if _, known := roleOrder[role]; !known {
			role = ""
		}
		name := m.Name
		if role == RoleInbox {
			name = "Inbox"
		}
		parent := m.ParentID
		if _, ok := byID[parent]; !ok {
			parent = ""
		}
		out = append(out, Mailbox{ID: m.ID, Name: name, Role: role, Total: m.TotalEmails, Unread: m.UnreadEmails, Path: path(m), Parent: parent})
	}
	sort.SliceStable(out, func(i, j int) bool {
		oi, iok := roleOrder[out[i].Role]
		oj, jok := roleOrder[out[j].Role]
		if iok != jok {
			return iok
		}
		if iok {
			return oi < oj
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

type jmapAddr struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

type jmapEmail struct {
	ID            string               `json:"id"`
	ThreadID      string               `json:"threadId"`
	MailboxIDs    map[string]bool      `json:"mailboxIds"`
	Keywords      map[string]bool      `json:"keywords"`
	From          []jmapAddr           `json:"from"`
	To            []jmapAddr           `json:"to"`
	Cc            []jmapAddr           `json:"cc"`
	Bcc           []jmapAddr           `json:"bcc"`
	ReplyTo       []jmapAddr           `json:"replyTo"`
	Subject       string               `json:"subject"`
	Preview       string               `json:"preview"`
	ReceivedAt    time.Time            `json:"receivedAt"`
	SentAt        *time.Time           `json:"sentAt"`
	HasAttachment bool                 `json:"hasAttachment"`
	Size          int64                `json:"size"`
	MessageID     []string             `json:"messageId"`
	InReplyTo     []string             `json:"inReplyTo"`
	References    []string             `json:"references"`
	TextBody      []jmapPart           `json:"textBody"`
	HTMLBody      []jmapPart           `json:"htmlBody"`
	Attachments   []jmapPart           `json:"attachments"`
	BodyValues    map[string]bodyValue `json:"bodyValues"`
	BlobID        string               `json:"blobId"`
	Unsubscribe   []string             `json:"header:List-Unsubscribe:asURLs"`
	UnsubPost     *string              `json:"header:List-Unsubscribe-Post:asText"`
	Autocrypt     *string              `json:"header:Autocrypt:asText"`
	Vote          *string              `json:"header:X-Petrel-Vote:asText"`
	AuthResults   []string             `json:"header:Authentication-Results:asText:all"`
	Headers       []field              `json:"headers"`
	ReceiptTo     *string              `json:"header:Disposition-Notification-To:asText"`
	Importance    *string              `json:"header:Importance:asText"`
	XPriority     *string              `json:"header:X-Priority:asText"`
	Priority      *string              `json:"header:Priority:asText"`
	ListUnsub     *string              `json:"header:List-Unsubscribe:asText"`
	Precedence    *string              `json:"header:Precedence:asText"`
	AutoSubmitted *string              `json:"header:Auto-Submitted:asText"`
	BodyStructure *struct {
		Type string `json:"type"`
	} `json:"bodyStructure"`
}

type jmapPart struct {
	PartID      string  `json:"partId"`
	BlobID      string  `json:"blobId"`
	Size        int64   `json:"size"`
	Name        string  `json:"name"`
	Type        string  `json:"type"`
	CID         string  `json:"cid"`
	Disposition string  `json:"disposition"`
	Headers     []field `json:"headers"`
}

type bodyValue struct {
	Value   string `json:"value"`
	Problem bool   `json:"isEncodingProblem"`
}

var summaryProps = []string{"id", "threadId", "mailboxIds", "keywords", "from", "to", "cc", "subject", "preview", "receivedAt", "sentAt", "hasAttachment", "messageId", "size",
	"header:Importance:asText", "header:X-Priority:asText", "header:Priority:asText",
	"header:List-Unsubscribe:asText", "header:Precedence:asText", "header:Auto-Submitted:asText"}

func addrs(list []jmapAddr) []Address {
	out := make([]Address, 0, len(list))
	for _, a := range list {
		if strings.ContainsAny(a.Email, ";,") {
			out = append(out, looseAddresses(a.Email)...)
			continue
		}
		out = append(out, Address{Name: decodeText(a.Name, ""), Email: a.Email})
	}
	if slices.ContainsFunc(out, func(a Address) bool { return !isAddress(a.Email) }) {
		if list := joinNames(out); len(list) > 0 {
			return list
		}
	}
	return out
}

// files lists the parts that aren't text. A photo between two pieces of text
// counts as part of the text, and isn't among the attachments.
func (e *jmapEmail) files() []jmapPart {
	var out []jmapPart
	seen := map[string]bool{}
	for _, a := range e.Attachments {
		seen[a.PartID] = true
	}
	for _, a := range slices.Concat(e.HTMLBody, e.TextBody) {
		if strings.HasPrefix(a.Type, "text/") || a.PartID == "" || seen[a.PartID] {
			continue
		}
		seen[a.PartID] = true
		out = append(out, a)
	}
	for _, a := range e.Attachments {
		if a.Type != ampType {
			out = append(out, a)
		}
	}
	return out
}

func (e *jmapEmail) summary() Summary {
	s := Summary{
		ID: e.ID, ThreadID: e.ThreadID, Subject: e.Subject, Preview: e.Preview, Date: e.ReceivedAt,
		From: addrs(e.From), To: addrs(e.To), Cc: addrs(e.Cc), HasAttachment: e.HasAttachment, Size: e.Size,
		Seen: e.Keywords["$seen"], Flagged: e.Keywords["$flagged"], Answered: e.Keywords["$answered"],
	}
	if e.SentAt != nil && !e.SentAt.IsZero() {
		s.Date = *e.SentAt
	}
	none := unnamed{}
	for _, a := range e.files() {
		if inText(a.Type, strings.TrimSpace(a.Name), a.CID, a.Disposition) || isSMIME(Attachment{Type: a.Type, Name: a.Name}) || isSMIMESignature(a.Type) || isDeliveryStatus(a.Type) || onlyHeaders(a.Type) || strings.HasPrefix(a.Type, "message/disposition-notification") || strings.HasPrefix(a.Type, "message/global-disposition-notification") || strings.HasPrefix(a.Type, ReactionType) {
			continue
		}
		name := strings.TrimSpace(a.Name)
		if name == "" {
			name = none.name(a.Type)
		}
		if len(s.Files) < 20 {
			s.Files = append(s.Files, name)
		}
	}
	s.HasAttachment = s.HasAttachment || len(s.Files) > 0
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	s.Important = importantOf(str(e.Importance), str(e.XPriority), str(e.Priority))
	s.Category = categoryOf(s.From, str(e.ListUnsub), str(e.Precedence), str(e.AutoSubmitted))
	if len(e.MessageID) > 0 {
		s.MessageID = e.MessageID[0]
	}
	for id := range e.MailboxIDs {
		s.MailboxID = id
		break
	}
	s.Keywords = []string{}
	for k, on := range e.Keywords {
		if on && strings.EqualFold(k, PinnedKeyword) {
			s.Pinned = true
		} else if on && !strings.HasPrefix(k, "$") {
			s.Keywords = append(s.Keywords, strings.ToLower(k))
		}
	}
	if len(e.MessageID) > 0 {
		s.MessageID = e.MessageID[0]
	}
	return s
}

// jmapPhrase keeps words together: a quoted phrase matches as one (RFC 8621, 4.4.1).
func jmapPhrase(s string) string {
	if strings.ContainsFunc(s, unicode.IsSpace) {
		return `"` + s + `"`
	}
	return s
}

// jmapConditions is what q looks for, but its folder, as Email/query filters.
func jmapConditions(q Query) []any {
	var conds []any
	if q.Phrases != nil {
		for _, w := range q.Phrases {
			conds = append(conds, map[string]any{"text": jmapPhrase(w)})
		}
	} else if s := strings.TrimSpace(q.Search); s != "" {
		conds = append(conds, map[string]any{"text": s})
	}
	var not []any // none of these
	for key, values := range map[string][]string{"text": q.Not.Text, "from": q.Not.From, "to": q.Not.To, "cc": q.Not.To, "subject": q.Not.Subject, "cc ": q.Not.Cc, "hasKeyword": q.Not.Labels} {
		for _, v := range values {
			key = strings.TrimSpace(key)
			if key != "hasKeyword" {
				v = jmapPhrase(v)
			}
			not = append(not, map[string]any{key: v})
		}
	}
	if len(not) > 0 {
		conds = append(conds, map[string]any{"operator": "NOT", "conditions": not})
	}
	if q.Read {
		conds = append(conds, map[string]any{"hasKeyword": "$seen"})
	}
	for _, f := range q.From {
		conds = append(conds, map[string]any{"from": f})
	}
	for _, t := range q.To {
		conds = append(conds, map[string]any{"operator": "OR", "conditions": []any{map[string]any{"to": t}, map[string]any{"cc": t}}})
	}
	for _, w := range q.Subject {
		conds = append(conds, map[string]any{"subject": w})
	}
	if !q.Before.IsZero() {
		conds = append(conds, map[string]any{"before": q.Before.UTC().Format(time.RFC3339)})
	}
	if q.Larger > 0 {
		conds = append(conds, map[string]any{"minSize": q.Larger + 1})
	}
	if q.Smaller > 0 {
		conds = append(conds, map[string]any{"maxSize": q.Smaller - 1})
	}
	if q.Unread {
		conds = append(conds, map[string]any{"notKeyword": "$seen"})
	}
	if q.Flagged {
		conds = append(conds, map[string]any{"hasKeyword": "$flagged"})
	}
	if q.HasAttachment {
		conds = append(conds, map[string]any{"hasAttachment": true})
	}
	if q.Keyword != "" {
		conds = append(conds, map[string]any{"hasKeyword": q.Keyword})
	}
	if c := jmapCategory(q.Category, q.Tabs); c != nil {
		conds = append(conds, c)
	}
	if !q.Since.IsZero() {
		conds = append(conds, map[string]any{"after": q.Since.UTC().Format(time.RFC3339)})
	}
	for _, c := range q.Cc {
		conds = append(conds, map[string]any{"cc": c})
	}
	if q.Unflagged {
		conds = append(conds, map[string]any{"notKeyword": "$flagged"})
	}
	if q.Unattached {
		conds = append(conds, map[string]any{"hasAttachment": false})
	}
	if len(q.Files) > 0 && !q.HasAttachment { // which ones is seen later
		conds = append(conds, map[string]any{"hasAttachment": true})
	}
	for _, list := range q.Any {
		alts := make([]any, len(list))
		for i, one := range list {
			one.Tabs = q.Tabs
			alts[i] = map[string]any{"operator": "AND", "conditions": jmapConditions(one)}
		}
		conds = append(conds, map[string]any{"operator": "OR", "conditions": alts})
	}
	return conds
}

// Query is one page of q's messages.
func (p *jmapProvider) Query(ctx context.Context, q Query) (Page, error) {
	if len(q.Files)+len(q.Not.Files) == 0 {
		return p.query(ctx, q)
	}
	// JMAP can't search for the names of files: look on until the page is
	// full, within reason.
	if q.Limit <= 0 {
		q.Limit = 50
	}
	want, start := q.Limit, q.Offset
	var out Page
	for q.Limit = 100; ; {
		page, err := p.query(ctx, q)
		if err != nil {
			return Page{}, err
		}
		out.Total = page.Total
		for i, s := range page.Messages {
			if !q.filesMatch(s) {
				continue
			}
			if out.Messages = append(out.Messages, s); len(out.Messages) == want {
				out.Next = q.Offset + i + 1
				return out, nil
			}
		}
		done := page.Next <= q.Offset || page.Next >= page.Total
		out.Next, q.Offset = page.Next, page.Next
		if done || q.Offset-start >= 500 {
			if out.Messages == nil {
				out.Messages = []Summary{}
			}
			return out, nil
		}
	}
}

func (p *jmapProvider) query(ctx context.Context, q Query) (Page, error) {
	acc, err := p.accountID(ctx)
	if err != nil {
		return Page{}, err
	}
	if q.Limit <= 0 {
		q.Limit = 50
	}
	var conds []any
	if q.MailboxID != "" {
		conds = append(conds, map[string]any{"inMailbox": q.MailboxID})
	} else {
		boxes, err := p.mailboxes(ctx)
		if err != nil {
			return Page{}, err
		}
		var skip []string
		for _, b := range boxes {
			if b.Role == RoleTrash || b.Role == RoleJunk {
				skip = append(skip, b.ID)
			}
		}
		if len(skip) > 0 {
			conds = append(conds, map[string]any{"inMailboxOtherThan": skip})
		}
	}
	conds = append(conds, jmapConditions(q)...)
	args := map[string]any{
		"accountId": acc, "sort": jmapSort(q.Sort),
		"position": q.Offset, "limit": q.Limit, "calculateTotal": true,
	}
	if len(conds) == 1 {
		args["filter"] = conds[0]
	} else if len(conds) > 1 {
		args["filter"] = map[string]any{"operator": "AND", "conditions": conds}
	}
	res, err := p.call(ctx, nil,
		invocation{"Email/query", args, "q"},
		invocation{"Email/get", map[string]any{
			"accountId": acc, "properties": append(append([]string{}, summaryProps...), "textBody", "htmlBody", "attachments"),
			// Only what the list's file chips need of each attachment, and
			// where it is: a preview can be inside.
			"bodyProperties": []string{"partId", "blobId", "name", "type", "disposition", "cid"},
			"#ids":           map[string]any{"resultOf": "q", "name": "Email/query", "path": "/ids"},
		}, "g"},
	)
	if err != nil {
		return Page{}, err
	}
	var qr struct {
		IDs   []string `json:"ids"`
		Total int      `json:"total"`
	}
	var gr struct {
		List []jmapEmail `json:"list"`
	}
	if err := json.Unmarshal(res["q"], &qr); err != nil {
		return Page{}, err
	}
	if err := json.Unmarshal(res["g"], &gr); err != nil {
		return Page{}, err
	}
	byID := map[string]*jmapEmail{}
	for i := range gr.List {
		byID[gr.List[i].ID] = &gr.List[i]
	}
	page := Page{Total: qr.Total, Messages: []Summary{}, Next: q.Offset + len(qr.IDs)}
	for _, id := range qr.IDs {
		if e, ok := byID[id]; ok {
			s := e.summary()
			q.Tabs.sort(&s)
			if q.MailboxID != "" {
				s.MailboxID = q.MailboxID
			}
			page.Messages = append(page.Messages, s)
		}
	}
	p.previews.fill(ctx, p, page.Messages, byID)
	return page, nil
}

// jmapSort is an order for Email/query.
func jmapSort(order string) []any {
	newest := map[string]any{"property": "receivedAt", "isAscending": false}
	switch order {
	case SortOldest:
		return []any{map[string]any{"property": "receivedAt", "isAscending": true}}
	case SortFrom, SortSubject:
		return []any{map[string]any{"property": order, "isAscending": true}, newest}
	case SortSize:
		return []any{map[string]any{"property": "size", "isAscending": false}, newest}
	}
	return []any{newest}
}

func (p *jmapProvider) getEmail(ctx context.Context, id string) (*jmapEmail, error) {
	acc, err := p.accountID(ctx)
	if err != nil {
		return nil, err
	}
	props := append(append([]string{}, summaryProps...), "bcc", "replyTo", "inReplyTo", "references", "textBody", "htmlBody", "attachments", "bodyValues", "blobId",
		"header:List-Unsubscribe:asURLs", "header:List-Unsubscribe-Post:asText", "header:Autocrypt:asText", "header:X-Petrel-Vote:asText", "header:Disposition-Notification-To:asText", "header:Authentication-Results:asText:all", "headers", "bodyStructure")
	res, err := p.call(ctx, nil, invocation{"Email/get", map[string]any{
		"accountId": acc, "ids": []string{id}, "properties": props,
		"bodyProperties":      []string{"partId", "blobId", "size", "name", "type", "cid", "disposition", "headers"},
		"fetchTextBodyValues": true, "fetchHTMLBodyValues": true, "maxBodyValueBytes": 4 << 20,
	}, "g"})
	if err != nil {
		return nil, err
	}
	var gr struct {
		List []jmapEmail `json:"list"`
	}
	if err := json.Unmarshal(res["g"], &gr); err != nil {
		return nil, err
	}
	if len(gr.List) == 0 {
		return nil, ErrNotFound
	}
	return &gr.List[0], nil
}

func (p *jmapProvider) Get(ctx context.Context, id string) (*Message, error) {
	m, err := p.packed(ctx, id)
	if err == nil {
		unpack(m, p.opener(ctx, m))
	}
	return m, err
}

// packed is a message as it came, with containers such as winmail.dat closed.
func (p *jmapProvider) packed(ctx context.Context, id string) (*Message, error) {
	e, err := p.getEmail(ctx, id)
	if err != nil {
		return nil, err
	}
	m := &Message{Summary: e.summary(), ReplyTo: addrs(e.ReplyTo), Bcc: addrs(e.Bcc), References: e.References, Attachments: []Attachment{}}
	post := ""
	if e.UnsubPost != nil {
		post = *e.UnsubPost
	}
	m.Unsubscribe = unsubscribe(e.Unsubscribe, post)
	if e.Vote != nil {
		m.Vote = ParseVote(*e.Vote)
	}
	if e.Autocrypt != nil {
		m.Autocrypt = *e.Autocrypt
	}
	if len(e.AuthResults) > 0 {
		// The first is the topmost: the one the receiving server added.
		m.Spoofed = Spoofed(e.AuthResults[0])
	}
	m.Proven = proven(e.Headers, m.From)
	if e.ReceiptTo != nil {
		m.ReceiptTo = receiptOf(*e.ReceiptTo)
	}
	if len(e.InReplyTo) > 0 {
		m.InReplyTo = e.InReplyTo[0]
	}
	// Parts fetched one by one: a message made of very many isn't waited for.
	left := maxFetches
	fetch := func() bool { left--; return left >= 0 }
	texts := map[string]string{}
	value := func(part jmapPart) string {
		s, ok := texts[part.PartID]
		if !ok {
			v := e.BodyValues[part.PartID]
			v.Problem = v.Problem && strings.Contains(v.Value, "�") && fetch()
			s = p.textOf(ctx, part, v)
			texts[part.PartID] = s
		}
		return s
	}
	var pieces []piece
	for _, part := range e.HTMLBody[:min(len(e.HTMLBody), maxParts)] {
		pieces = append(pieces, piece{value(part), part.Type == "text/html"})
	}
	m.HTML = joinHTML(pieces)
	var plain []string
	for _, part := range e.TextBody[:min(len(e.TextBody), maxParts)] {
		plain = append(plain, value(part))
	}
	m.Text = joinText(plain...)
	none := unnamed{}
	for _, a := range e.files() {
		if (a.Type == "message/disposition-notification" || a.Type == "message/global-disposition-notification") && a.Size < 16384 {
			if !fetch() {
				continue
			}
			if rc, err := p.download(ctx, a.BlobID, a.Type, "mdn.txt"); err == nil {
				b, _ := io.ReadAll(io.LimitReader(rc, 16384))
				rc.Close()
				m.ReadReceipt = displayed(b)
			}
			continue
		}
		if isDeliveryStatus(a.Type) {
			if !fetch() {
				continue
			}
			if b := p.head(ctx, a.BlobID, a.Type, maxReport); b != nil {
				m.Bounce = bounceOf(b)
			}
			continue
		}
		if m.Bounce != nil && isReturned(a.Type) && m.Bounce.Original == "" && fetch() {
			m.Bounce.Original = returnedID(p.head(ctx, a.BlobID, a.Type, maxOriginal))
		}
		if m.Bounce != nil && onlyHeaders(a.Type) {
			continue
		}
		if strings.HasPrefix(a.Type, ReactionType) && a.Size < 4096 {
			if !fetch() {
				continue
			}
			if rc, err := p.download(ctx, a.BlobID, a.Type, "reaction.json"); err == nil {
				b, _ := io.ReadAll(io.LimitReader(rc, 4096))
				rc.Close()
				m.Reaction = reactionOf(b)
			}
			continue
		}
		inline := a.Disposition == "inline" || (a.CID != "" && a.Disposition != "attachment")
		name := strings.TrimSpace(a.Name)
		if name == "" {
			if inline {
				name = unnamed{}.name(a.Type)
			} else {
				name = none.name(a.Type)
			}
		}
		m.Attachments = append(m.Attachments, Attachment{
			ID: a.BlobID, Name: name, Type: a.Type, Size: a.Size, CID: strings.Trim(a.CID, "<>"),
			Inline: inline,
		})
	}
	m.PGP = hasPGP(m)
	if bs := e.BodyStructure; bs != nil && (bs.Type == "multipart/encrypted" || bs.Type == "multipart/signed") {
		m.PGP = true
	}
	return m, nil
}

// head downloads the first bytes of a part; nil when that fails.
func (p *jmapProvider) head(ctx context.Context, blob, ct string, n int64) []byte {
	rc, err := p.download(ctx, blob, ct, "part.txt")
	if err != nil {
		return nil
	}
	defer rc.Close()
	b, _ := io.ReadAll(io.LimitReader(rc, n))
	return b
}

// textOf is the text of a part. Where the server couldn't make characters of
// it, its bytes are read here: they are often text whose charset wasn't named.
// maxFetches is how many small parts reading one message fetches.
const maxFetches = 20

func (p *jmapProvider) textOf(ctx context.Context, part jmapPart, v bodyValue) string {
	s := v.Value
	if v.Problem && strings.Contains(s, "�") && part.BlobID != "" && part.Size < 4<<20 {
		if rc, err := p.download(ctx, part.BlobID, "application/octet-stream", "text"); err == nil {
			if b, err := io.ReadAll(io.LimitReader(rc, 4<<20)); err == nil && len(b) > 0 {
				s = string(b)
			}
			rc.Close()
		}
	}
	s = decodeText(s, part.Type)
	if part.Type != "text/plain" {
		return s
	}
	for _, h := range part.Headers {
		if strings.EqualFold(h.Name, "Content-Type") {
			_, params := headerValue(h.Value)
			return flowed(s, params)
		}
	}
	return s
}

func (p *jmapProvider) Attachment(ctx context.Context, id, attID string) (Attachment, io.ReadCloser, error) {
	m, err := p.packed(ctx, id)
	if err != nil {
		return Attachment{}, nil, err
	}
	return openPart(attID, p.opener(ctx, m))
}

func (p *jmapProvider) opener(ctx context.Context, m *Message) openFunc {
	atts := slices.Clone(m.Attachments)
	return func(attID string) (Attachment, io.ReadCloser, error) {
		var att *Attachment
		for i, a := range atts {
			if a.ID == attID || ("cid:"+a.CID == attID && a.CID != "") {
				att = &atts[i]
			}
		}
		if att == nil {
			return Attachment{}, nil, ErrNotFound
		}
		body, err := p.download(ctx, att.ID, att.Type, att.Name)
		if err != nil {
			return Attachment{}, nil, err
		}
		return *att, body, nil
	}
}

// download reads a blob.
func (p *jmapProvider) download(ctx context.Context, blob, typ, name string) (io.ReadCloser, error) {
	s, err := p.getSession(ctx)
	if err != nil {
		return nil, err
	}
	u := strings.NewReplacer("{accountId}", url.PathEscape(s.account), "{blobId}", url.PathEscape(blob),
		"{type}", url.QueryEscape(typ), "{name}", url.PathEscape(name)).Replace(s.DownloadURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	if err := p.auth(req); err != nil {
		return nil, err
	}
	res, err := p.http.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("mail: downloading: %s", res.Status)
	}
	return res.Body, nil
}

func (p *jmapProvider) set(ctx context.Context, args map[string]any) error {
	acc, err := p.accountID(ctx)
	if err != nil {
		return err
	}
	args["accountId"] = acc
	res, err := p.call(ctx, nil, invocation{"Email/set", args, "s"})
	if err != nil {
		return err
	}
	var sr struct {
		NotUpdated   map[string]json.RawMessage `json:"notUpdated"`
		NotDestroyed map[string]json.RawMessage `json:"notDestroyed"`
	}
	_ = json.Unmarshal(res["s"], &sr)
	for _, m := range []map[string]json.RawMessage{sr.NotUpdated, sr.NotDestroyed} {
		for id, e := range m {
			return fmt.Errorf("mail: JMAP couldn't change %s: %s", id, e)
		}
	}
	return nil
}

func (p *jmapProvider) SetFlags(ctx context.Context, ids []string, seen, flagged *bool) error {
	update := map[string]any{}
	for _, id := range ids {
		patch := map[string]any{}
		if seen != nil {
			patch["keywords/$seen"] = boolOrNil(*seen)
		}
		if flagged != nil {
			patch["keywords/$flagged"] = boolOrNil(*flagged)
		}
		update[id] = patch
	}
	return p.set(ctx, map[string]any{"update": update})
}

func boolOrNil(b bool) any {
	if b {
		return true
	}
	return nil
}

func (p *jmapProvider) Move(ctx context.Context, ids []string, mailboxID string) (map[string]string, error) {
	update := map[string]any{}
	for _, id := range ids {
		update[id] = map[string]any{"mailboxIds": map[string]bool{mailboxID: true}}
	}
	return nil, p.set(ctx, map[string]any{"update": update}) // JMAP IDs don't change
}

func (p *jmapProvider) Destroy(ctx context.Context, ids []string) error {
	return p.set(ctx, map[string]any{"destroy": ids})
}

// roleBoxes finds the account's Drafts and Sent mailboxes.
func (p *jmapProvider) roleBoxes(ctx context.Context) (drafts, sent string, err error) {
	boxes, err := p.mailboxes(ctx)
	if err != nil {
		return "", "", err
	}
	for _, b := range boxes {
		switch b.Role {
		case RoleDrafts:
			drafts = b.ID
		case RoleSent:
			sent = b.ID
		}
	}
	if drafts == "" {
		return "", "", errors.New("mail: this account has no Drafts mailbox")
	}
	return drafts, sent, nil
}

// upload sends a file to the server's blob store and returns its ID.
func (p *jmapProvider) upload(ctx context.Context, f File) (string, error) {
	s, err := p.getSession(ctx)
	if err != nil {
		return "", err
	}
	u := strings.ReplaceAll(s.UploadURL, "{accountId}", url.PathEscape(s.account))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(f.Data))
	if err != nil {
		return "", err
	}
	if err := p.auth(req); err != nil {
		return "", err
	}
	typ := f.Type
	if typ == "" {
		typ = "application/octet-stream"
	}
	req.Header.Set("Content-Type", typ)
	res, err := p.http.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return "", fmt.Errorf("mail: uploading %s: %s", f.Name, res.Status)
	}
	var out struct {
		BlobID string `json:"blobId"`
	}
	if err := json.NewDecoder(limited(res.Body, 1<<20)).Decode(&out); err != nil {
		return "", err
	}
	return out.BlobID, nil
}

// email turns an outgoing message into a JMAP Email to create in drafts.
func (p *jmapProvider) email(ctx context.Context, m Outgoing, drafts string) (map[string]any, error) {
	jm := func(list []Address) []jmapAddr {
		out := []jmapAddr{}
		for _, a := range list {
			out = append(out, jmapAddr{Name: a.Name, Email: a.Email})
		}
		return out
	}
	text := m.Text
	if text == "" {
		text = preview("", m.HTML, 1<<20)
	}
	email := map[string]any{
		"mailboxIds": map[string]bool{drafts: true}, "keywords": map[string]bool{"$draft": true, "$seen": true},
		"from": jm([]Address{m.From}), "to": jm(m.To), "cc": jm(m.Cc), "bcc": jm(m.Bcc), "subject": m.Subject,
		"bodyValues": map[string]any{"t": map[string]string{"value": text}},
		"textBody":   []any{map[string]string{"partId": "t", "type": "text/plain"}},
	}
	if m.HTML != "" {
		email["bodyValues"].(map[string]any)["h"] = map[string]string{"value": m.HTML}
		email["htmlBody"] = []any{map[string]string{"partId": "h", "type": "text/html"}}
	}
	if m.InReplyTo != "" {
		email["inReplyTo"] = []string{strings.Trim(m.InReplyTo, "<>")}
	}
	if len(m.ReplyTo) > 0 {
		email["replyTo"] = jm(m.ReplyTo)
	}
	if len(m.References) > 0 {
		email["references"] = m.References
	}
	var atts []any
	for _, f := range m.Attachments {
		blob, err := p.upload(ctx, f)
		if err != nil {
			return nil, err
		}
		part := map[string]any{"blobId": blob, "type": f.Type, "name": f.Name, "disposition": "attachment"}
		if f.CID != "" && m.HTML != "" {
			part["disposition"], part["cid"] = "inline", f.CID
		}
		atts = append(atts, part)
	}
	if len(atts) > 0 {
		email["attachments"] = atts
	}
	return email, nil
}

func (p *jmapProvider) Send(ctx context.Context, m Outgoing) error {
	acc, err := p.accountID(ctx)
	if err != nil {
		return err
	}
	drafts, sent, err := p.roleBoxes(ctx)
	if err != nil {
		return err
	}
	res, err := p.call(ctx, []string{capSubmission}, invocation{"Identity/get", map[string]any{"accountId": acc}, "i"})
	if err != nil {
		return err
	}
	var ir struct {
		List []struct {
			ID    string `json:"id"`
			Email string `json:"email"`
		} `json:"list"`
	}
	_ = json.Unmarshal(res["i"], &ir)
	identity := ""
	for _, i := range ir.List {
		if strings.EqualFold(i.Email, m.From.Email) || identity == "" {
			identity = i.ID
		}
	}
	if identity == "" {
		return errors.New("mail: this account has no identity to send as")
	}
	onSuccess := map[string]any{"keywords/$draft": nil, "mailboxIds/" + drafts: nil}
	if sent != "" {
		onSuccess["mailboxIds/"+sent] = true
	}
	// A sealed message (PGP/MIME) can't be described as JMAP parts: it's
	// built as MIME and imported.
	create := invocation{}
	if m.Seal != nil || m.Calendar != nil {
		raw, _, err := build(m, domainOf(m.From.Email))
		if err != nil {
			return err
		}
		blob, err := p.upload(ctx, File{Name: "message.eml", Type: "message/rfc822", Data: raw})
		if err != nil {
			return err
		}
		create = invocation{"Email/import", map[string]any{"accountId": acc, "emails": map[string]any{"draft": map[string]any{
			"blobId": blob, "mailboxIds": map[string]bool{drafts: true}, "keywords": map[string]bool{"$draft": true, "$seen": true},
		}}}, "e"}
	} else {
		email, err := p.email(ctx, m, drafts)
		if err != nil {
			return err
		}
		create = invocation{"Email/set", map[string]any{"accountId": acc, "create": map[string]any{"draft": email}}, "e"}
	}
	res, err = p.call(ctx, []string{capSubmission},
		create,
		invocation{"EmailSubmission/set", map[string]any{
			"accountId":            acc,
			"create":               map[string]any{"sub": map[string]any{"identityId": identity, "emailId": "#draft"}},
			"onSuccessUpdateEmail": map[string]any{"#sub": onSuccess},
		}, "s"},
	)
	if err != nil {
		return err
	}
	for _, id := range []string{"e", "s"} {
		var sr struct {
			NotCreated map[string]json.RawMessage `json:"notCreated"`
		}
		_ = json.Unmarshal(res[id], &sr)
		for _, e := range sr.NotCreated {
			return fmt.Errorf("mail: JMAP couldn't send: %s", e)
		}
	}
	return nil
}

func (p *jmapProvider) SaveDraft(ctx context.Context, m Outgoing, replace string) (string, error) {
	acc, err := p.accountID(ctx)
	if err != nil {
		return "", err
	}
	drafts, _, err := p.roleBoxes(ctx)
	if err != nil {
		return "", err
	}
	email, err := p.email(ctx, m, drafts)
	if err != nil {
		return "", err
	}
	args := map[string]any{"accountId": acc, "create": map[string]any{"d": email}}
	if replace != "" {
		args["destroy"] = []string{replace}
	}
	res, err := p.call(ctx, nil, invocation{"Email/set", args, "s"})
	if err != nil {
		return "", err
	}
	var sr struct {
		Created    map[string]struct{ ID string } `json:"created"`
		NotCreated map[string]json.RawMessage     `json:"notCreated"`
	}
	_ = json.Unmarshal(res["s"], &sr)
	for _, e := range sr.NotCreated {
		return "", fmt.Errorf("mail: JMAP couldn't save the draft: %s", e)
	}
	return sr.Created["d"].ID, nil
}

func (p *jmapProvider) SetKeywords(ctx context.Context, ids []string, add, remove []string) error {
	update := map[string]any{}
	for _, id := range ids {
		patch := map[string]any{}
		for _, k := range add {
			patch["keywords/"+k] = true
		}
		for _, k := range remove {
			patch["keywords/"+k] = nil
		}
		update[id] = patch
	}
	return p.set(ctx, map[string]any{"update": update})
}

func (p *jmapProvider) EnsureMailbox(ctx context.Context, name string) (string, error) {
	boxes, err := p.mailboxes(ctx)
	if err != nil {
		return "", err
	}
	for _, b := range boxes {
		if strings.EqualFold(b.Name, name) {
			return b.ID, nil
		}
	}
	acc, err := p.accountID(ctx)
	if err != nil {
		return "", err
	}
	res, err := p.call(ctx, nil, invocation{"Mailbox/set", map[string]any{"accountId": acc, "create": map[string]any{"m": map[string]any{"name": name}}}, "s"})
	if err != nil {
		return "", err
	}
	var sr struct {
		Created map[string]struct{ ID string } `json:"created"`
	}
	_ = json.Unmarshal(res["s"], &sr)
	if id := sr.Created["m"].ID; id != "" {
		return id, nil
	}
	return "", fmt.Errorf("mail: JMAP couldn't create the %s mailbox", name)
}

// Watch reads the server's event stream (RFC 8620 §7.3): it sends a
// "state" event whenever anything in the account changes.
func (p *jmapProvider) Watch(ctx context.Context, changed func()) error {
	s, err := p.getSession(ctx)
	if err != nil {
		return err
	}
	if s.EventSourceURL == "" {
		return ErrUnsupported
	}
	u := strings.NewReplacer("{types}", "Email,Mailbox", "{closeafter}", "no", "{ping}", "60").Replace(s.EventSourceURL)
	stream := &http.Client{Transport: p.http.Transport} // no overall timeout: the stream stays open
	backoff := 5 * time.Second
	for ctx.Err() == nil {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return err
		}
		if err := p.auth(req); err != nil {
			return err
		}
		req.Header.Set("Accept", "text/event-stream")
		res, err := stream.Do(req)
		if err == nil && res.StatusCode == http.StatusOK {
			backoff = 5 * time.Second
			// What came until now, before this connection listened.
			changed()
			sc := bufio.NewScanner(res.Body)
			sc.Buffer(make([]byte, 64<<10), 1<<20)
			// Events end with a blank line; their fields come in any order.
			event, data := "", ""
			for sc.Scan() {
				line := sc.Text()
				switch {
				case strings.HasPrefix(line, "event:"):
					event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
				case strings.HasPrefix(line, "data:"):
					data += strings.TrimPrefix(line, "data:")
				case line == "":
					// One login can reach several accounts (keel's): only
					// changes to this provider's account count.
					if event == "state" && stateChangeFor(data, s.account) {
						changed()
					}
					event, data = "", ""
				}
			}
			res.Body.Close()
		} else if res != nil {
			res.Body.Close()
			if res.StatusCode == http.StatusUnauthorized {
				return ErrAuth
			}
			// Throttled: wait at least as long as the server asks.
			if res.StatusCode == http.StatusTooManyRequests {
				backoff = max(backoff, retryAfter(res.Header.Get("Retry-After"), time.Minute))
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 5*time.Minute)
	}
	return nil
}

// stateChangeFor says whether a StateChange (RFC 8620 7.1) touches the
// account. One that can't be read counts, to be safe.
func stateChangeFor(data, account string) bool {
	var sc struct {
		Changed map[string]json.RawMessage `json:"changed"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(data)), &sc); err != nil || sc.Changed == nil {
		return true
	}
	_, ok := sc.Changed[account]
	return ok
}

func (p *jmapProvider) State(ctx context.Context) (string, error) {
	acc, err := p.accountID(ctx)
	if err != nil {
		return "", err
	}
	res, err := p.call(ctx, nil, invocation{"Email/get", map[string]any{"accountId": acc, "ids": []string{}}, "g"})
	if err != nil {
		return "", err
	}
	var gr struct {
		State string `json:"state"`
	}
	_ = json.Unmarshal(res["g"], &gr)
	return gr.State, nil
}

func (p *jmapProvider) Close() error {
	p.http.CloseIdleConnections()
	return nil
}

// retryAfter reads a Retry-After header in seconds; def when missing or
// not a number, at most 15 minutes.
func retryAfter(h string, def time.Duration) time.Duration {
	n, err := strconv.Atoi(strings.TrimSpace(h))
	if err != nil || n <= 0 {
		return def
	}
	return min(time.Duration(n)*time.Second, 15*time.Minute)
}
