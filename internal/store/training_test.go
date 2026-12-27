package store

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/mrcdlm/gymdeck/internal/training"
)

var noon = time.Date(2030, 1, 7, 12, 0, 0, 0, time.UTC)

// uid macht aus einer Zahl eine gültige UUID.
func uid(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

const (
	erika = "erika"
	otto  = "otto"
)

// gym öffnet eine Datenbank mit zwei Benutzern. Erika hat die Übung 1 im Programm 10, Einheiten 11 und 12.
func gym(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	for _, name := range []string{erika, otto} {
		if _, err := s.db.Exec(`INSERT INTO user (id, name, is_admin, password_hash, created_at) VALUES (?1, ?1, 0, '', ?2)`, name, stampUTC(noon)); err != nil {
			t.Fatal(err)
		}
	}
	ok(t, s.SaveExercise(t.Context(), erika, press(), noon))
	ok(t, s.SaveProgram(t.Context(), erika, plan(), noon))
	return s
}

func press() Exercise {
	return Exercise{ID: uid(1), Name: "Beinpresse", Kind: training.KindWeight, StepG: 5000, Muscles: []string{"Gesäß", "Oberschenkel vorne"}, Settings: []Setting{}}
}

func plan() Program {
	p := Plan{ExerciseID: uid(1), Sets: 3, Min: 8, Max: 12, RestS: 120}
	return Program{ID: uid(10), Name: "Ganzkörper", Schedule: training.ScheduleRotation, Active: true, Days: []ProgramDay{
		{ID: uid(11), Name: "Plan A", Exercises: []ProgramExercise{{uid(13), p}}},
		{ID: uid(12), Name: "Plan B", Exercises: []ProgramExercise{{uid(14), p}}},
	}}
}

// workout ist ein Training der Einheit 11 mit einem Satz je Wert, alles zur Zeit at geändert.
func workout(id int, date string, at int64, values ...int) Workout {
	e := WorkoutExercise{ID: uid(id + 1), Plan: plan().Days[0].Exercises[0].Plan, ChangedAt: at}
	for i, v := range values {
		e.Done = append(e.Done, WorkoutSet{ID: uid(id + 10 + i), WeightG: 80000, Value: v, ChangedAt: at})
	}
	return Workout{ID: uid(id), DayID: uid(11), DayName: "Plan A", Date: date, ChangedAt: at, Exercises: []WorkoutExercise{e}}
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func want(t *testing.T, err, target error) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Errorf("Fehler %v, erwartet %v", err, target)
	}
}

func workouts(t *testing.T, s *Store, user string) []Workout {
	t.Helper()
	list, err := s.Workouts(t.Context(), user, 100, 0)
	ok(t, err)
	return list
}

func programs(t *testing.T, s *Store, user string) []Program {
	t.Helper()
	list, err := s.Programs(t.Context(), user)
	ok(t, err)
	for i := range list {
		list[i].CreatedAt = time.Time{} // steht nur im Export
	}
	return list
}

func exercises(t *testing.T, s *Store, user string) []Exercise {
	t.Helper()
	list, err := s.Exercises(t.Context(), user)
	ok(t, err)
	return list
}

