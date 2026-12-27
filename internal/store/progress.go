package store

import (
	"context"

	"github.com/mrcdlm/gymdeck/internal/training"
)

// WorkingSets liefert alle Arbeitssätze nach Trainings geordnet, ältestes zuerst. exerciseID schränkt ein, leer = alle Übungen.
func (s *Store) WorkingSets(ctx context.Context, userID, exerciseID string) ([]training.Done, error) {
	return query(ctx, s.db, func(d *training.Done) []any {
		return []any{&d.WorkoutID, &d.Date, &d.DayID, &d.Day, &d.ExerciseID, &d.Kind, &d.WeightG, &d.Value}
	}, `SELECT w.id, w.local_date, coalesce(w.day_id, ''), w.day_name, x.id, x.kind, s.weight_g, s.value FROM workout w
		JOIN workout_exercise e ON e.workout_id = w.id AND e.removed = 0
		JOIN exercise x ON x.id = e.exercise_id
		JOIN workout_set s ON s.workout_exercise_id = e.id AND s.deleted = 0 AND s.warmup = 0
		WHERE w.user_id = ?1 AND w.deleted = 0 AND (?2 = '' OR e.exercise_id = ?2)
		ORDER BY w.local_date, coalesce(w.started_at, ''), w.created_at, w.id, e.position, e.id, s.position, s.id`, userID, exerciseID)
}
