package app

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/mail"
	"slices"
	"strings"
	"time"

	"github.com/Unfield/Tern/kit"
)

// maxOthers is how many further addresses a contact may have.
const maxOthers = 20

// maxNotes is how long the notes on a contact may be, in bytes.
const maxNotes = 4000

// cleanAddresses lowers and trims addresses, each once.
func cleanAddresses(in []string) []string {
	out := []string{}
	for _, a := range in {
		if a = strings.ToLower(strings.TrimSpace(a)); a != "" && !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	return out
}

// otherAddresses gives the further addresses of the user's contacts, by the
// address each contact goes by.
func (m *MailAccounts) otherAddresses(ctx context.Context, userID int64) (map[string][]string, error) {
	rows, err := m.db.QueryContext(ctx, `SELECT main, email FROM contacts WHERE user_id = ? AND main != '' ORDER BY email`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var main, email string
		if err := rows.Scan(&main, &email); err != nil {
			return nil, err
		}
		out[main] = append(out[main], email)
	}
	return out, rows.Err()
}

// SaveContact saves a contact to the address book. Was is the address it
// went by before, when that changes.
func (m *MailAccounts) SaveContact(ctx context.Context, userID int64, c Contact, was string) error {
	return m.oneChange(ctx, func(tx *sql.Tx) error { return saveContact(ctx, tx, userID, c, was) })
}

// NewContact saves someone new; one who has the address already stays as
// they are, and the error names them.
func (m *MailAccounts) NewContact(ctx context.Context, userID int64, c Contact) error {
	return m.oneChange(ctx, func(tx *sql.Tx) error {
		email := strings.ToLower(strings.TrimSpace(c.Email))
		var name string
		err := tx.QueryRowContext(ctx, `SELECT name FROM contacts WHERE user_id = ? AND email = ? AND saved = 1 AND main = ''`, userID, email).Scan(&name)
		if err == nil {
			return kit.Error(http.StatusBadRequest, tr(ctx, "e.addressTaken", map[string]any{"x": email, "name": cmp.Or(name, email)}))
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		return saveContact(ctx, tx, userID, c, "")
	})
}

func saveContact(ctx context.Context, tx *sql.Tx, userID int64, c Contact, was string) error {
	c.Email = strings.ToLower(strings.TrimSpace(c.Email))
	was = cmp.Or(strings.ToLower(strings.TrimSpace(was)), c.Email)
	keep := c.Others == nil
	c.Others = slices.DeleteFunc(cleanAddresses(c.Others), func(a string) bool { return a == c.Email })
	for _, e := range append([]string{c.Email}, c.Others...) {
		if a, err := mail.ParseAddress(e); err != nil || a.Address != e || len(e) > 254 {
			return kit.Error(http.StatusBadRequest, tr(ctx, "e.identityEmail"))
		}
	}
	c.Name, c.Phone, c.Company, c.Notes = clip(c.Name, 200), clip(c.Phone, 50), clip(c.Company, 200), clip(c.Notes, maxNotes)
	born := ""
	if c.Birthday == nil {
		err := tx.QueryRowContext(ctx, `SELECT birthday FROM contacts WHERE user_id = ? AND email = ?`, userID, was).Scan(&born)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	} else if born = Birthday(*c.Birthday); born == "" && strings.TrimSpace(*c.Birthday) != "" {
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.birthday"))
	}

	more := c.details()
	if c.More == nil {
		var phones string
		err := tx.QueryRowContext(ctx, `SELECT phones, title, address, website FROM contacts WHERE user_id = ? AND email = ?`, userID, was).Scan(&phones, &more.Title, &more.Address, &more.Website)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		more.Phones = strings.Split(phones, "\n")
	}
	more = more.clean(c.Phone)
	if c.Phone == "" && len(more.Phones) > 0 {
		c.Phone, more.Phones = more.Phones[0], more.Phones[1:]
	}

	// The addresses they had.
	var had []string
	rows, err := tx.QueryContext(ctx, `SELECT email FROM contacts WHERE user_id = ? AND main = ?`, userID, was)
	if err != nil {
		return err
	}
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			rows.Close()
			return err
		}
		had = append(had, a)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	if keep {
		c.Others = slices.DeleteFunc(slices.Clone(had), func(a string) bool { return a == c.Email })
	}
	if len(c.Others) > maxOthers {
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.manyAddresses", map[string]any{"n": maxOthers}))
	}

	// An address belongs to one person; taking someone else's would lose
	// what is noted about them.
	for _, a := range append([]string{c.Email}, c.Others...) {
		var name, main string
		err := tx.QueryRowContext(ctx, `SELECT name, main FROM contacts WHERE user_id = ? AND email = ? AND saved = 1`, userID, a).Scan(&name, &main)
		if errors.Is(err, sql.ErrNoRows) || err == nil && (main == was || main == "" && a == was) {
			continue
		}
		if err != nil {
			return err
		}
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.addressTaken", map[string]any{"x": a, "name": cmp.Or(name, main, a)}))
	}

	// What they don't have any more is someone met in mail again, or gone.
	if was != c.Email {
		had = append(had, was)
	}
	for _, a := range had {
		if a == c.Email || slices.Contains(c.Others, a) {
			continue
		}
		if a == was { // corrected, not one of two
			if _, err := tx.ExecContext(ctx, `DELETE FROM contacts WHERE user_id = ? AND email = ?`, userID, a); err != nil {
				return err
			}
		} else if err := release(ctx, tx, userID, a); err != nil {
			return err
		}
	}
	now := time.Now().UnixMilli()
	if _, err := tx.ExecContext(ctx, `INSERT INTO contacts (user_id, email, name, phone, company, notes, groups, birthday, phones, title, address, website, saved, uses, last_used) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, 0, ?)
		ON CONFLICT (user_id, email) DO UPDATE SET name = excluded.name, phone = excluded.phone, company = excluded.company, notes = excluded.notes, groups = excluded.groups, birthday = excluded.birthday, phones = excluded.phones, title = excluded.title, address = excluded.address, website = excluded.website, saved = 1, main = ''`,
		userID, c.Email, c.Name, c.Phone, c.Company, c.Notes, joinGroups(CleanGroups(c.Groups)), born, strings.Join(more.Phones, "\n"), more.Title, more.Address, more.Website, now); err != nil {
		return err
	}
	for _, a := range c.Others {
		if _, err := tx.ExecContext(ctx, `INSERT INTO contacts (user_id, email, name, saved, main, uses, last_used) VALUES (?, ?, ?, 1, ?, 0, ?)
			ON CONFLICT (user_id, email) DO UPDATE SET name = excluded.name, saved = 1, main = excluded.main, phone = '', company = '', notes = '', groups = '', birthday = '', phones = '', title = '', address = '', website = ''`,
			userID, a, c.Name, c.Email, now); err != nil {
			return err
		}
	}
	return nil
}

// release takes an address from its contact: it stays among the people
// known from mail if there was any.
func release(ctx context.Context, tx *sql.Tx, userID int64, email string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM contacts WHERE user_id = ? AND email = ? AND uses = 0`, userID, email); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE contacts SET saved = 0, main = '' WHERE user_id = ? AND email = ?`, userID, email)
	return err
}