func TestForeignIDsAreNotFound(t *testing.T) {
	s, ctx := gym(t), t.Context()
	ok(t, s.SaveWorkout(ctx, erika, workout(100, "2030-01-07", 1, 10), noon))
	before := []any{exercises(t, s, erika), programs(t, s, erika), workouts(t, s, erika)}

	// Otto hat eine eigene Übung, damit nur die jeweils fremde ID der Grund sein kann.
	own := press()
	own.ID = uid(2)
	ok(t, s.SaveExercise(ctx, otto, own, noon))
	usePlan := func(p Program) Program {
		for i := range p.Days {
			p.Days[i].Exercises[0].ExerciseID = own.ID
		}
		return p
	}
	useWorkout := func(w Workout) Workout {
		w.Exercises[0].ExerciseID = own.ID
		return w
	}

	want(t, s.SaveExercise(ctx, otto, press(), noon), ErrNotFound)
	want(t, s.DeleteExercise(ctx, otto, uid(1)), ErrNotFound)
	want(t, s.ActivateProgram(ctx, otto, uid(10)), ErrNotFound)
	want(t, s.DeleteProgram(ctx, otto, uid(10)), ErrNotFound)
	want(t, s.SaveProgram(ctx, otto, usePlan(plan()), noon), ErrNotFound)

	p := usePlan(plan())
	p.ID = uid(20)
	want(t, s.SaveProgram(ctx, otto, p, noon), ErrNotFound) // fremde Einheit
	p.Days[0].ID, p.Days[1].ID = uid(21), uid(22)
	want(t, s.SaveProgram(ctx, otto, p, noon), ErrNotFound) // fremde Zeile im Plan
	p.Days[0].Exercises[0], p.Days[1].Exercises = ProgramExercise{uid(23), plan().Days[0].Exercises[0].Plan}, nil
	want(t, s.SaveProgram(ctx, otto, p, noon), ErrNotFound) // fremde Übung

	want(t, s.SaveWorkout(ctx, otto, useWorkout(workout(100, "2030-01-07", 9, 1)), noon), ErrNotFound)
	w := useWorkout(workout(200, "2030-01-07", 9, 1))
	w.Exercises[0].ID = uid(101)
	want(t, s.SaveWorkout(ctx, otto, w, noon), ErrNotFound) // fremde Übung im Training
	w = useWorkout(workout(200, "2030-01-07", 9, 1))
	w.Exercises[0].Done[0].ID = uid(110)
	want(t, s.SaveWorkout(ctx, otto, w, noon), ErrNotFound) // fremder Satz
	want(t, s.SaveWorkout(ctx, otto, workout(200, "2030-01-07", 9, 1), noon), ErrNotFound)

	// Nichts davon hat Spuren hinterlassen, auch keine halben.
	if after := []any{exercises(t, s, erika), programs(t, s, erika), workouts(t, s, erika)}; !reflect.DeepEqual(before, after) {
		t.Errorf("Daten von Erika verändert:\n%+v\n%+v", before, after)
	}
	if p, w := programs(t, s, otto), workouts(t, s, otto); len(p) != 0 || len(w) != 0 {
		t.Errorf("Reste bei Otto: %+v %+v", p, w)
	}

	// Eine fremde Einheit wird nicht übernommen und nicht verraten: Das Training zählt als frei.
	ok(t, s.SaveWorkout(ctx, otto, useWorkout(workout(200, "2030-01-07", 9, 1)), noon))
	if w := workouts(t, s, otto); len(w) != 1 || w[0].DayID != "" {
		t.Errorf("%+v", w)
	}
}

func TestSetsStayInTheirWorkout(t *testing.T) {
	s, ctx := gym(t), t.Context()
	ok(t, s.SaveWorkout(ctx, erika, workout(100, "2030-01-07", 1, 10), noon))
	w := workout(200, "2030-01-08", 2, 10)
	w.Exercises[0].Done[0].ID = uid(110)
	want(t, s.SaveWorkout(ctx, erika, w, noon), ErrNotFound)
	w.Exercises[0].ID = uid(101)
	want(t, s.SaveWorkout(ctx, erika, w, noon), ErrNotFound)
}

func TestSendingTwiceChangesNothing(t *testing.T) {
	s, ctx := gym(t), t.Context()
	start, end := noon, noon.Add(time.Hour)
	w := workout(100, "2030-01-07", 5, 12, 11, 9)
	w.StartedAt, w.EndedAt, w.Note = &start, &end, "erfunden"
	var first []any
	for i := range 3 {
		ok(t, s.SaveExercise(ctx, erika, press(), noon))
		ok(t, s.SaveProgram(ctx, erika, plan(), noon))
		ok(t, s.SaveWorkout(ctx, erika, w, noon.Add(time.Duration(i)*time.Minute)))
		got := []any{exercises(t, s, erika), programs(t, s, erika), workouts(t, s, erika)}
		if i == 0 {
			first = got
			if want := []any{[]Exercise{press()}, []Program{plan()}, []Workout{w}}; !reflect.DeepEqual(got, want) {
				t.Fatalf("gelesen  %+v\nerwartet %+v", got, want)
			}
		} else if !reflect.DeepEqual(got, first) {
			t.Fatalf("Durchgang %d: %+v", i+1, got)
		}
	}
}

