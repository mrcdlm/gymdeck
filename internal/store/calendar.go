package store

import "context"

// CalendarWorkout ist ein Training, wie der Kalender es zeigt.
type CalendarWorkout struct {
	ID   string `json:"id"`
	Date string `json:"date"`
	Name string `json:"name"`
	Sets int    `json:"sets"`
}

// CalendarWorkouts liefert die Trainings eines Zeitraums, älteste zuerst. Ohne einen Arbeitssatz war es kein Training.
func (s *Store) CalendarWorkouts(ctx context.Context, userID, from, to string) ([]CalendarWorkout, error) {
	return query(ctx, s.db, func(w *CalendarWorkout) []any { return []any{&w.ID, &w.Date, &w.Name, &w.Sets} },
		`SELECT w.id, w.local_date, w.day_name, count(*) FROM workout w
		JOIN workout_exercise e ON e.workout_id = w.id AND e.removed = 0
		JOIN workout_set s ON s.workout_exercise_id = e.id AND s.deleted = 0 AND s.warmup = 0
		WHERE w.user_id = ? AND w.deleted = 0 AND w.local_date BETWEEN ? AND ?
		GROUP BY w.id ORDER BY w.local_date, coalesce(w.started_at, ''), w.created_at, w.id`, userID, from, to)
}

// CardioBetween liefert die Ausdauereinheiten eines Zeitraums, älteste zuerst.
func (s *Store) CardioBetween(ctx context.Context, userID, from, to string) ([]Cardio, error) {
	return query(ctx, s.db, (*Cardio).fields, `SELECT `+cardioColumns+` FROM cardio
		WHERE user_id = ? AND deleted = 0 AND local_date BETWEEN ? AND ?
		ORDER BY local_date, coalesce(started_at, ''), created_at, id`, userID, from, to)
}
