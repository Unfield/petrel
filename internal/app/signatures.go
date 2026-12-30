package app

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/Unfield/Tern/kit"

	pmail "petrel/internal/mail"
)

// Signature is one kept by name, to pick while writing instead of the
// sending address's own.
type Signature struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	HTML string `json:"html"` // sanitized
}

const maxSignatures = 50

// Signatures lists the user's named signatures by name.
func (m *MailAccounts) Signatures(ctx context.Context, userID int64) ([]Signature, error) {
	rows, err := m.db.QueryContext(ctx, `SELECT id, name, html FROM signatures WHERE user_id = ? ORDER BY name COLLATE NOCASE, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Signature{}
	for rows.Next() {
		var s Signature
		if err := rows.Scan(&s.ID, &s.Name, &s.HTML); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// SaveSignature keeps a new signature (ID 0) or changes one.
func (m *MailAccounts) SaveSignature(ctx context.Context, userID int64, s Signature) (Signature, error) {
	s.Name = strings.TrimSpace(s.Name)
	if s.Name == "" || len(s.Name) > 200 {
		return s, kit.Error(http.StatusBadRequest, tr(ctx, "e.signatureName"))
	}
	s.HTML = pmail.CleanFragment(s.HTML)
	if len(s.HTML) > maxSignature {
		return s, kit.Error(http.StatusRequestEntityTooLarge, tr(ctx, "e.signatureLong"))
	}
	if s.ID > 0 {
		res, err := m.db.ExecContext(ctx, `UPDATE signatures SET name = ?, html = ? WHERE id = ? AND user_id = ?`, s.Name, s.HTML, s.ID, userID)
		if err != nil {
			return s, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return s, kit.Error(http.StatusNotFound, tr(ctx, "e.signatureGone"))
		}
		return s, nil
	}
	var count int
	if err := m.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM signatures WHERE user_id = ?`, userID).Scan(&count); err != nil {
		return s, err
	}
	if count >= maxSignatures {
		return s, kit.Error(http.StatusConflict, tr(ctx, "e.signatureCount"))
	}
	res, err := m.db.ExecContext(ctx, `INSERT INTO signatures (user_id, name, html, created_at) VALUES (?, ?, ?, ?)`, userID, s.Name, s.HTML, time.Now().UnixMilli())
	if err != nil {
		return s, err
	}
	s.ID, err = res.LastInsertId()
	return s, err
}

// DeleteSignature removes one of the user's named signatures.
func (m *MailAccounts) DeleteSignature(ctx context.Context, userID, id int64) error {
	_, err := m.db.ExecContext(ctx, `DELETE FROM signatures WHERE id = ? AND user_id = ?`, id, userID)
	return err
}