// Zwei Geräte ändern dasselbe Training. Je Satz gewinnt die letzte Änderung, egal wer zuerst sendet.
func TestLastChangeWinsPerSet(t *testing.T) {
	base := workout(100, "2030-01-07", 10, 10, 10, 10)
	phone := workout(100, "2030-01-07", 10, 11, 10, 10)
	phone.Exercises[0].Done[0].ChangedAt = 20
	phone.Exercises[0].Done[1].Value, phone.Exercises[0].Done[1].ChangedAt = 7, 20
	tablet := workout(100, "2030-01-07", 10, 10, 9, 10)
	tablet.Note, tablet.ChangedAt = "vom Tablet", 30
	tablet.Exercises[0].Sets, tablet.Exercises[0].ChangedAt = 2, 30
	tablet.Exercises[0].Done[1].ChangedAt = 30
	tablet.Exercises[0].Done[2].Deleted, tablet.Exercises[0].Done[2].ChangedAt = true, 30

	for name, order := range map[string][]Workout{"Telefon zuerst": {base, phone, tablet}, "Tablet zuerst": {base, tablet, phone}} {
		s := gym(t)
		for _, w := range order {
			ok(t, s.SaveWorkout(t.Context(), erika, w, noon))
		}
		got := workouts(t, s, erika)[0]
		var values []int
		for _, x := range got.Exercises[0].Done {
			values = append(values, x.Value)
		}
		if !reflect.DeepEqual(values, []int{11, 9}) || got.Note != "vom Tablet" || got.Exercises[0].Sets != 2 {
			t.Errorf("%s: %v, %+v", name, values, got)
		}
	}
}

func TestMissingPartsStay(t *testing.T) {
	s, ctx := gym(t), t.Context()
	ok(t, s.SaveWorkout(ctx, erika, workout(100, "2030-01-07", 1, 12, 11), noon))
	w := workout(100, "2030-01-07", 2)
	ok(t, s.SaveWorkout(ctx, erika, w, noon))
	w.Exercises = nil
	ok(t, s.SaveWorkout(ctx, erika, w, noon))
	if got := workouts(t, s, erika)[0].Exercises; len(got) != 1 || len(got[0].Done) != 2 {
		t.Errorf("%+v", got)
	}
}

func TestDeletedWorkoutStaysDeleted(t *testing.T) {
	s, ctx := gym(t), t.Context()
	old := workout(100, "2030-01-07", 1, 12)
	gone := old
	gone.Deleted, gone.ChangedAt = true, 2
	ok(t, s.SaveWorkout(ctx, erika, gone, noon))
	ok(t, s.SaveWorkout(ctx, erika, old, noon)) // kommt verspätet vom anderen Gerät
	if got := workouts(t, s, erika); len(got) != 0 {
		t.Errorf("wieder da: %+v", got)
	}
	last, err := s.LastSets(ctx, erika, uid(1), noon, 5)
	ok(t, err)
	day, _, err := s.LastDay(ctx, erika, uid(10))
	ok(t, err)
	if len(last) != 0 || day != "" {
		t.Errorf("gelöschtes Training zählt mit: %+v %q", last, day)
	}
}

func TestWorkoutKeepsOldPlan(t *testing.T) {
	s, ctx := gym(t), t.Context()
	w := workout(100, "2030-01-07", 1, 12)
	ok(t, s.SaveWorkout(ctx, erika, w, noon))

	p := plan()
	p.Days = p.Days[1:]
	p.Days[0].Exercises[0].Sets = 5
	ok(t, s.SaveProgram(ctx, erika, p, noon))
	if got := programs(t, s, erika); !reflect.DeepEqual(got, []Program{p}) {
		t.Errorf("Plan: %+v", got)
	}
	w.DayID = "" // die Einheit gibt es nicht mehr, der Name bleibt
	if got := workouts(t, s, erika); !reflect.DeepEqual(got, []Workout{w}) {
		t.Errorf("Training: %+v", got)
	}
	// Das Gerät kennt die Änderung noch nicht und sendet weiter mit der alten Einheit.
	ok(t, s.SaveWorkout(ctx, erika, workout(100, "2030-01-07", 2, 12, 11), noon))
	ok(t, s.DeleteProgram(ctx, erika, uid(10)))
	if got := workouts(t, s, erika); len(got) != 1 || len(got[0].Exercises[0].Done) != 2 || got[0].DayName != "Plan A" {
		t.Errorf("Training nach dem Löschen: %+v", got)
	}
}

