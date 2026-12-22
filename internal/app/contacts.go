package app

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/mail"
	"sort"
	"strings"
	"time"

	"github.com/Unfield/Tern/kit"

	pmail "petrel/internal/mail"
)

// Contact is someone in the address book, saved by the user or learned
// from mail.
type Contact struct {
	Email   string   `json:"email"`
	Name    string   `json:"name"`
	Phone   string   `json:"phone"`
	Company string   `json:"company"`
	Notes   string   `json:"notes"`
	Groups  []string `json:"groups"`
	Saved   bool     `json:"saved"`
	Uses    int      `json:"uses"`
}

const (
	maxGroups    = 20 // per contact
	maxGroupName = 60
	maxGroupSize = 500 // members a group suggestion inserts
)

// CleanGroups trims group names, drops commas (they separate groups) and
// repeats, case ignored, and keeps at most maxGroups.
func CleanGroups(in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, g := range in {
		g = strings.Join(strings.Fields(strings.ReplaceAll(g, ",", " ")), " ")
		if len(g) > maxGroupName {
			g = strings.TrimSpace(g[:maxGroupName])
		}
		if g == "" || seen[strings.ToLower(g)] {
			continue
		}
		seen[strings.ToLower(g)] = true
		out = append(out, g)
		if len(out) == maxGroups {
			break
		}
	}
	return out
}

func joinGroups(g []string) string {
	if len(g) == 0 {
		return ""
	}
	return "," + strings.Join(g, ",") + ","
}

func splitGroups(s string) []string {
	out := []string{}
	for _, g := range strings.Split(strings.Trim(s, ","), ",") {
		if g != "" {
			out = append(out, g)
		}
	}
	return out
}

// Group is a contact group, with its members.
type Group struct {
	Name    string          `json:"name"`
	Members []pmail.Address `json:"members"`
}

