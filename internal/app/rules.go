package app

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Unfield/Tern/kit"

	"petrel/internal/mail"
)

// Filters are a mailbox's rules and vacation reply, and what its server
// can do with them.
type Filters struct {
	Rules    []mail.Rule   `json:"rules"`
	Vacation mail.Vacation `json:"vacation"`
	// Supported: the server runs Sieve, so filters work.
	Supported bool `json:"supported"`
	// VacationSupported: the server can send vacation replies, with Sieve
	// or on its own.
	VacationSupported bool `json:"vacationSupported"`
	// OtherScript is another Sieve script the server runs now, which
	// saving replaces.
	OtherScript string `json:"otherScript,omitempty"`
}

const maxRules = 200

// Filters returns a mailbox's filters, asking its server what it supports.
func (m *MailAccounts) Filters(ctx context.Context, userID, accountID int64) (*Filters, error) {
	if err := m.owns(ctx, userID, accountID); err != nil {
		return nil, err
	}
	f := &Filters{Rules: []mail.Rule{}}
	var rules, vacation string
	err := m.db.QueryRowContext(ctx, `SELECT rules, vacation FROM mail_rules WHERE account_id = ? AND user_id = ?`, accountID, userID).Scan(&rules, &vacation)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if err == nil {
		_ = json.Unmarshal([]byte(rules), &f.Rules)
		_ = json.Unmarshal([]byte(vacation), &f.Vacation)
	}
	p, _, err := m.Provider(ctx, userID, accountID)
	if err != nil {
		return f, nil // the page still shows what's saved
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if sp, ok := p.(mail.SieveProvider); ok {
		if st, err := sp.SieveStatus(cctx); err == nil {
			f.Supported = true
			f.VacationSupported = contains(st.Extensions, "vacation")
			if st.Active != "" && st.Active != mail.ScriptName {
				f.OtherScript = st.Active
			}
		}
	}
	if _, ok := p.(mail.VacationProvider); ok && !f.VacationSupported {
		f.VacationSupported = jmapHas(cctx, p, "urn:ietf:params:jmap:vacationresponse")
	}
	return f, nil
}

// Away is a mailbox that answers by itself.
type Away struct {
	Account int64  `json:"account"`
	From    string `json:"from"` // a date, or ""
	Until   string `json:"until"`
}

// Away lists the user's mailboxes with their vacation reply on, from what
// Petrel saved, without asking the servers. Whether today is one of its
// days depends on where the reader is, so that's theirs to tell.
func (m *MailAccounts) Away(ctx context.Context, userID int64) ([]Away, error) {
	rows, err := m.db.QueryContext(ctx, `SELECT account_id, vacation FROM mail_rules WHERE user_id = ? ORDER BY account_id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Away{}
	for rows.Next() {
		var id int64
		var raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		var v mail.Vacation
		if json.Unmarshal([]byte(raw), &v) == nil && v.Enabled {
			out = append(out, Away{Account: id, From: v.From, Until: v.Until})
		}
	}
	return out, rows.Err()
}

// jmapHas reports whether a JMAP provider's server has a capability.
func jmapHas(ctx context.Context, p mail.Provider, capability string) bool {
	c, ok := p.(interface {
		Capabilities(context.Context) ([]string, error)
	})
	if !ok {
		return false
	}
	list, err := c.Capabilities(ctx)
	return err == nil && contains(list, capability)
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// SaveFilters checks rules and a vacation reply, has the server run them,
// and keeps them. Nothing is kept if the server refuses.
func (m *MailAccounts) SaveFilters(ctx context.Context, userID, accountID int64, rules []mail.Rule, v mail.Vacation) error {
	if err := m.owns(ctx, userID, accountID); err != nil {
		return err
	}
	if len(rules) > maxRules {
		return kit.FormError(tr(ctx, "e.tooManyRules"))
	}
	for i := range rules {
		if rules[i].ID == "" {
			b := make([]byte, 6)
			_, _ = rand.Read(b)
			rules[i].ID = hex.EncodeToString(b)
		}
		asKeywords(&rules[i])
		if why := rules[i].Valid(); why != "" {
			return kit.FormError(tr(ctx, "e.rule", map[string]any{"name": rules[i].Name}))
		}
	}
	switch v.Valid() {
	case "date", "range":
		return kit.FieldError("until", tr(ctx, "e.vacationDates"))
	case "text":
		return kit.FieldError("text", tr(ctx, "e.vacationText"))
	}
	p, acc, err := m.Provider(ctx, userID, accountID)
	if err != nil {
		return MailError(ctx, err)
	}

	// The server's own vacation reply if it has one, else Sieve's.
	native := false
	if vp, ok := p.(mail.VacationProvider); ok {
		switch err := vp.SetVacation(ctx, v); {
		case err == nil:
			native = true
		case !errors.Is(err, mail.ErrUnsupported):
			return MailError(ctx, err)
		}
	}
	o := mail.SieveOptions{NoVacation: native, Me: []string{acc.Email}}
	if ids, err := m.Identities(ctx, userID); err == nil {
		for _, id := range ids {
			if id.AccountID == accountID && id.Email != acc.Email {
				o.Me = append(o.Me, id.Email)
			}
		}
	}
	if boxes, err := m.Boxes(ctx, userID, accountID, false); err == nil {
		for _, b := range boxes {
			if b.Role == mail.RoleTrash {
				o.Trash = b.Path
			}
		}
	}
	needsSieve := v.Enabled && !native
	for _, r := range rules {
		needsSieve = needsSieve || r.Enabled
	}
	sp, ok := p.(mail.SieveProvider)
	if !ok && needsSieve {
		return kit.FormError(tr(ctx, "e.noSieve"))
	}
	if ok {
		err := sp.PutSieve(ctx, mail.Script(rules, v, o))
		var refused *mail.ErrSieve
		switch {
		case errors.As(err, &refused):
			return kit.FormError(tr(ctx, "e.sieve", map[string]any{"reason": refused.Reason}))
		case errors.Is(err, mail.ErrUnsupported) && needsSieve:
			return kit.FormError(tr(ctx, "e.noSieve"))
		case err != nil && !errors.Is(err, mail.ErrUnsupported):
			return MailError(ctx, err)
		}
	}
	rj, _ := json.Marshal(rules)
	vj, _ := json.Marshal(v)
	_, err = m.db.ExecContext(ctx, `INSERT INTO mail_rules (account_id, user_id, rules, vacation, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (account_id) DO UPDATE SET rules = excluded.rules, vacation = excluded.vacation, updated_at = excluded.updated_at`,
		accountID, userID, string(rj), string(vj), time.Now().UnixMilli())
	return err
}

// followFolder has a mailbox's rules follow a folder that got another path,
// and those inside it. A rule whose folder is gone, "" in now, is turned
// off: its server would only stumble over it. Answers how many changed.
func (m *MailAccounts) followFolder(ctx context.Context, userID, accountID int64, now map[string]string) (int, error) {
	return m.changeRules(ctx, userID, accountID, func(r *mail.Rule) bool {
		was, hit := r.Enabled, false
		for j, a := range r.Then {
			to, ok := now[a.Value]
			if !ok || (a.Type != "move" && a.Type != "copy") {
				continue
			}
			if to != "" {
				r.Then[j].Value = to
			} else if !was {
				continue
			} else {
				r.Enabled = false
			}
			hit = true
		}
		return hit
	})
}

// FixLabelRules saves the filters again whose labels were kept under names
// mail servers don't take, or not as Petrel looks for them ("Büro"): their
// servers left the label out. It runs now and then, for those a server
// couldn't be reached for; once saved there is nothing left to do.
func (m *MailAccounts) FixLabelRules(ctx context.Context) error {
	rows, err := m.db.QueryContext(ctx, `SELECT account_id, user_id, rules FROM mail_rules WHERE rules LIKE '%"label"%'`)
	if err != nil {
		return err
	}
	type box struct{ account, user int64 }
	var list []box
	for rows.Next() {
		var b box
		var raw string
		var rules []mail.Rule
		if rows.Scan(&b.account, &b.user, &raw) != nil || json.Unmarshal([]byte(raw), &rules) != nil {
			continue
		}
		for i := range rules {
			if asKeywords(&rules[i]) {
				list = append(list, b)
				break
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, b := range list {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if _, err := m.changeRules(ctx, b.user, b.account, asKeywords); err != nil {
			m.logger.Warn("mail: saving filters with their labels' keywords", "account", b.account, "err", err)
		}
	}
	return nil
}

// asKeywords has a rule name its labels as servers keep them, and tells
// whether it didn't.
func asKeywords(r *mail.Rule) bool {
	hit := false
	for i, a := range r.Then {
		if k := mail.Keyword(a.Value); a.Type == "label" && k != "" && k != a.Value {
			r.Then[i].Value, hit = k, true
		}
	}
	return hit
}

// changeRules changes a mailbox's saved rules, and has its server run them
// if one that was on changed. Answers how many changed.
func (m *MailAccounts) changeRules(ctx context.Context, userID, accountID int64, change func(*mail.Rule) bool) (int, error) {
	var raw, vac string
	err := m.db.QueryRowContext(ctx, `SELECT rules, vacation FROM mail_rules WHERE account_id = ? AND user_id = ?`, accountID, userID).Scan(&raw, &vac)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	} else if err != nil {
		return 0, err
	}
	var rules []mail.Rule
	var v mail.Vacation
	if err := json.Unmarshal([]byte(raw), &rules); err != nil {
		return 0, err
	}
	_ = json.Unmarshal([]byte(vac), &v)
	n, live := 0, false
	for i := range rules {
		was := rules[i].Enabled
		if change(&rules[i]) {
			n++
			live = live || was
		}
	}
	if n == 0 {
		return 0, nil
	}
	if live {
		// A script of someone else's stays the one that runs.
		if f, err := m.Filters(ctx, userID, accountID); err != nil {
			return n, err
		} else if f.OtherScript == "" {
			return n, m.SaveFilters(ctx, userID, accountID, rules, v)
		}
	}
	rj, _ := json.Marshal(rules)
	_, err = m.db.ExecContext(ctx, `UPDATE mail_rules SET rules = ? WHERE account_id = ? AND user_id = ?`, string(rj), accountID, userID)
	return n, err
}

// followPaths is followFolder's map for a folder that was id among boxes
// and is now another one.
func (m *MailAccounts) followPaths(ctx context.Context, userID, account int64, boxes []mail.Mailbox, id, now string) (int, error) {
	old, path := "", ""
	for _, b := range boxes {
		if b.ID == id {
			old = b.Path
		}
	}
	after, err := m.Boxes(ctx, userID, account, true)
	if err != nil {
		return 0, err
	}
	for _, b := range after {
		if b.ID == now {
			path = b.Path
		}
	}
	if old == "" || path == "" || old == path {
		return 0, nil
	}
	to := map[string]string{old: path}
	for _, b := range inside(boxes, id) {
		to[b.Path] = path + strings.TrimPrefix(b.Path, old)
	}
	return m.followFolder(ctx, userID, account, to)
}

// ApplyRule runs a rule on the messages in a mailbox's inbox now, as
// Gmail's "Also apply filter to matching conversations" and Outlook's "Run
// rules now". It can test only sender, recipients and subject; forwarding
// and copying are left out, so old mail isn't sent on or doubled. Answers
// how many messages matched.
func (m *MailAccounts) ApplyRule(ctx context.Context, userID, accountID int64, r mail.Rule) (int, error) {
	if err := m.owns(ctx, userID, accountID); err != nil {
		return 0, err
	}
	if r.Valid() != "" {
		return 0, kit.Error(http.StatusBadRequest, tr(ctx, "e.rule", map[string]any{"name": r.Name}))
	}
	if _, ok := r.MatchSummary(mail.Summary{}); !ok {
		return 0, kit.Error(http.StatusBadRequest, tr(ctx, "e.ruleApply"))
	}
	p, _, err := m.Provider(ctx, userID, accountID)
	if err != nil {
		return 0, MailError(ctx, err)
	}
	inbox, err := m.RoleBox(ctx, userID, accountID, mail.RoleInbox)
	if err != nil {
		return 0, err
	}
	const page, most = 200, 2000
	var ids []string
	for off := 0; off < most; off += page {
		res, err := p.Query(ctx, mail.Query{MailboxID: inbox, Offset: off, Limit: page})
		if err != nil {
			return 0, MailError(ctx, err)
		}
		for _, s := range res.Messages {
			if ok, _ := r.MatchSummary(s); ok {
				ids = append(ids, s.ID)
			}
		}
		if len(res.Messages) < page {
			break
		}
	}
	if len(ids) == 0 {
		return 0, nil
	}
	yes := true
	var seen, flagged *bool
	var labels []string
	var move string
	trash := false
	for _, a := range r.Then {
		switch a.Type {
		case "read":
			seen = &yes
		case "star":
			flagged = &yes
		case "label":
			labels = append(labels, mail.Keyword(a.Value))
		case "move":
			if move == "" {
				move = a.Value
			}
		case "delete":
			trash = true
		}
	}
	if seen != nil || flagged != nil {
		if err := p.SetFlags(ctx, ids, seen, flagged); err != nil {
			return 0, MailError(ctx, err)
		}
	}
	if len(labels) > 0 {
		if err := p.SetKeywords(ctx, ids, labels, nil); err != nil {
			return 0, MailError(ctx, err)
		}
	}
	switch {
	case trash:
		box, err := m.RoleBox(ctx, userID, accountID, mail.RoleTrash)
		var noTrash *kit.HTTPError
		switch {
		case errors.As(err, &noTrash):
			err = p.Destroy(ctx, ids) // no Trash folder: delete, as the actions do
		case err == nil:
			_, err = p.Move(ctx, ids, box)
			if errors.Is(err, mail.ErrUnsupported) {
				err = p.Destroy(ctx, ids) // POP3 can't move
			}
		}
		if err != nil {
			return 0, MailError(ctx, err)
		}
	case move != "":
		boxes, err := p.Mailboxes(ctx)
		if err != nil {
			return 0, MailError(ctx, err)
		}
		// The filter's path; an app that only knows the name sends that.
		to := ""
		for _, b := range boxes {
			if b.Path == move {
				to = b.ID
				break
			}
		}
		for _, b := range boxes {
			if to == "" && b.Name == move {
				to = b.ID
			}
		}
		if to == "" {
			return 0, kit.Error(http.StatusBadRequest, tr(ctx, "e.rule", map[string]any{"name": r.Name}))
		}
		if to != inbox {
			if _, err := p.Move(ctx, ids, to); err != nil {
				return 0, MailError(ctx, err)
			}
		}
	}
	return len(ids), nil
}