func TestLastSets(t *testing.T) {
	s, ctx := gym(t), t.Context()
	now := noon.AddDate(0, 0, 10)
	last := func(date string, values ...int) {
		t.Helper()
		list, err := s.LastSets(ctx, erika, uid(1), now, 1)
		ok(t, err)
		var got Last
		if len(list) > 0 {
			got = list[0]
		}
		w := Last{Date: date}
		for _, v := range values {
			w.Sets = append(w.Sets, training.Set{WeightG: 80000, Value: v})
		}
		if !reflect.DeepEqual(got, w) {
			t.Errorf("%+v, erwartet %+v", got, w)
		}
	}
	last("")
	ok(t, s.SaveWorkout(ctx, erika, workout(200, "2030-01-07", 1, 10), noon))
	ok(t, s.SaveWorkout(ctx, erika, workout(100, "2030-01-03", 1, 8), noon.Add(time.Hour))) // nachgetragen
	last("2030-01-07", 10)

	// Ein begonnenes Training ohne gewerteten Satz ändert das Ziel nicht.
	w := workout(300, "2030-01-08", 1, 15)
	w.Exercises[0].Done[0].Warmup = true
	ok(t, s.SaveWorkout(ctx, erika, w, noon))
	last("2030-01-07", 10)

	// Gleicher Tag: Die Uhrzeit entscheidet, nicht die Reihenfolge beim Senden.
	early, late := noon, noon.Add(time.Hour)
	w = workout(400, "2030-01-09", 1, 12)
	w.StartedAt = &late
	ok(t, s.SaveWorkout(ctx, erika, w, noon))
	w = workout(500, "2030-01-09", 1, 11)
	w.StartedAt = &early
	ok(t, s.SaveWorkout(ctx, erika, w, noon.Add(time.Hour)))
	last("2030-01-09", 12)

	// Nur heute entfernt: zählt nicht mehr.
	w = workout(400, "2030-01-09", 2, 12)
	w.StartedAt, w.Exercises[0].Removed = &late, true
	ok(t, s.SaveWorkout(ctx, erika, w, noon))
	last("2030-01-09", 11)

	// Ein laufendes Training zählt erst, wenn es beendet oder vergessen ist.
	start, end := now.Add(-time.Hour), now
	w = workout(600, "2030-01-17", 1, 9)
	w.StartedAt = &start
	ok(t, s.SaveWorkout(ctx, erika, w, noon))
	last("2030-01-09", 11)
	now = now.Add(12 * time.Hour)
	last("2030-01-17", 9)
	now = now.Add(-12 * time.Hour)
	w.EndedAt = &end
	ok(t, s.SaveWorkout(ctx, erika, w, noon))
	last("2030-01-17", 9)

	all, err := s.LastSets(ctx, erika, uid(1), now, 3)
	ok(t, err)
	if len(all) != 3 || all[0].Date != "2030-01-17" || all[1].Date != "2030-01-09" || all[2].Date != "2030-01-07" || len(all[2].Sets) != 1 {
		t.Errorf("neueste zuerst: %+v", all)
	}
}

