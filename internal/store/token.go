package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// maxTokens je Benutzer. Mehr Geräte liefern in der Praxis nicht.
const maxTokens = 10

var ErrTooManyTokens = errors.New("zu viele Schlüssel")

// Token ist ein Schlüssel, mit dem eine Datenquelle Daten anliefern darf.
type Token struct {
	ID         string
	UserID     string
	Name       string
	Source     string
	CreatedAt  time.Time
	LastUsedAt *time.Time
}

const tokenColumns = `id, user_id, name, source, created_at, last_used_at`

func (t *Token) fields() []any {
	return []any{&t.ID, &t.UserID, &t.Name, &t.Source, timeScan{&t.CreatedAt}, optionalTimeScan{&t.LastUsedAt}}
}

func (s *Store) CreateToken(ctx context.Context, hash []byte, t Token) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM api_token WHERE user_id = ?`, t.UserID).Scan(&n); err != nil {
			return err
		}
		if n >= maxTokens {
			return ErrTooManyTokens
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO api_token (id, token_hash, user_id, name, source, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			t.ID, hash, t.UserID, t.Name, t.Source, stampUTC(t.CreatedAt))
		return err
	})
}

func (s *Store) Tokens(ctx context.Context, userID string) ([]Token, error) {
	return query(ctx, s.db, (*Token).fields, `SELECT `+tokenColumns+` FROM api_token WHERE user_id = ? ORDER BY created_at, id`, userID)
}

func (s *Store) DeleteToken(ctx context.Context, userID, id string) error {
	return must(s.db.ExecContext(ctx, `DELETE FROM api_token WHERE user_id = ? AND id = ?`, userID, id))
}

func (s *Store) TokenByHash(ctx context.Context, hash []byte) (Token, error) {
	var t Token
	err := s.db.QueryRowContext(ctx, `SELECT `+tokenColumns+` FROM api_token WHERE token_hash = ?`, hash).Scan(t.fields()...)
	return t, notFound(err)
}

// Deliver übernimmt eine Lieferung: merge bekommt alle Einheiten in dem Zeitraum, auch gelöschte, und nennt die Änderungen.
// Alles in einer Transaktion, damit zwei Lieferungen zugleich nichts doppelt anlegen.
func (s *Store) Deliver(ctx context.Context, t Token, from, to string, now time.Time, merge func([]Cardio) []Cardio) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		known, err := query(ctx, tx, (*Cardio).fields, `SELECT `+cardioColumns+` FROM cardio WHERE user_id = ? AND local_date BETWEEN ? AND ?
			ORDER BY local_date, coalesce(started_at, ''), created_at, id`, t.UserID, from, to)
		if err != nil {
			return err
		}
		for _, c := range merge(known) {
			if err := saveCardio(ctx, tx, t.UserID, c); err != nil {
				return err
			}
		}
		return must(tx.ExecContext(ctx, `UPDATE api_token SET last_used_at = ? WHERE id = ?`, stampUTC(now), t.ID))
	})
}