// Groups lists the user's contact groups by name, each with its members,
// optionally only those whose name contains q.
func (m *MailAccounts) Groups(ctx context.Context, userID int64, q string) ([]Group, error) {
	rows, err := m.db.QueryContext(ctx, `SELECT email, name, groups FROM contacts WHERE user_id = ? AND saved = 1 AND groups != ''
		ORDER BY CASE WHEN name = '' THEN email ELSE lower(name) END`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	q = strings.ToLower(strings.TrimSpace(q))
	byKey := map[string]*Group{}
	for rows.Next() {
		var a pmail.Address
		var gs string
		if err := rows.Scan(&a.Email, &a.Name, &gs); err != nil {
			return nil, err
		}
		for _, g := range splitGroups(gs) {
			k := strings.ToLower(g)
			if q != "" && !strings.Contains(k, q) {
				continue
			}
			if byKey[k] == nil {
				byKey[k] = &Group{Name: g}
			}
			if len(byKey[k].Members) < maxGroupSize {
				byKey[k].Members = append(byKey[k].Members, a)
			}
		}
	}
	out := make([]Group, 0, len(byKey))
	for _, g := range byKey {
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, rows.Err()
}

// Contacts lists the user's saved contacts, or the learned ones, matching q.
func (m *MailAccounts) Contacts(ctx context.Context, userID int64, saved bool, q string, limit int) ([]Contact, error) {
	like := "%" + strings.NewReplacer("%", "", "_", "").Replace(strings.ToLower(strings.TrimSpace(q))) + "%"
	order := "uses DESC, last_used DESC"
	if saved {
		order = "CASE WHEN name = '' THEN email ELSE lower(name) END"
	}
	rows, err := m.db.QueryContext(ctx, `SELECT email, name, phone, company, notes, groups, saved, uses FROM contacts
		WHERE user_id = ? AND saved = ? AND (email LIKE ? OR lower(name) LIKE ? OR lower(company) LIKE ? OR lower(groups) LIKE ?)
		ORDER BY `+order+` LIMIT ?`, userID, saved, like, like, like, like, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Contact{}
	for rows.Next() {
		var c Contact
		var gs string
		if err := rows.Scan(&c.Email, &c.Name, &c.Phone, &c.Company, &c.Notes, &gs, &c.Saved, &c.Uses); err != nil {
			return nil, err
		}
		c.Groups = splitGroups(gs)
		out = append(out, c)
	}
	return out, rows.Err()
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		s = s[:n]
	}
	return s
}

// SaveContact saves a contact to the address book. Was is its old address
// when the address changes.
func (m *MailAccounts) SaveContact(ctx context.Context, userID int64, c Contact, was string) error {
	c.Email = strings.ToLower(strings.TrimSpace(c.Email))
	if a, err := mail.ParseAddress(c.Email); err != nil || a.Address != c.Email {
		return kit.FieldError("email", tr(ctx, "e.identityEmail"))
	}
	c.Name, c.Phone, c.Company, c.Notes = clip(c.Name, 200), clip(c.Phone, 50), clip(c.Company, 200), clip(c.Notes, 4000)
	c.Groups = CleanGroups(c.Groups)
	was = strings.ToLower(strings.TrimSpace(was))
	if was != "" && was != c.Email {
		if _, err := m.db.ExecContext(ctx, `DELETE FROM contacts WHERE user_id = ? AND email = ?`, userID, was); err != nil {
			return err
		}
	}
	_, err := m.db.ExecContext(ctx, `INSERT INTO contacts (user_id, email, name, phone, company, notes, groups, saved, uses, last_used) VALUES (?, ?, ?, ?, ?, ?, ?, 1, 0, ?)
		ON CONFLICT (user_id, email) DO UPDATE SET name = excluded.name, phone = excluded.phone, company = excluded.company, notes = excluded.notes, groups = excluded.groups, saved = 1`,
		userID, c.Email, c.Name, c.Phone, c.Company, c.Notes, joinGroups(c.Groups), time.Now().UnixMilli())
	return err
}

// IsSaved tells whether an address is in the user's address book.
func (m *MailAccounts) IsSaved(ctx context.Context, userID int64, email string) bool {
	var saved bool
	err := m.db.QueryRowContext(ctx, `SELECT saved FROM contacts WHERE user_id = ? AND email = ?`, userID, strings.ToLower(strings.TrimSpace(email))).Scan(&saved)
	return err == nil && saved
}

// AddContact saves someone met in mail to the address book; one already
// there keeps what the user wrote down.
func (m *MailAccounts) AddContact(ctx context.Context, userID int64, c Contact) error {
	if m.IsSaved(ctx, userID, c.Email) {
		return nil
	}
	return m.SaveContact(ctx, userID, c, "")
}

// DeleteContact removes someone from the address book and suggestions.
func (m *MailAccounts) DeleteContact(ctx context.Context, userID int64, email string) error {
	_, err := m.db.ExecContext(ctx, `DELETE FROM contacts WHERE user_id = ? AND email = ?`, userID, strings.ToLower(strings.TrimSpace(email)))
	return err
}

// vcf escapes a vCard value.
func vcf(s string) string {
	return strings.NewReplacer(`\`, `\\`, "\n", `\n`, ",", `\,`, ";", `\;`).Replace(s)
}

// ExportContacts writes the saved contacts as vCard 3.0.
func (m *MailAccounts) ExportContacts(ctx context.Context, userID int64, w io.Writer) error {
	list, err := m.Contacts(ctx, userID, true, "", 100000)
	if err != nil {
		return err
	}
	for _, c := range list {
		fn := c.Name
		if fn == "" {
			fn = c.Email
		}
		fmt.Fprintf(w, "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:%s\r\nN:%s;;;;\r\nEMAIL;TYPE=INTERNET:%s\r\n", vcf(fn), vcf(fn), vcf(c.Email))
		if c.Phone != "" {
			fmt.Fprintf(w, "TEL:%s\r\n", vcf(c.Phone))
		}
		if c.Company != "" {
			fmt.Fprintf(w, "ORG:%s\r\n", vcf(c.Company))
		}
		if c.Notes != "" {
			fmt.Fprintf(w, "NOTE:%s\r\n", vcf(c.Notes))
		}
		if len(c.Groups) > 0 {
			esc := make([]string, len(c.Groups))
			for i, g := range c.Groups {
				esc[i] = vcf(g)
			}
			fmt.Fprintf(w, "CATEGORIES:%s\r\n", strings.Join(esc, ","))
		}
		fmt.Fprint(w, "END:VCARD\r\n")
	}
	return nil
}

// ImportContacts reads vCards (2.1 to 4.0) and saves each that has an email
// address, returning how many.
func (m *MailAccounts) ImportContacts(ctx context.Context, userID int64, r io.Reader) (int, error) {
	sc := bufio.NewScanner(io.LimitReader(r, 10<<20))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	// Unfold: a line starting with a space continues the one before.
	var lines []string
	for sc.Scan() {
		l := strings.TrimRight(sc.Text(), "\r")
		if (strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t")) && len(lines) > 0 {
			lines[len(lines)-1] += l[1:]
			continue
		}
		lines = append(lines, l)
	}
	unescape := strings.NewReplacer(`\n`, "\n", `\N`, "\n", `\,`, ",", `\;`, ";", `\\`, `\`)
	n := 0
	var c *Contact
	for _, l := range lines {
		key, value, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		name, _, _ := strings.Cut(strings.ToUpper(key), ";")
		if i := strings.LastIndexByte(name, '.'); i >= 0 { // item1.EMAIL
			name = name[i+1:]
		}
		if name == "CATEGORIES" && c != nil {
			// Commas separate the groups; an escaped one doesn't.
			var parts []string
			cur := ""
			for i := 0; i < len(value); i++ {
				switch {
				case value[i] == '\\' && i+1 < len(value):
					cur += string(value[i : i+2])
					i++
				case value[i] == ',':
					parts = append(parts, unescape.Replace(cur))
					cur = ""
				default:
					cur += string(value[i])
				}
			}
			c.Groups = append(c.Groups, append(parts, unescape.Replace(cur))...)
			continue
		}
		value = unescape.Replace(value)
		switch name {
		case "BEGIN":
			c = &Contact{}
		case "FN":
			if c != nil {
				c.Name = value
			}
		case "EMAIL":
			if c != nil && c.Email == "" {
				c.Email = value
			}
		case "TEL":
			if c != nil && c.Phone == "" {
				c.Phone = strings.TrimPrefix(value, "tel:")
			}
		case "ORG":
			if c != nil {
				c.Company = strings.TrimRight(strings.ReplaceAll(value, ";", " "), " ")
			}
		case "NOTE":
			if c != nil {
				c.Notes = value
			}
		case "END":
			if c != nil && c.Email != "" && m.SaveContact(ctx, userID, *c, "") == nil {
				n++
			}
			c = nil
		}
	}
	return n, sc.Err()
}

// ImportAttachedContacts saves the people in a vCard attached to a
// message, as Gmail's "Add to contacts" for a .vcf: it returns how many.
func (m *MailAccounts) ImportAttachedContacts(ctx context.Context, userID int64, message, part string) (int, error) {
	account, id, ok := SplitID(message)
	if !ok {
		return 0, kit.NotFound()
	}
	p, _, err := m.Provider(ctx, userID, account)
	if err != nil {
		return 0, MailError(ctx, err)
	}
	_, body, err := p.Attachment(ctx, id, part)
	if err != nil {
		return 0, MailError(ctx, err)
	}
	defer body.Close()
	return m.ImportContacts(ctx, userID, body)
}