func TestExerciseRules(t *testing.T) {
	s, ctx := gym(t), t.Context()
	twin := press()
	twin.ID, twin.Name = uid(2), "BEINPRESSE"
	want(t, s.SaveExercise(ctx, erika, twin, noon), ErrExerciseName)
	ok(t, s.SaveExercise(ctx, otto, twin, noon)) // Namen gelten je Benutzer

	want(t, s.DeleteExercise(ctx, erika, uid(1)), ErrExerciseUsed)
	timed := press()
	timed.Kind = training.KindTime
	ok(t, s.SaveExercise(ctx, erika, timed, noon))
	ok(t, s.SaveExercise(ctx, erika, press(), noon))
	ok(t, s.SaveWorkout(ctx, erika, workout(100, "2030-01-07", 1, 10), noon))
	want(t, s.SaveExercise(ctx, erika, timed, noon), ErrKindFixed)

	ok(t, s.DeleteProgram(ctx, erika, uid(10)))
	ok(t, s.DeleteExercise(ctx, erika, uid(1)))
	if got := exercises(t, s, erika); len(got) != 1 || !got[0].Archived {
		t.Errorf("mit Historie nur archivieren: %+v", got)
	}
	ok(t, s.DeleteExercise(ctx, otto, uid(2)))
	if got := exercises(t, s, otto); len(got) != 0 {
		t.Errorf("ohne Historie löschen: %+v", got)
	}
}

func TestOneProgramIsActive(t *testing.T) {
	s, ctx := gym(t), t.Context()
	active := func(want ...bool) {
		t.Helper()
		var got []bool
		for _, p := range programs(t, s, erika) {
			got = append(got, p.Active)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("aktiv: %v, erwartet %v", got, want)
		}
	}
	ok(t, s.SaveProgram(ctx, erika, Program{ID: uid(20), Name: "Zweites", Schedule: training.ScheduleFree}, noon.Add(time.Hour)))
	active(true, false)
	ok(t, s.ActivateProgram(ctx, erika, uid(20)))
	active(false, true)
	want(t, s.ActivateProgram(ctx, erika, uid(99)), ErrNotFound)
	active(false, true) // der Fehler schaltet das alte nicht ab
	ok(t, s.DeleteProgram(ctx, erika, uid(20)))
	active(true)
	ok(t, s.DeleteProgram(ctx, erika, uid(10)))
	active()
}

func TestTemplateReusesExercises(t *testing.T) {
	s, ctx := gym(t), t.Context()
	ok(t, s.DeleteProgram(ctx, erika, uid(10)))
	old := press()
	old.StepG, old.Archived = 2500, true
	ok(t, s.SaveExercise(ctx, erika, old, noon))
	n := 1000
	newID := func() string { n++; return uid(n) }
	for i := range 2 {
		ok(t, s.AddTemplate(ctx, erika, newID, noon.Add(time.Duration(i)*time.Hour)))
	}
	list := exercises(t, s, erika)
	if len(list) != 14 { // 13 aus dem Plan und Hackenschmidt
		t.Errorf("%d Übungen", len(list))
	}
	for _, e := range list {
		if e.Archived || (e.ID == uid(1)) != (e.Name == "Beinpresse") || (e.ID == uid(1) && e.StepG != 2500) {
			t.Errorf("%+v", e)
		}
	}
	p := programs(t, s, erika)
	if len(p) != 2 || !p[0].Active || p[1].Active || len(p[0].Days) != 2 || len(p[0].Days[0].Exercises) != 6 || len(p[0].Days[1].Exercises) != 7 {
		t.Errorf("%+v", p)
	}
	if len(exercises(t, s, otto)) != 0 {
		t.Error("Vorlage darf nur den eigenen Benutzer betreffen")
	}
}

func TestUserDeletionRemovesTraining(t *testing.T) {
	s, ctx := gym(t), t.Context()
	ok(t, s.SaveWorkout(ctx, erika, workout(100, "2030-01-07", 1, 10), noon))
	ok(t, s.SaveCardio(ctx, erika, Cardio{ID: uid(300), Type: "run", Date: "2030-01-07", DurationS: new(60), CreatedAt: noon}))
	ok(t, s.SaveWeight(ctx, erika, Weight{Date: "2030-01-07", WeightG: 80000}))
	if _, err := s.db.Exec(`DELETE FROM user WHERE id = ?`, erika); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"exercise", "exercise_muscle", "program", "program_day", "program_exercise", "workout", "workout_exercise", "workout_set", "cardio", "body_weight"} {
		var n int
		if err := s.db.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s: %d Zeilen übrig, %v", table, n, err)
		}
	}
}
