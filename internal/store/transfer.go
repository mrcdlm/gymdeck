package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

// State sind alle Daten eines Benutzers, Grundlage für Export und Import.
type State struct {
	Exercises []Exercise
	Programs  []Program
	Workouts  []Workout // älteste zuerst, auch gelöschte
	Cardio    []Cardio  // ebenso
	Weights   []Weight  // ebenso, nur von Hand und aus Importen
}

// Changes ist das Ergebnis eines Imports. Alles davon wird geschrieben oder nichts.
type Changes struct {
	Exercises []Exercise
	Programs  []Program // nur neue
	Workouts  []Workout
	Cardio    []Cardio
	Weights   []Weight
}

// Taken meldet, welche IDs schon einem anderen Benutzer gehören. Fremde Daten verrät es nicht.
type Taken func(ids []string) (map[string]bool, error)

// Snapshot liest alles zum selben Zeitpunkt.
func (s *Store) Snapshot(ctx context.Context, userID string) (State, error) {
	var out State
	err := s.tx(ctx, func(tx *sql.Tx) (err error) {
		out, err = loadState(ctx, tx, userID)
		return err
	})
	return out, err
}

// Import liest den Stand, lässt plan die Änderungen bestimmen und schreibt sie in derselben Transaktion.
// So kann sich dazwischen nichts ändern. Liefert plan nil, wird nichts geschrieben.
func (s *Store) Import(ctx context.Context, userID string, now time.Time, plan func(State, Taken) (*Changes, error)) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		state, err := loadState(ctx, tx, userID)
		if err != nil {
			return err
		}
		c, err := plan(state, func(ids []string) (map[string]bool, error) { return taken(ctx, tx, userID, ids) })
		if err != nil || c == nil {
			return err
		}
		for _, e := range c.Exercises {
			if err := saveExercise(ctx, tx, userID, e, now); err != nil {
				return err
			}
		}
		// Ein Programm, das schon aktiv ist, bleibt es. Sonst gilt die Angabe aus der Datei.
		active := ""
		for _, p := range state.Programs {
			if p.Active {
				active = p.ID
			}
		}
		for _, p := range c.Programs {
			if err := saveProgram(ctx, tx, userID, p, p.CreatedAt); err != nil {
				return err
			}
			if active == "" && p.Active {
				active = p.ID
				if err := activateProgram(ctx, tx, userID, p.ID); err != nil {
					return err
				}
			}
		}
		for _, w := range c.Workouts {
			if err := saveWorkout(ctx, tx, userID, w); err != nil {
				return err
			}
		}
		for _, x := range c.Cardio {
			if err := saveCardio(ctx, tx, userID, x); err != nil {
				return err
			}
		}
		for _, x := range c.Weights {
			if err := saveWeight(ctx, tx, userID, x); err != nil {
				return err
			}
		}
		return nil
	})
}

// taken prüft nur die Tabellen, deren IDs in einer Datei ganz oben stehen. Alles darunter hängt daran.
func taken(ctx context.Context, tx *sql.Tx, userID string, ids []string) (map[string]bool, error) {
	list, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	found, err := query(ctx, tx, func(id *string) []any { return []any{id} }, `WITH wanted AS (SELECT value AS id FROM json_each(?1))
		SELECT id FROM exercise WHERE user_id <> ?2 AND id IN (SELECT id FROM wanted)
		UNION SELECT id FROM program WHERE user_id <> ?2 AND id IN (SELECT id FROM wanted)
		UNION SELECT id FROM workout WHERE user_id <> ?2 AND id IN (SELECT id FROM wanted)
		UNION SELECT id FROM cardio WHERE user_id <> ?2 AND id IN (SELECT id FROM wanted)`, string(list), userID)
	out := map[string]bool{}
	for _, id := range found {
		out[id] = true
	}
	return out, err
}

func loadState(ctx context.Context, tx *sql.Tx, userID string) (State, error) {
	var out State
	var err error
	if out.Exercises, err = loadExercises(ctx, tx, userID); err != nil {
		return out, err
	}
	if out.Programs, err = loadPrograms(ctx, tx, userID); err != nil {
		return out, err
	}
	if out.Workouts, err = query(ctx, tx, func(w *Workout) []any {
		return []any{&w.ID, &w.DayID, &w.DayName, &w.Date, optionalTimeScan{&w.StartedAt}, optionalTimeScan{&w.EndedAt}, &w.Note, &w.Source, &w.Deleted, &w.ChangedAt, timeScan{&w.CreatedAt}}
	}, `SELECT id, coalesce(day_id, ''), day_name, local_date, started_at, ended_at, note, source, deleted, changed_at, created_at
		FROM workout WHERE user_id = ? ORDER BY local_date, coalesce(started_at, ''), created_at, id`, userID); err != nil {
		return out, err
	}

	if out.Cardio, err = query(ctx, tx, (*Cardio).fields, `SELECT `+cardioColumns+` FROM cardio WHERE user_id = ?
		ORDER BY local_date, coalesce(started_at, ''), created_at, id`, userID); err != nil {
		return out, err
	}
	// Was andere Quellen liefern, kommt von dort wieder und gehört nicht in die Datei.
	if out.Weights, err = query(ctx, tx, (*Weight).fields, `SELECT local_date, weight_g, source, deleted FROM body_weight
		WHERE user_id = ? AND source IN ('manual', 'import') ORDER BY local_date, deleted DESC`, userID); err != nil {
		return out, err
	}

	// Drei Abfragen statt einer je Training: Über die Jahre werden es viele.
	type child[T any] struct {
		parent string
		item   T
	}
	exercises, err := query(ctx, tx, func(e *child[WorkoutExercise]) []any {
		return append([]any{&e.parent, &e.item.ID, &e.item.ChangedAt}, planFields(&e.item.Plan)...)
	}, `SELECT workout_id, id, changed_at, `+planColumns+` FROM workout_exercise WHERE user_id = ? AND removed = 0 ORDER BY position, id`, userID)
	if err != nil {
		return out, err
	}
	sets, err := query(ctx, tx, func(x *child[WorkoutSet]) []any {
		return []any{&x.parent, &x.item.ID, &x.item.WeightG, &x.item.Value, &x.item.Warmup, &x.item.ChangedAt}
	}, `SELECT workout_exercise_id, id, weight_g, value, warmup, changed_at FROM workout_set WHERE user_id = ? AND deleted = 0 ORDER BY position, id`, userID)
	if err != nil {
		return out, err
	}
	setsOf, exercisesOf := map[string][]WorkoutSet{}, map[string][]WorkoutExercise{}
	for _, x := range sets {
		setsOf[x.parent] = append(setsOf[x.parent], x.item)
	}
	for _, e := range exercises {
		e.item.Done = setsOf[e.item.ID]
		exercisesOf[e.parent] = append(exercisesOf[e.parent], e.item)
	}
	for i := range out.Workouts {
		out.Workouts[i].Exercises = exercisesOf[out.Workouts[i].ID]
	}
	return out, nil
}
