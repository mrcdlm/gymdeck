package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mrcdlm/gymdeck/internal/training"
)

var (
	ErrExerciseName = errors.New("Übung mit diesem Namen gibt es schon")
	ErrExerciseUsed = errors.New("Übung wird noch in einem Plan verwendet")
	ErrKindFixed    = errors.New("Satzart steht fest, sobald es Sätze gibt")
)

type Exercise struct {
	ID       string        `json:"id"`
	Name     string        `json:"name"`
	Kind     training.Kind `json:"kind"`
	StepG    int           `json:"stepG"`
	Muscles  []string      `json:"muscles"`
	Archived bool          `json:"archived"`
	Settings []Setting     `json:"settings"` // nil beim Speichern = unverändert
}

// Setting ist eine frei benannte Einstellung, z. B. „Sitzhöhe“ mit „4“. Der Wert darf fehlen.
type Setting struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// MaxSettings ist die Höchstzahl der Einstellungen je Übung.
const MaxSettings = 12

// Plan ist die Vorgabe für eine Übung, im Programm und als Kopie im Training.
type Plan struct {
	ExerciseID string `json:"exerciseId"`
	Sets       int    `json:"sets"`
	Min        int    `json:"min"`
	Max        int    `json:"max"`
	RestS      int    `json:"restS"`
	Superset   int    `json:"superset"`
	Note       string `json:"note"`
}

type ProgramExercise struct {
	ID string `json:"id"`
	Plan
}

type ProgramDay struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Weekday   int               `json:"weekday"`
	Exercises []ProgramExercise `json:"exercises"`
}

type Program struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Schedule training.Schedule `json:"schedule"`
	Active   bool              `json:"active"`
	Days     []ProgramDay      `json:"days"`

	CreatedAt time.Time `json:"-"`
}

type WorkoutSet struct {
	ID        string `json:"id"`
	WeightG   int    `json:"weightG"`
	Value     int    `json:"value"`
	Warmup    bool   `json:"warmup"`
	Deleted   bool   `json:"deleted"`
	ChangedAt int64  `json:"changedAt"`
}

type WorkoutExercise struct {
	ID string `json:"id"`
	Plan
	Removed   bool         `json:"removed"`
	ChangedAt int64        `json:"changedAt"`
	Done      []WorkoutSet `json:"done"`
}

type Workout struct {
	ID        string            `json:"id"`
	DayID     string            `json:"dayId"` // leer, wenn frei oder die Einheit nicht mehr existiert
	DayName   string            `json:"dayName"`
	Date      string            `json:"date"`
	StartedAt *time.Time        `json:"startedAt"`
	EndedAt   *time.Time        `json:"endedAt"`
	Note      string            `json:"note"`
	Deleted   bool              `json:"deleted"`
	ChangedAt int64             `json:"changedAt"`
	Exercises []WorkoutExercise `json:"exercises"`

	Source    string    `json:"-"` // leer = von Hand
	CreatedAt time.Time `json:"-"`
}

// owned prüft, ob es die Zeile schon gibt. Gehört sie jemand anderem oder zu einem anderen Eltern-Eintrag, kommt ErrNotFound.
// table und parentColumn stammen immer aus dem Programmtext.
func owned(ctx context.Context, tx *sql.Tx, table, parentColumn, id, userID, parentID string) (exists bool, err error) {
	var user, parent string
	err = tx.QueryRowContext(ctx, fmt.Sprintf(`SELECT user_id, %s FROM %s WHERE id = ?`, parentColumn, table), id).Scan(&user, &parent)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err == nil && (user != userID || parent != parentID) {
		err = ErrNotFound
	}
	return err == nil, err
}

func hasExercise(ctx context.Context, tx *sql.Tx, userID, id string) error {
	exists, err := owned(ctx, tx, "exercise", "user_id", id, userID, userID)
	if err == nil && !exists {
		err = ErrNotFound
	}
	return err
}

func (s *Store) Exercises(ctx context.Context, userID string) ([]Exercise, error) {
	return loadExercises(ctx, s.db, userID)
}

