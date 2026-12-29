package app

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/Unfield/Tern/kit"
	"golang.org/x/text/encoding/charmap"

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
	// Others are their further addresses. Saving nil keeps the ones there
	// are, as with Birthday.
	Others []string `json:"others,omitempty"`
	// Birthday is 1990-05-12, or --05-12 without the year. Saving nil keeps
	// the one there is: older apps don't know it.
	Birthday *string `json:"birthday,omitempty"`
	// More is left out by apps that don't know it, which keeps what there is.
	More  *Details `json:"more,omitempty"`
	Saved bool     `json:"saved"`
	Uses  int      `json:"uses"`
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
		if r := []rune(g); len(r) > maxGroupName {
			g = strings.TrimSpace(string(r[:maxGroupName]))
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
	out, err := m.readContacts(ctx, `
		WHERE user_id = ? AND saved = ? AND main = '' AND (email IN (SELECT main FROM contacts WHERE user_id = ? AND main != '' AND email LIKE ?) OR email LIKE ? OR lower(name) LIKE ? OR lower(company) LIKE ? OR lower(groups) LIKE ? OR phone LIKE ? OR phones LIKE ? OR lower(title) LIKE ? OR lower(address) LIKE ?)
		ORDER BY `+order+` LIMIT ?`, userID, saved, userID, like, like, like, like, like, like, like, like, like, limit)
	if err != nil || !saved {
		return out, err
	}
	others, err := m.otherAddresses(ctx, userID)
	for i := range out {
		out[i].Others = others[out[i].Email]
	}
	return out, err
}