// DeleteContact removes someone, with all their addresses, from the address
// book and suggestions.
func (m *MailAccounts) DeleteContact(ctx context.Context, userID int64, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	_, err := m.db.ExecContext(ctx, `DELETE FROM contacts WHERE user_id = ? AND (email = ? OR main = ?)`, userID, email, email)
	return err
}

// MergeContacts makes one contact of several, going by the first address.
// What two of them say differently, the first one's stands, and the rest
// goes into the notes, so nothing is lost.
func (m *MailAccounts) MergeContacts(ctx context.Context, userID int64, emails []string) error {
	emails = cleanAddresses(emails)
	saved, err := m.Contacts(ctx, userID, true, "", 100000)
	if err != nil {
		return err
	}
	by := make(map[string]Contact, len(saved))
	for _, c := range saved {
		by[c.Email] = c
	}
	var list []Contact
	for _, e := range emails {
		if c, ok := by[e]; ok {
			list = append(list, c)
		}
	}
	if len(list) != len(emails) || len(list) < 2 {
		return kit.Error(http.StatusConflict, tr(ctx, "e.mergeGone"))
	}
	one := list[0]
	born, notes := "", []string{}
	note := func(s string) {
		if s = strings.TrimSpace(s); s != "" && !slices.Contains(notes, s) {
			notes = append(notes, s)
		}
	}
	take := func(have *string, more string, same func(a, b string) bool) {
		if *have == "" {
			*have = more
		} else if more != "" && !same(*have, more) {
			note(more)
		}
	}
	note(one.Notes)
	more := one.details()
	if one.Birthday != nil {
		born = *one.Birthday
	}
	for _, c := range list[1:] {
		take(&one.Name, c.Name, strings.EqualFold)
		theirs := c.details()
		more.Phones = append(append(slices.Clone(more.Phones), c.Phone), theirs.Phones...)
		take(&more.Title, theirs.Title, strings.EqualFold)
		take(&more.Address, theirs.Address, strings.EqualFold)
		take(&more.Website, theirs.Website, strings.EqualFold)
		take(&one.Company, c.Company, strings.EqualFold)
		if c.Birthday != nil {
			take(&born, *c.Birthday, strings.EqualFold)
		}
		note(c.Notes)
		one.Groups = append(one.Groups, c.Groups...)
		one.Others = append(append(one.Others, c.Email), c.Others...)
	}
	for i, p := range more.Phones {
		if i >= maxPhones {
			note(p)
		}
	}
	one.More = &more
	one.Notes, one.Birthday = strings.Join(notes, "\n"), &born
	if len(one.Notes) > maxNotes {
		return kit.Error(http.StatusBadRequest, tr(ctx, "e.mergeNotes"))
	}
	return m.oneChange(ctx, func(tx *sql.Tx) error {
		for _, c := range list[1:] {
			if _, err := tx.ExecContext(ctx, `UPDATE contacts SET main = ? WHERE user_id = ? AND (email = ? OR main = ?)`, one.Email, userID, c.Email, c.Email); err != nil {
				return err
			}
		}
		return saveContact(ctx, tx, userID, one, "")
	})
}