func loadExercises(ctx context.Context, db queryer, userID string) ([]Exercise, error) {
	return query(ctx, db, func(e *Exercise) []any {
		return []any{&e.ID, &e.Name, &e.Kind, &e.StepG, &e.Archived, jsonScan{&e.Settings}, listScan{&e.Muscles}}
	}, `SELECT e.id, e.name, e.kind, e.step_g, e.archived, e.settings,
			coalesce((SELECT group_concat(muscle, ',') FROM exercise_muscle WHERE exercise_id = e.id), '')
		FROM exercise e WHERE e.user_id = ? ORDER BY e.name`, userID)
}

type listScan struct{ list *[]string }

func (l listScan) Scan(v any) error {
	text, ok := v.(string)
	if !ok {
		return errors.New("Liste ist kein Text")
	}
	*l.list = strings.FieldsFunc(text, func(r rune) bool { return r == ',' })
	return nil
}

// jsonScan liest eine Spalte mit JSON.
type jsonScan struct{ to any }

func (j jsonScan) Scan(v any) error {
	text, ok := v.(string)
	if !ok {
		return errors.New("JSON ist kein Text")
	}
	return json.Unmarshal([]byte(text), j.to)
}

// settingsText ist nil, wenn sich nichts ändern soll.
func settingsText(list []Setting) (any, error) {
	if list == nil {
		return nil, nil
	}
	b, err := json.Marshal(list)
	return string(b), err
}

// SaveSettings ersetzt nur die Einstellungen einer Übung.
func (s *Store) SaveSettings(ctx context.Context, userID, id string, list []Setting) error {
	text, err := settingsText(append([]Setting{}, list...))
	if err != nil {
		return err
	}
	return must(s.db.ExecContext(ctx, `UPDATE exercise SET settings = ? WHERE user_id = ? AND id = ?`, text, userID, id))
}

func (s *Store) SaveExercise(ctx context.Context, userID string, e Exercise, now time.Time) error {
	return s.tx(ctx, func(tx *sql.Tx) error { return saveExercise(ctx, tx, userID, e, now) })
}

func saveExercise(ctx context.Context, tx *sql.Tx, userID string, e Exercise, now time.Time) error {
	exists, err := owned(ctx, tx, "exercise", "user_id", e.ID, userID, userID)
	if err != nil {
		return err
	}
	settings, err := settingsText(e.Settings)
	if err != nil {
		return err
	}
	var taken, kindFixed bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM exercise WHERE user_id = ?1 AND name = ?2 AND id <> ?3),
		EXISTS (SELECT 1 FROM exercise e JOIN workout_exercise w ON w.exercise_id = e.id WHERE e.id = ?3 AND e.kind <> ?4)`,
		userID, e.Name, e.ID, e.Kind).Scan(&taken, &kindFixed); err != nil {
		return err
	}
	switch {
	case taken:
		return ErrExerciseName
	case kindFixed:
		return ErrKindFixed
	case exists:
		_, err = tx.ExecContext(ctx, `UPDATE exercise SET name = ?, kind = ?, step_g = ?, archived = ?, settings = coalesce(?, settings) WHERE id = ?`,
			e.Name, e.Kind, e.StepG, e.Archived, settings, e.ID)
	default:
		_, err = tx.ExecContext(ctx, `INSERT INTO exercise (id, user_id, name, kind, step_g, archived, settings, created_at) VALUES (?, ?, ?, ?, ?, ?, coalesce(?, '[]'), ?)`,
			e.ID, userID, e.Name, e.Kind, e.StepG, e.Archived, settings, stampUTC(now))
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM exercise_muscle WHERE exercise_id = ?`, e.ID); err != nil {
		return err
	}
	for _, m := range e.Muscles {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO exercise_muscle (exercise_id, muscle) VALUES (?, ?)`, e.ID, m); err != nil {
			return err
		}
	}
	return nil
}

// DeleteExercise löscht eine Übung ohne Historie, sonst wird sie archiviert.
func (s *Store) DeleteExercise(ctx context.Context, userID, id string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := hasExercise(ctx, tx, userID, id); err != nil {
			return err
		}
		var planned, history bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM program_exercise WHERE exercise_id = ?1),
			EXISTS (SELECT 1 FROM workout_exercise WHERE exercise_id = ?1)`, id).Scan(&planned, &history); err != nil {
			return err
		}
		if planned {
			return ErrExerciseUsed
		}
		q := `DELETE FROM exercise WHERE id = ?`
		if history {
			q = `UPDATE exercise SET archived = 1 WHERE id = ?`
		}
		_, err := tx.ExecContext(ctx, q, id)
		return err
	})
}