// SavedContact is who an address, their main one or a further one, belongs
// to in the address book; nil if nobody.
func (m *MailAccounts) SavedContact(ctx context.Context, userID int64, email string) (*Contact, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	list, err := m.readContacts(ctx, `
		WHERE user_id = ? AND saved = 1 AND main = '' AND (email = ? OR email = (SELECT main FROM contacts WHERE user_id = ? AND email = ?))
		ORDER BY email LIMIT ?`, userID, email, userID, email, 1)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// readContacts reads the contacts a query's conditions leave.
func (m *MailAccounts) readContacts(ctx context.Context, where string, args ...any) ([]Contact, error) {
	rows, err := m.db.QueryContext(ctx, `SELECT email, name, phone, company, notes, groups, birthday, phones, title, address, website, saved, uses FROM contacts`+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Contact{}
	for rows.Next() {
		var c Contact
		var gs, born, phones string
		var more Details
		if err := rows.Scan(&c.Email, &c.Name, &c.Phone, &c.Company, &c.Notes, &gs, &born, &phones, &more.Title, &more.Address, &more.Website, &c.Saved, &c.Uses); err != nil {
			return nil, err
		}
		if born != "" {
			c.Birthday = &born
		}
		if more.Phones = strings.FieldsFunc(phones, func(r rune) bool { return r == '\n' }); !more.empty() {
			c.More = &more
		}
		c.Groups = splitGroups(gs)
		out = append(out, c)
	}
	return out, rows.Err()
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		s = strings.ToValidUTF8(s[:n], "")
	}
	return s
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
		for _, o := range c.Others {
			fmt.Fprintf(w, "EMAIL;TYPE=INTERNET:%s\r\n", vcf(o))
		}
		if c.Phone != "" {
			fmt.Fprintf(w, "TEL:%s\r\n", vcf(c.Phone))
		}
		more := c.details()
		for _, p := range more.Phones {
			fmt.Fprintf(w, "TEL:%s\r\n", vcf(p))
		}
		if more.Title != "" {
			fmt.Fprintf(w, "TITLE:%s\r\n", vcf(more.Title))
		}
		if more.Address != "" { // as it was written, where the street goes
			fmt.Fprintf(w, "ADR:;;%s;;;;\r\n", vcf(more.Address))
		}
		if more.Website != "" {
			fmt.Fprintf(w, "URL:%s\r\n", vcf(more.Website))
		}
		if c.Birthday != nil {
			// Without a year 3.0 has no way to say so but Apple's, which
			// Google and Outlook read too.
			if day, ok := strings.CutPrefix(*c.Birthday, "--"); ok {
				fmt.Fprintf(w, "BDAY;X-APPLE-OMIT-YEAR=1604:1604-%s\r\n", day)
			} else {
				fmt.Fprintf(w, "BDAY:%s\r\n", *c.Birthday)
			}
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

// maxImport is how large an address book to import may be.
const maxImport = 10 << 20

// ErrNoContacts: a file to import is neither vCards nor a CSV with addresses.
var ErrNoContacts = errors.New("no contacts in this file")

// ImportContacts reads vCards (2.1 to 4.0), or the CSV Gmail and Outlook
// export, and saves each person who has an email address, returning how many.
// Someone already in the address book keeps what the file says nothing about.
func (m *MailAccounts) ImportContacts(ctx context.Context, userID int64, r io.Reader) (int, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxImport))
	if err != nil {
		return 0, err
	}
	var list []Contact
	if bytes.Contains(bytes.ToUpper(data), []byte("BEGIN:VCARD")) {
		list, err = readVCards(data)
	} else {
		list, err = readContactsCSV(data)
	}
	if err != nil {
		return 0, err
	}
	saved, err := m.Contacts(ctx, userID, true, "", 100000)
	if err != nil {
		return 0, err
	}
	// Who has which address already, by any of theirs.
	have := make(map[string]Contact, len(saved))
	owner := make(map[string]string, len(saved))
	for _, c := range saved {
		have[c.Email] = c
		for _, a := range append([]string{c.Email}, c.Others...) {
			owner[a] = c.Email
		}
	}
	done := map[string]bool{}
	for _, c := range list {
		all := cleanAddresses(append([]string{c.Email}, c.Others...))
		if len(all) == 0 {
			continue
		}
		c.Email = all[0]
		for _, a := range all {
			if owner[a] != "" {
				c.Email = owner[a]
				break
			}
		}
		// An address of yet someone else stays theirs.
		c.Others = append([]string{}, have[c.Email].Others...)
		for _, a := range all {
			if a != c.Email && (owner[a] == "" || owner[a] == c.Email) && !slices.Contains(c.Others, a) && len(c.Others) < maxOthers {
				c.Others = append(c.Others, a)
			}
		}
		if old, ok := have[c.Email]; ok {
			c.More = c.details().or(old.details())
			if c.Phone != "" && old.Phone != "" {
				c.More.Phones = append(c.More.Phones, old.Phone)
			}
			c.Name, c.Phone, c.Company, c.Notes = cmp.Or(c.Name, old.Name), cmp.Or(c.Phone, old.Phone), cmp.Or(c.Company, old.Company), cmp.Or(c.Notes, old.Notes)
			c.Groups = append(append([]string{}, old.Groups...), c.Groups...)
		}
		if err := m.SaveContact(ctx, userID, c, ""); err != nil {
			// What a contact can't be is left out; anything else would lose
			// people without a word.
			if bad := (*kit.HTTPError)(nil); errors.As(err, &bad) {
				continue
			}
			return len(done), err
		}
		have[c.Email], done[c.Email] = c, true
		for _, a := range append([]string{c.Email}, c.Others...) {
			owner[a] = c.Email
		}
	}
	return len(done), nil
}

func readVCards(data []byte) ([]Contact, error) {
	sc := bufio.NewScanner(bytes.NewReader(data))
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
	unescape := strings.NewReplacer(`\n`, "\n", `\N`, "\n", `\,`, ",", `\;`, ";", `\:`, ":", `\\`, `\`)
	var out []Contact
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
			for _, g := range splitVCF(value, ',') {
				c.Groups = append(c.Groups, unescape.Replace(g))
			}
			continue
		}
		if name == "ADR" && c != nil {
			p := splitVCF(value, ';') // box; extended; street; city; region; code; country
			for i := range p {
				p[i] = strings.TrimSpace(unescape.Replace(p[i]))
			}
			p = append(p, make([]string, 7)...)
			if a := addressText(strings.Join(slices.DeleteFunc([]string{p[2], p[1], p[0]}, func(s string) bool { return s == "" }), "\n"), p[3], p[4], p[5], p[6]); c.More.Address == "" {
				c.More.Address = a
			}
			continue
		}
		value = unescape.Replace(value)
		switch name {
		case "BEGIN":
			c = &Contact{More: &Details{}}
		case "FN":
			if c != nil {
				c.Name = value
			}
		case "EMAIL":
			if c != nil && c.Email == "" {
				c.Email = value
			} else if c != nil {
				c.Others = append(c.Others, value)
			}
		case "TEL":
			if c != nil && c.Phone == "" {
				c.Phone = strings.TrimPrefix(value, "tel:")
			} else if c != nil {
				c.More.Phones = append(c.More.Phones, strings.TrimPrefix(value, "tel:"))
			}
		case "TITLE":
			if c != nil {
				c.More.Title = value
			}
		case "URL":
			if c != nil && c.More.Website == "" {
				c.More.Website = value
			}
		case "ORG":
			if c != nil {
				c.Company = strings.TrimRight(strings.ReplaceAll(value, ";", " "), " ")
			}
		case "BDAY":
			if b := Birthday(value); c != nil && b != "" {
				c.Birthday = &b
			}
		case "NOTE":
			if c != nil {
				c.Notes = value
			}
		case "END":
			if c != nil && c.Email != "" {
				out = append(out, *c)
			}
			c = nil
		}
	}
	return out, sc.Err()
}

// csvColumns are the columns of an address book's CSV, by what they hold:
// Gmail's (old and new), Outlook's in English and German. Earlier ones win.
var csvColumns = map[string][]string{
	"email":    {"e-mail 1 - value", "e-mail address", "e-mail-adresse", "email address", "email", "e-mail"},
	"email2":   {"e-mail 2 - value", "e-mail 2 address", "e-mail 2: adresse", "e-mail-adresse 2"},
	"email3":   {"e-mail 3 - value", "e-mail 3 address", "e-mail 3: adresse", "e-mail-adresse 3"},
	"name":     {"name", "display name", "anzeigename", "file as"},
	"first":    {"first name", "given name", "vorname"},
	"middle":   {"middle name", "additional name", "weitere vornamen"},
	"last":     {"last name", "family name", "nachname"},
	"phone":    {"phone 1 - value", "mobile phone", "mobiltelefon", "business phone", "telefon geschäftlich", "telefon (geschäftlich)", "home phone", "telefon privat", "telefon (privat)", "phone", "telefon", "primary phone", "phone 2 - value", "phone 3 - value", "phone 4 - value", "business phone 2", "telefon geschäftlich 2", "home phone 2", "telefon privat 2"},
	"title":    {"organization title", "organization 1 - title", "job title", "position"},
	"website":  {"website 1 - value", "web page", "webseite", "website"},
	"address":  {"address 1 - formatted", "address", "adresse"},
	"company":  {"organization name", "organization 1 - name", "company", "firma"},
	"notes":    {"notes", "notizen"},
	"birthday": {"birthday", "geburtstag"},
	"groups":   {"labels", "group membership", "categories", "kategorien", "groups", "gruppen"},
}

// csvAddresses are Outlook's columns for street, city, region, code and
// country, at work and at home, in English and German.
var csvAddresses = [][5]string{
	{"business street", "business city", "business state", "business postal code", "business country/region"},
	{"home street", "home city", "home state", "home postal code", "home country/region"},
	{"straße geschäftlich", "ort geschäftlich", "region geschäftlich", "postleitzahl geschäftlich", "land/region geschäftlich"},
	{"straße privat", "ort privat", "bundesland/kanton privat", "postleitzahl privat", "land/region privat"},
}

// readContactsCSV reads an address book as Gmail and Outlook export it.
func readContactsCSV(data []byte) ([]Contact, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(data) { // Outlook on Windows
		data, _ = charmap.Windows1252.NewDecoder().Bytes(data)
	}
	first, _, _ := bytes.Cut(data, []byte("\n"))
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord, r.LazyQuotes = -1, true
	for _, sep := range ";\t" {
		if bytes.Count(first, []byte(string(sep))) > bytes.Count(first, []byte(string(r.Comma))) {
			r.Comma = sep
		}
	}
	head, err := r.Read()
	if err != nil {
		return nil, ErrNoContacts
	}
	at := map[string]int{}
	for i, h := range head {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" {
			if _, ok := at[h]; !ok {
				at[h] = i
			}
		}
	}
	known := false
	for _, h := range csvColumns["email"] {
		if _, ok := at[h]; ok {
			known = true
		}
	}
	if !known {
		return nil, ErrNoContacts
	}
	var out []Contact
	for {
		row, err := r.Read()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, ErrNoContacts
		}
		cell := func(h string) string {
			if i, ok := at[h]; ok && i < len(row) {
				return strings.TrimSpace(row[i])
			}
			return ""
		}
		get := func(field string) string {
			for _, h := range csvColumns[field] {
				if i, ok := at[h]; ok && i < len(row) {
					// Gmail puts several values in one cell with " ::: ".
					if v := strings.TrimSpace(row[i]); v != "" {
						if field != "groups" && !strings.HasPrefix(field, "email") {
							v, _, _ = strings.Cut(v, " ::: ")
						}
						return v
					}
				}
			}
			return ""
		}
		c := Contact{Phone: get("phone"), Company: get("company"), Notes: get("notes")}
		c.More = &Details{Title: get("title"), Website: get("website"), Address: get("address")}
		for _, h := range csvColumns["phone"] {
			c.More.Phones = append(c.More.Phones, strings.Split(cell(h), " ::: ")...)
		}
		for _, a := range csvAddresses { // Outlook has a column for each part
			if c.More.Address == "" {
				c.More.Address = addressText(cell(a[0]), cell(a[1]), cell(a[2]), cell(a[3]), cell(a[4]))
			}
		}
		var addresses []string
		for _, f := range []string{"email", "email2", "email3"} {
			for _, a := range strings.Split(get(f), " ::: ") {
				if a = strings.TrimSpace(a); a != "" {
					addresses = append(addresses, a)
				}
			}
		}
		if len(addresses) > 0 {
			c.Email, c.Others = addresses[0], addresses[1:]
		}
		if b := Birthday(get("birthday")); b != "" {
			c.Birthday = &b
		}
		c.Name = cmp.Or(strings.Join(strings.Fields(get("first")+" "+get("middle")+" "+get("last")), " "), get("name"))
		for _, g := range strings.FieldsFunc(strings.ReplaceAll(get("groups"), ":::", ";"), func(r rune) bool { return r == ';' || r == ',' }) {
			// "* myContacts" is Gmail's own, for everyone.
			if g = strings.TrimSpace(g); !strings.HasPrefix(g, "*") {
				c.Groups = append(c.Groups, g)
			}
		}
		if c.Email != "" {
			out = append(out, c)
		}
	}
}

// ContactsChange is one change to several contacts: they go, or into a
// group, or out of one.
type ContactsChange struct {
	Emails []string `json:"emails" validate:"max=2000"`
	Remove bool     `json:"remove"`
	Add    string   `json:"add" validate:"max=60"`
	Drop   string   `json:"drop" validate:"max=60"`
}

// ChangeContacts makes one change to several contacts. Someone put in a
// group is a saved contact from then on.
func (m *MailAccounts) ChangeContacts(ctx context.Context, userID int64, in ContactsChange) error {
	return m.oneChange(ctx, func(tx *sql.Tx) error {
		for _, e := range in.Emails {
			e = strings.ToLower(strings.TrimSpace(e))
			if in.Remove {
				if _, err := tx.ExecContext(ctx, `DELETE FROM contacts WHERE user_id = ? AND (email = ? OR main = ?)`, userID, e, e); err != nil {
					return err
				}
				continue
			}
			var gs string
			err := tx.QueryRowContext(ctx, `SELECT groups FROM contacts WHERE user_id = ? AND email = ?`, userID, e).Scan(&gs)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			groups := withoutGroup(splitGroups(gs), in.Drop)
			if in.Add != "" {
				groups = append(groups, in.Add)
			}
			if _, err := tx.ExecContext(ctx, `UPDATE contacts SET groups = ?, saved = 1 WHERE user_id = ? AND email = ?`, joinGroups(CleanGroups(groups)), userID, e); err != nil {
				return err
			}
		}
		return nil
	})
}

func withoutGroup(groups []string, name string) []string {
	return slices.DeleteFunc(groups, func(g string) bool { return name != "" && strings.EqualFold(g, name) })
}

// RenameGroup gives a contact group another name, joining one that has it
// already. Without a name the group goes; its people stay.
func (m *MailAccounts) RenameGroup(ctx context.Context, userID int64, from, to string) error {
	list, err := m.Contacts(ctx, userID, true, "", 100000)
	if err != nil {
		return err
	}
	return m.oneChange(ctx, func(tx *sql.Tx) error {
		for _, c := range list {
			groups := withoutGroup(slices.Clone(c.Groups), from)
			if len(groups) == len(c.Groups) {
				continue
			}
			if to != "" {
				groups = append(groups, to)
			}
			if _, err := tx.ExecContext(ctx, `UPDATE contacts SET groups = ? WHERE user_id = ? AND email = ?`, joinGroups(CleanGroups(groups)), userID, c.Email); err != nil {
				return err
			}
		}
		return nil
	})
}

// oneChange runs a change to several contacts as one.
func (m *MailAccounts) oneChange(ctx context.Context, change func(*sql.Tx) error) error {
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := change(tx); err != nil {
		return err
	}
	return tx.Commit()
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
