package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/mrcdlm/gymdeck/internal/training"
)

// Cardio ist eine Ausdauereinheit. Dauer oder Strecke ist immer da, der Rest darf fehlen.
type Cardio struct {
	ID        string
	Type      training.CardioType
	Date      string
	StartedAt *time.Time
	DurationS *int
	DistanceM *int
	AvgHR     *int
	MaxHR     *int
	Note      string
	Source    string   // leer = von Hand
	SourceID  *string  // Kennung bei der Quelle, je Quelle eindeutig
	Route     []string // aufgezeichnete Strecke, siehe training.CheckRoute. Beim Speichern heißt leer: bleibt, wie sie ist
	Deleted   bool
	CreatedAt time.Time
}

func (c *Cardio) fields() []any {
	return []any{&c.ID, &c.Type, &c.Date, optionalTimeScan{&c.StartedAt}, &c.DurationS, &c.DistanceM, &c.AvgHR, &c.MaxHR, &c.Note, &c.Source, &c.SourceID, &c.Deleted, timeScan{&c.CreatedAt}, jsonScan{&c.Route}}
}

const (
	cardioColumns = `id, type, local_date, started_at, duration_s, distance_m, avg_hr, max_hr, note, source, source_id, deleted, created_at`
	cardioSelect  = `SELECT ` + cardioColumns + `, coalesce((SELECT lines FROM cardio_route WHERE cardio_id = cardio.id), '[]') FROM cardio`
)

// Cardio liefert die neuesten Einheiten ohne gelöschte.
func (s *Store) Cardio(ctx context.Context, userID string, limit, offset int) ([]Cardio, error) {
	return query(ctx, s.db, (*Cardio).fields, cardioSelect+` WHERE user_id = ? AND deleted = 0
		ORDER BY local_date DESC, coalesce(started_at, '') DESC, created_at DESC, id LIMIT ? OFFSET ?`, userID, limit, offset)
}

// CardioRoutes liefert alle Einheiten mit Strecke, neueste zuerst.
func (s *Store) CardioRoutes(ctx context.Context, userID string) ([]Cardio, error) {
	return query(ctx, s.db, (*Cardio).fields, cardioSelect+` WHERE user_id = ? AND deleted = 0 AND id IN (SELECT cardio_id FROM cardio_route WHERE user_id = ?)
		ORDER BY local_date DESC, coalesce(started_at, '') DESC, created_at DESC, id`, userID, userID)
}

func (s *Store) CardioByID(ctx context.Context, userID, id string) (Cardio, error) {
	var c Cardio
	err := s.db.QueryRowContext(ctx, cardioSelect+` WHERE user_id = ? AND id = ? AND deleted = 0`, userID, id).Scan(c.fields()...)
	return c, notFound(err)
}

// SaveCardio legt an oder ändert. Zweimal senden ergibt einen Eintrag. Herkunft und Anlage bleiben beim Ändern.
func (s *Store) SaveCardio(ctx context.Context, userID string, c Cardio) error {
	return s.tx(ctx, func(tx *sql.Tx) error { return saveCardio(ctx, tx, userID, c) })
}

func saveCardio(ctx context.Context, tx *sql.Tx, userID string, c Cardio) error {
	if _, err := owned(ctx, tx, "cardio", "user_id", c.ID, userID, userID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO cardio (user_id, `+cardioColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?)
		ON CONFLICT (id) DO UPDATE SET type = excluded.type, local_date = excluded.local_date, started_at = excluded.started_at,
			duration_s = excluded.duration_s, distance_m = excluded.distance_m, avg_hr = excluded.avg_hr, max_hr = excluded.max_hr,
			note = excluded.note, deleted = 0`,
		userID, c.ID, c.Type, c.Date, optionalTime(c.StartedAt), c.DurationS, c.DistanceM, c.AvgHR, c.MaxHR, c.Note, cmp.Or(c.Source, "manual"), c.SourceID, stampUTC(c.CreatedAt))
	if err != nil || len(c.Route) == 0 {
		return err
	}
	lines, err := json.Marshal(c.Route)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO cardio_route (cardio_id, user_id, lines) VALUES (?, ?, ?)
		ON CONFLICT (cardio_id) DO UPDATE SET lines = excluded.lines`, c.ID, userID, string(lines))
	return err
}

// DeleteCardio lässt die Einheit als gelöscht stehen. Die Strecke verrät Orte und wird deshalb wirklich entfernt.
func (s *Store) DeleteCardio(ctx context.Context, userID, id string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := must(tx.ExecContext(ctx, `UPDATE cardio SET deleted = 1 WHERE user_id = ? AND id = ? AND deleted = 0`, userID, id)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM cardio_route WHERE user_id = ? AND cardio_id = ?`, userID, id)
		return err
	})
}

// Weight ist das Körpergewicht eines Tages aus einer Quelle.
type Weight struct {
	Date    string
	WeightG int
	Source  string // leer = von Hand
	Deleted bool
}

func (w *Weight) fields() []any { return []any{&w.Date, &w.WeightG, &w.Source, &w.Deleted} }

// weightOrder: Von Hand und aus einem Import geht vor, denn das hat der Benutzer selbst bestimmt.
const weightOrder = `local_date DESC, CASE source WHEN 'manual' THEN 0 WHEN 'import' THEN 0 WHEN 'garmin' THEN 1 ELSE 2 END`

// Weights liefert je Tag einen Wert, neueste zuerst.
func (s *Store) Weights(ctx context.Context, userID string) ([]training.DayWeight, error) {
	all, err := query(ctx, s.db, (*Weight).fields, `SELECT local_date, weight_g, source, deleted FROM body_weight
		WHERE user_id = ? AND deleted = 0 ORDER BY `+weightOrder, userID)
	days := []training.DayWeight{}
	for _, w := range all {
		if n := len(days); n == 0 || days[n-1].Date != w.Date {
			days = append(days, training.DayWeight{Date: w.Date, WeightG: w.WeightG})
		}
	}
	return days, err
}

func (s *Store) SaveWeight(ctx context.Context, userID string, w Weight) error {
	return s.tx(ctx, func(tx *sql.Tx) error { return saveWeight(ctx, tx, userID, w) })
}

// saveWeight: Von Hand und Import teilen sich den Platz für einen Tag, der letzte Wert gilt.
func saveWeight(ctx context.Context, tx *sql.Tx, userID string, w Weight) error {
	source := cmp.Or(w.Source, "manual")
	if _, err := tx.ExecContext(ctx, `DELETE FROM body_weight WHERE user_id = ? AND local_date = ? AND source IN ('manual', 'import')`, userID, w.Date); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO body_weight (user_id, local_date, source, weight_g) VALUES (?, ?, ?, ?)`, userID, w.Date, source, w.WeightG)
	return err
}

// DeleteWeight entfernt den Tag bei allen Quellen, sonst käme darunter ein anderer Wert zum Vorschein.
func (s *Store) DeleteWeight(ctx context.Context, userID, date string) error {
	return must(s.db.ExecContext(ctx, `UPDATE body_weight SET deleted = 1 WHERE user_id = ? AND local_date = ? AND deleted = 0`, userID, date))
}