func planFields(p *Plan) []any {
	return []any{&p.ExerciseID, &p.Sets, &p.Min, &p.Max, &p.RestS, &p.Superset, &p.Note}
}

const planColumns = `exercise_id, sets, min_value, max_value, rest_s, superset, note`

func (s *Store) Programs(ctx context.Context, userID string) ([]Program, error) {
	return loadPrograms(ctx, s.db, userID)
}

func loadPrograms(ctx context.Context, db queryer, userID string) ([]Program, error) {
	programs, err := query(ctx, db, func(p *Program) []any { return []any{&p.ID, &p.Name, &p.Schedule, &p.Active, timeScan{&p.CreatedAt}} },
		`SELECT id, name, schedule, active, created_at FROM program WHERE user_id = ? ORDER BY created_at, id`, userID)
	if err != nil {
		return nil, err
	}
	type day struct {
		program string
		ProgramDay
	}
	days, err := query(ctx, db, func(d *day) []any { return []any{&d.program, &d.ID, &d.Name, &d.Weekday} },
		`SELECT program_id, id, name, weekday FROM program_day WHERE user_id = ? ORDER BY position, id`, userID)
	if err != nil {
		return nil, err
	}
	type exercise struct {
		day string
		ProgramExercise
	}
	exercises, err := query(ctx, db, func(e *exercise) []any { return append([]any{&e.day, &e.ID}, planFields(&e.Plan)...) },
		`SELECT day_id, id, `+planColumns+` FROM program_exercise WHERE user_id = ? ORDER BY position, id`, userID)
	if err != nil {
		return nil, err
	}
	for i := range programs {
		p := &programs[i]
		p.Days = []ProgramDay{}
		for _, d := range days {
			if d.program != p.ID {
				continue
			}
			d.Exercises = []ProgramExercise{}
			for _, e := range exercises {
				if e.day == d.ID {
					d.Exercises = append(d.Exercises, e.ProgramExercise)
				}
			}
			p.Days = append(p.Days, d.ProgramDay)
		}
	}
	return programs, nil
}

// SaveProgram speichert das ganze Programm. Fehlende Einheiten und Übungen werden entfernt. Das erste Programm ist sofort aktiv.
func (s *Store) SaveProgram(ctx context.Context, userID string, p Program, now time.Time) error {
	return s.tx(ctx, func(tx *sql.Tx) error { return saveProgram(ctx, tx, userID, p, now) })
}

func saveProgram(ctx context.Context, tx *sql.Tx, userID string, p Program, now time.Time) error {
	exists, err := owned(ctx, tx, "program", "user_id", p.ID, userID, userID)
	if err != nil {
		return err
	}
	if exists {
		_, err = tx.ExecContext(ctx, `UPDATE program SET name = ?, schedule = ? WHERE id = ?`, p.Name, p.Schedule, p.ID)
	} else {
		_, err = tx.ExecContext(ctx, `INSERT INTO program (id, user_id, name, schedule, active, created_at)
			VALUES (?1, ?2, ?3, ?4, NOT EXISTS (SELECT 1 FROM program WHERE user_id = ?2 AND active = 1), ?5)`, p.ID, userID, p.Name, p.Schedule, stampUTC(now))
	}
	if err != nil {
		return err
	}

	var old []string
	if old, err = ids(ctx, tx, `SELECT id FROM program_day WHERE program_id = ?`, p.ID); err != nil {
		return err
	}
	for i, d := range p.Days {
		if _, err := owned(ctx, tx, "program_day", "program_id", d.ID, userID, p.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO program_day (id, user_id, program_id, name, position, weekday) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET name = excluded.name, position = excluded.position, weekday = excluded.weekday`,
			d.ID, userID, p.ID, d.Name, i, d.Weekday); err != nil {
			return err
		}
		old = slices.DeleteFunc(old, func(id string) bool { return id == d.ID })
	}
	for _, id := range old {
		if _, err := tx.ExecContext(ctx, `DELETE FROM program_day WHERE id = ?`, id); err != nil {
			return err
		}
	}
	// Die Zeilen der Übungen haben keine Historie, deshalb genügt neu schreiben.
	if _, err := tx.ExecContext(ctx, `DELETE FROM program_exercise WHERE day_id IN (SELECT id FROM program_day WHERE program_id = ?)`, p.ID); err != nil {
		return err
	}
	for _, d := range p.Days {
		for i, e := range d.Exercises {
			if err := hasExercise(ctx, tx, userID, e.ExerciseID); err != nil {
				return err
			}
			if exists, err := owned(ctx, tx, "program_exercise", "day_id", e.ID, userID, d.ID); err != nil || exists {
				return errors.Join(err, ErrNotFound)
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO program_exercise (id, user_id, day_id, position, `+planColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				e.ID, userID, d.ID, i, e.ExerciseID, e.Sets, e.Min, e.Max, e.RestS, e.Superset, e.Note); err != nil {
				return err
			}
		}
	}
	return nil
}

