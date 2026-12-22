package app

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/Unfield/Tern/kit"

	pmail "petrel/internal/mail"
)

// Template is text kept to insert while writing, with a subject for a new
// message.
type Template struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Subject string `json:"subject"`
	HTML    string `json:"html"` // sanitized
}

const (
	maxTemplates    = 200
	maxTemplateSize = 256 << 10 // room for an image or two
)

// Templates lists the user's templates by name.
func (m *MailAccounts) Templates(ctx context.Context, userID int64) ([]Template, error) {
	rows, err := m.db.QueryContext(ctx, `SELECT id, name, subject, html FROM templates WHERE user_id = ? ORDER BY name COLLATE NOCASE, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Template{}
	for rows.Next() {
		var t Template
		if err := rows.Scan(&t.ID, &t.Name, &t.Subject, &t.HTML); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// SaveTemplate keeps a template, replacing the one of the same name.
func (m *MailAccounts) SaveTemplate(ctx context.Context, userID int64, t Template) (Template, error) {
	t.Name = strings.TrimSpace(t.Name)
	t.Subject = strings.TrimSpace(t.Subject)
	if t.Name == "" || len(t.Name) > 200 || len(t.Subject) > 1000 {
		return t, kit.Error(http.StatusBadRequest, tr(ctx, "e.templateName"))
	}
	if len(t.HTML) > maxTemplateSize {
		return t, kit.Error(http.StatusRequestEntityTooLarge, tr(ctx, "e.templateSize"))
	}
	t.HTML = pmail.CleanFragment(t.HTML)
	now := time.Now().UnixMilli()
	// With its ID, a template keeps it, renamed too; another of the new
	// name gives way, as saving by name replaces it.
	if t.ID > 0 {
		if _, err := m.db.ExecContext(ctx, `DELETE FROM templates WHERE user_id = ? AND name = ? AND id != ?`, userID, t.Name, t.ID); err != nil {
			return t, err
		}
		res, err := m.db.ExecContext(ctx, `UPDATE templates SET name = ?, subject = ?, html = ?, created_at = ? WHERE user_id = ? AND id = ?`, t.Name, t.Subject, t.HTML, now, userID, t.ID)
		if err != nil {
			return t, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			return t, nil
		}
		t.ID = 0 // gone meanwhile: kept anew
	}
	res, err := m.db.ExecContext(ctx, `UPDATE templates SET subject = ?, html = ?, created_at = ? WHERE user_id = ? AND name = ?`, t.Subject, t.HTML, now, userID, t.Name)
	if err != nil {
		return t, err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		err = m.db.QueryRowContext(ctx, `SELECT id FROM templates WHERE user_id = ? AND name = ?`, userID, t.Name).Scan(&t.ID)
		return t, err
	}
	var count int
	if err := m.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM templates WHERE user_id = ?`, userID).Scan(&count); err != nil {
		return t, err
	}
	if count >= maxTemplates {
		return t, kit.Error(http.StatusConflict, tr(ctx, "e.templateCount"))
	}
	res, err = m.db.ExecContext(ctx, `INSERT INTO templates (user_id, name, subject, html, created_at) VALUES (?, ?, ?, ?, ?)`, userID, t.Name, t.Subject, t.HTML, now)
	if err != nil {
		return t, err
	}
	t.ID, err = res.LastInsertId()
	return t, err
}

// DeleteTemplate removes one of the user's templates.
func (m *MailAccounts) DeleteTemplate(ctx context.Context, userID, id int64) error {
	_, err := m.db.ExecContext(ctx, `DELETE FROM templates WHERE id = ? AND user_id = ?`, id, userID)
	return err
}