func ids(ctx context.Context, tx *sql.Tx, q string, args ...any) ([]string, error) {
	rows, err := tx.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *Store) ActivateProgram(ctx context.Context, userID, id string) error {
	return s.tx(ctx, func(tx *sql.Tx) error { return activateProgram(ctx, tx, userID, id) })
}

func activateProgram(ctx context.Context, tx *sql.Tx, userID, id string) error {
	if _, err := tx.ExecContext(ctx, `UPDATE program SET active = 0 WHERE user_id = ? AND active = 1`, userID); err != nil {
		return err
	}
	return must(tx.ExecContext(ctx, `UPDATE program SET active = 1 WHERE user_id = ? AND id = ?`, userID, id))
}

// DeleteProgram löscht ein Programm. Trainings bleiben erhalten. War es aktiv, rückt das neueste andere nach.
func (s *Store) DeleteProgram(ctx context.Context, userID, id string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := must(tx.ExecContext(ctx, `DELETE FROM program WHERE user_id = ? AND id = ?`, userID, id)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE program SET active = 1 WHERE NOT EXISTS (SELECT 1 FROM program WHERE user_id = ?1 AND active = 1)
			AND id = (SELECT id FROM program WHERE user_id = ?1 ORDER BY created_at DESC, id LIMIT 1)`, userID)
		return err
	})
}

// AddTemplate legt die Startvorlage an. Übungen, die es dem Namen nach schon gibt, werden mitbenutzt.
func (s *Store) AddTemplate(ctx context.Context, userID string, newID func() string, now time.Time) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		exercise := func(t training.TemplateExercise) (string, error) {
			var id string
			err := tx.QueryRowContext(ctx, `UPDATE exercise SET archived = 0 WHERE user_id = ? AND name = ? RETURNING id`, userID, t.Name).Scan(&id)
			if !errors.Is(err, sql.ErrNoRows) {
				return id, err
			}
			id = newID()
			return id, saveExercise(ctx, tx, userID, Exercise{ID: id, Name: t.Name, Kind: training.KindWeight, StepG: training.TemplateStepG, Muscles: t.Muscles}, now)
		}
		p := Program{ID: newID(), Name: training.Template.Name, Schedule: training.ScheduleRotation}
		for _, d := range training.Template.Days {
			day := ProgramDay{ID: newID(), Name: d.Name}
			for _, e := range d.Exercises {
				id, err := exercise(e)
				if err != nil {
					return err
				}
				day.Exercises = append(day.Exercises, ProgramExercise{ID: newID(), Plan: Plan{
					ExerciseID: id, Sets: e.Sets, Min: e.Min, Max: e.Max, RestS: training.TemplateRestS, Superset: e.Superset, Note: e.Note,
				}})
			}
			p.Days = append(p.Days, day)
		}
		for _, e := range training.TemplateExtra {
			if _, err := exercise(e); err != nil {
				return err
			}
		}
		return saveProgram(ctx, tx, userID, p, now)
	})
}

// SaveWorkout gleicht ein Training ab. Mehrfach senden ist unschädlich. Kopf, Übungen und Sätze werden einzeln
// verglichen, es gewinnt jeweils die letzte Änderung. Was im Dokument fehlt, bleibt unverändert.
func (s *Store) SaveWorkout(ctx context.Context, userID string, w Workout, now time.Time) error {
	w.Source, w.CreatedAt = "", now
	return s.tx(ctx, func(tx *sql.Tx) error { return saveWorkout(ctx, tx, userID, w) })
}

func saveWorkout(ctx context.Context, tx *sql.Tx, userID string, w Workout) error {
	if _, err := owned(ctx, tx, "workout", "user_id", w.ID, userID, userID); err != nil {
		return err
	}
	// Die Einheit kann inzwischen gelöscht sein. Dann bleibt nur ihr Name.
	var day any
	if w.DayID != "" {
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM program_day WHERE id = ? AND user_id = ?)`, w.DayID, userID).Scan(&ok); err != nil {
			return err
		}
		if ok {
			day = w.DayID
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO workout (id, user_id, day_id, day_name, local_date, started_at, ended_at, note, source, deleted, changed_at, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET day_id = excluded.day_id, day_name = excluded.day_name, local_date = excluded.local_date,
				started_at = excluded.started_at, ended_at = excluded.ended_at, note = excluded.note, deleted = excluded.deleted, changed_at = excluded.changed_at
			WHERE excluded.changed_at >= workout.changed_at`,
		w.ID, userID, day, w.DayName, w.Date, optionalTime(w.StartedAt), optionalTime(w.EndedAt), w.Note, cmp.Or(w.Source, "manual"), w.Deleted, w.ChangedAt, stampUTC(w.CreatedAt)); err != nil {
		return err
	}
	for i, e := range w.Exercises {
		if err := hasExercise(ctx, tx, userID, e.ExerciseID); err != nil {
			return err
		}
		if _, err := owned(ctx, tx, "workout_exercise", "workout_id", e.ID, userID, w.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO workout_exercise (id, user_id, workout_id, position, removed, changed_at, `+planColumns+`)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT (id) DO UPDATE SET position = excluded.position, removed = excluded.removed, changed_at = excluded.changed_at,
					exercise_id = excluded.exercise_id, sets = excluded.sets, min_value = excluded.min_value, max_value = excluded.max_value,
					rest_s = excluded.rest_s, superset = excluded.superset, note = excluded.note
				WHERE excluded.changed_at >= workout_exercise.changed_at`,
			e.ID, userID, w.ID, i, e.Removed, e.ChangedAt, e.ExerciseID, e.Sets, e.Min, e.Max, e.RestS, e.Superset, e.Note); err != nil {
			return err
		}
		for j, x := range e.Done {
			if _, err := owned(ctx, tx, "workout_set", "workout_exercise_id", x.ID, userID, e.ID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO workout_set (id, user_id, workout_exercise_id, position, weight_g, value, warmup, deleted, changed_at)
					VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
					ON CONFLICT (id) DO UPDATE SET position = excluded.position, weight_g = excluded.weight_g, value = excluded.value,
						warmup = excluded.warmup, deleted = excluded.deleted, changed_at = excluded.changed_at
					WHERE excluded.changed_at >= workout_set.changed_at`,
				x.ID, userID, e.ID, j, x.WeightG, x.Value, x.Warmup, x.Deleted, x.ChangedAt); err != nil {
				return err
			}
		}
	}
	return nil
}

func optionalTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return stampUTC(*t)
}

type optionalTimeScan struct{ t **time.Time }

func (s optionalTimeScan) Scan(v any) error {
	if v == nil {
		*s.t = nil
		return nil
	}
	var t time.Time
	if err := (timeScan{&t}).Scan(v); err != nil {
		return err
	}
	*s.t = &t
	return nil
}

// workoutOrder: neueste zuerst. Alte Trainings haben oft keine Uhrzeit, dann zählt die Anlage.
const workoutOrder = `w.local_date DESC, coalesce(w.started_at, '') DESC, w.created_at DESC, w.id`

// Workouts liefert die neuesten Trainings ohne gelöschte Einträge.
func (s *Store) Workouts(ctx context.Context, userID string, limit, offset int) ([]Workout, error) {
	list, err := query(ctx, s.db, func(w *Workout) []any {
		return []any{&w.ID, &w.DayID, &w.DayName, &w.Date, optionalTimeScan{&w.StartedAt}, optionalTimeScan{&w.EndedAt}, &w.Note, &w.ChangedAt}
	}, `SELECT w.id, coalesce(w.day_id, ''), w.day_name, w.local_date, w.started_at, w.ended_at, w.note, w.changed_at
		FROM workout w WHERE w.user_id = ? AND w.deleted = 0 ORDER BY `+workoutOrder+` LIMIT ? OFFSET ?`, userID, limit, offset)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].Exercises, err = s.workoutExercises(ctx, userID, list[i].ID); err != nil {
			return nil, err
		}
	}
	return list, nil
}

func (s *Store) workoutExercises(ctx context.Context, userID, workoutID string) ([]WorkoutExercise, error) {
	list, err := query(ctx, s.db, func(e *WorkoutExercise) []any { return append([]any{&e.ID, &e.ChangedAt}, planFields(&e.Plan)...) },
		`SELECT id, changed_at, `+planColumns+` FROM workout_exercise WHERE user_id = ? AND workout_id = ? AND removed = 0 ORDER BY position, id`, userID, workoutID)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].Done, err = s.sets(ctx, userID, list[i].ID); err != nil {
			return nil, err
		}
	}
	return list, nil
}

func (s *Store) sets(ctx context.Context, userID, workoutExerciseID string) ([]WorkoutSet, error) {
	return query(ctx, s.db, func(x *WorkoutSet) []any { return []any{&x.ID, &x.WeightG, &x.Value, &x.Warmup, &x.ChangedAt} },
		`SELECT id, weight_g, value, warmup, changed_at FROM workout_set WHERE user_id = ? AND workout_exercise_id = ? AND deleted = 0
		ORDER BY position, id`, userID, workoutExerciseID)
}

// Last sind die gewerteten Sätze des letzten Trainings mit einer Übung.
type Last struct {
	Date string
	Sets []training.Set
}

// Running sagt, ob ein Training gerade läuft: begonnen, nicht beendet und nicht vergessen.
func (w Workout) Running(now time.Time) bool {
	return w.StartedAt != nil && w.EndedAt == nil && w.StartedAt.After(now.Add(-forgottenAfter))
}

// forgottenAfter: So lange nach dem Beginn gilt ein nicht beendetes Training als laufend.
const forgottenAfter = 12 * time.Hour

// LastSets liefert die letzten n Trainings mit dieser Übung, egal in welcher Einheit, neuestes zuerst.
// Ein laufendes Training zählt noch nicht, sonst würden sich die Ziele nach jedem Satz verschieben.
func (s *Store) LastSets(ctx context.Context, userID, exerciseID string, now time.Time, n int) ([]Last, error) {
	type found struct{ id, date string }
	list, err := query(ctx, s.db, func(f *found) []any { return []any{&f.id, &f.date} }, `SELECT we.id, w.local_date FROM workout_exercise we JOIN workout w ON w.id = we.workout_id
		WHERE we.user_id = ? AND we.exercise_id = ? AND we.removed = 0 AND w.deleted = 0
			AND NOT (w.ended_at IS NULL AND coalesce(w.started_at, '') > ?)
			AND EXISTS (SELECT 1 FROM workout_set s WHERE s.workout_exercise_id = we.id AND s.deleted = 0 AND s.warmup = 0)
		ORDER BY `+workoutOrder+` LIMIT ?`, userID, exerciseID, stampUTC(now.Add(-forgottenAfter)), n)
	if err != nil {
		return nil, err
	}
	out := make([]Last, len(list))
	for i, f := range list {
		sets, err := s.sets(ctx, userID, f.id)
		if err != nil {
			return nil, err
		}
		out[i].Date = f.date
		for _, x := range sets {
			if !x.Warmup {
				out[i].Sets = append(out[i].Sets, training.Set{WeightG: x.WeightG, Value: x.Value})
			}
		}
	}
	return out, nil
}

// LastDay liefert die zuletzt trainierte Einheit eines Programms und ihr Datum, sonst "".
func (s *Store) LastDay(ctx context.Context, userID, programID string) (dayID, date string, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT w.day_id, w.local_date FROM workout w JOIN program_day d ON d.id = w.day_id
		WHERE w.user_id = ? AND d.program_id = ? AND w.deleted = 0 ORDER BY `+workoutOrder+` LIMIT 1`, userID, programID).Scan(&dayID, &date)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil
	}
	return dayID, date, err
}
