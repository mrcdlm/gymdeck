package api

import (
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mrcdlm/gymdeck/internal/auth"
	"github.com/mrcdlm/gymdeck/internal/store"
	"github.com/mrcdlm/gymdeck/internal/training"
)

// trainer enthält Übungen, Programme und Trainings.
type trainer struct {
	accounts
	db  *store.Store
	now func() time.Time
}

// recentWorkouts liegen auf dem Gerät, ältere lädt die Liste nach.
const recentWorkouts = 20

func (t trainer) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/training", t.user(t.overview))
	mux.HandleFunc("PUT /api/exercises/{id}", t.user(t.saveExercise))
	mux.HandleFunc("PUT /api/exercises/{id}/settings", t.user(t.saveSettings))
	mux.HandleFunc("DELETE /api/exercises/{id}", t.user(t.deleteExercise))
	mux.HandleFunc("POST /api/programs/template", t.user(t.addTemplate))
	mux.HandleFunc("PUT /api/programs/{id}", t.user(t.saveProgram))
	mux.HandleFunc("DELETE /api/programs/{id}", t.user(t.deleteProgram))
	mux.HandleFunc("POST /api/programs/{id}/activate", t.user(t.activateProgram))
	mux.HandleFunc("GET /api/workouts", t.user(t.workouts))
	mux.HandleFunc("PUT /api/workouts/{id}", t.user(t.saveWorkout))
	mux.HandleFunc("GET /api/workouts/{id}/summary", t.user(t.summary))
}

type goalJSON struct {
	WeightG int   `json:"weightG"`
	Values  []int `json:"values"` // leer = ganzer Bereich
	New     bool  `json:"new"`
	Raised  bool  `json:"raised"`
	Lowered bool  `json:"lowered"` // Stillstand, neu aufbauen
}

type lastJSON struct {
	Date string        `json:"date"`
	Sets []lastSetJSON `json:"sets"`
}

type lastSetJSON struct {
	WeightG int `json:"weightG"`
	Value   int `json:"value"`
}

// overview liefert alles, was das Gerät für ein Training ohne Empfang braucht.
func (t trainer) overview(w http.ResponseWriter, r *http.Request, l login) {
	ctx, user := r.Context(), l.user.ID
	exercises, err1 := t.db.Exercises(ctx, user)
	programs, err2 := t.db.Programs(ctx, user)
	workouts, err3 := t.db.Workouts(ctx, user, recentWorkouts, 0)
	if err := errors.Join(err1, err2, err3); err != nil {
		t.fail(w, r, err)
		return
	}
	last, goals, next := map[string]lastJSON{}, map[string]goalJSON{}, ""
	history := map[string][][]training.Set{}
	byID := map[string]store.Exercise{}
	for _, e := range exercises {
		byID[e.ID] = e
		found, err := t.db.LastSets(ctx, user, e.ID, t.now(), training.HistoryLen)
		if err != nil {
			t.fail(w, r, err)
			return
		}
		if len(found) == 0 {
			continue
		}
		for _, f := range found {
			history[e.ID] = append(history[e.ID], f.Sets)
		}
		out := lastJSON{Date: found[0].Date}
		for _, s := range found[0].Sets {
			out.Sets = append(out.Sets, lastSetJSON{s.WeightG, s.Value})
		}
		last[e.ID] = out
	}
	goal := func(p store.Plan) goalJSON {
		x := byID[p.ExerciseID]
		g := training.Next(x.Kind, x.StepG, training.Target{Sets: p.Sets, Min: p.Min, Max: p.Max}, history[p.ExerciseID]...)
		return goalJSON{g.WeightG, append([]int{}, g.Values...), g.New, g.Raised, g.Lowered}
	}
	// Auch ein laufendes Training bekommt Ziele. So kann man es auf einem anderen Gerät fortsetzen.
	for _, x := range workouts {
		if !x.Running(t.now()) {
			continue
		}
		for _, e := range x.Exercises {
			goals[e.ID] = goal(e.Plan)
		}
	}
	for _, p := range programs {
		if !p.Active {
			continue
		}
		var days []training.Day
		for _, d := range p.Days {
			days = append(days, training.Day{ID: d.ID, Weekday: d.Weekday})
			for _, e := range d.Exercises {
				goals[e.ID] = goal(e.Plan)
			}
		}
		lastDay, date, err := t.db.LastDay(ctx, user, p.ID)
		if err != nil {
			t.fail(w, r, err)
			return
		}
		today := t.now().In(training.Berlin)
		next = training.NextDay(p.Schedule, days, lastDay, (int(today.Weekday())+6)%7+1, date == today.Format(time.DateOnly))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"muscles": training.Muscles, "exercises": exercises, "programs": programs, "workouts": workouts,
		"last": last, "goals": goals, "nextDayId": next,
	})
}

func (t trainer) workouts(w http.ResponseWriter, r *http.Request, l login) {
	offset, err := strconv.Atoi(r.FormValue("offset"))
	if err != nil || offset < 0 {
		writeError(w, http.StatusBadRequest, "Ungültige Anfrage")
		return
	}
	list, err := t.db.Workouts(r.Context(), l.user.ID, recentWorkouts, offset)
	if err != nil {
		t.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (t trainer) saveExercise(w http.ResponseWriter, r *http.Request, l login) {
	var e store.Exercise
	if !readJSON(w, r, &e) {
		return
	}
	e.ID = r.PathValue("id")
	e.Name = strings.TrimSpace(e.Name)
	c := &check{}
	c.id(e.ID)
	c.text("Name der Übung", e.Name, 1, 80)
	c.that(e.Kind.Valid(), "Unbekannte Satzart")
	c.number("Gewichtsstufe", e.StepG, 0, 100_000)
	for _, m := range e.Muscles {
		c.that(slices.Contains(training.Muscles, m), "Unbekannte Muskelgruppe")
	}
	c.settings(e.Settings)
	if c.failed(w) {
		return
	}
	t.done(w, r, t.db.SaveExercise(r.Context(), l.user.ID, e, t.now()))
}

// saveSettings ist ein eigener Weg, damit das Gerät nur die Einstellungen schickt und sonst nichts überschreibt.
func (t trainer) saveSettings(w http.ResponseWriter, r *http.Request, l login) {
	var in struct {
		Settings []store.Setting `json:"settings"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	c := &check{}
	c.settings(in.Settings)
	if c.failed(w) {
		return
	}
	t.done(w, r, t.db.SaveSettings(r.Context(), l.user.ID, r.PathValue("id"), in.Settings))
}

func (t trainer) deleteExercise(w http.ResponseWriter, r *http.Request, l login) {
	t.done(w, r, t.db.DeleteExercise(r.Context(), l.user.ID, r.PathValue("id")))
}

func (t trainer) addTemplate(w http.ResponseWriter, r *http.Request, l login) {
	t.done(w, r, t.db.AddTemplate(r.Context(), l.user.ID, auth.NewID, t.now()))
}

func (t trainer) saveProgram(w http.ResponseWriter, r *http.Request, l login) {
	var p store.Program
	if !readJSON(w, r, &p) {
		return
	}
	p.ID = r.PathValue("id")
	p.Name = strings.TrimSpace(p.Name)
	c := &check{}
	c.id(p.ID)
	c.text("Name des Programms", p.Name, 1, 80)
	c.that(p.Schedule.Valid(), "Unbekannte Reihenfolge")
	c.that(len(p.Days) <= 30, "Höchstens 30 Einheiten je Programm")
	for i := range p.Days {
		d := &p.Days[i]
		d.Name = strings.TrimSpace(d.Name)
		c.id(d.ID)
		c.text("Name der Einheit", d.Name, 1, 80)
		c.number("Wochentag", d.Weekday, 0, 7)
		c.that(len(d.Exercises) <= 50, "Höchstens 50 Übungen je Einheit")
		for _, e := range d.Exercises {
			c.id(e.ID)
			c.plan(e.Plan)
		}
	}
	if c.failed(w) {
		return
	}
	t.done(w, r, t.db.SaveProgram(r.Context(), l.user.ID, p, t.now()))
}

func (t trainer) deleteProgram(w http.ResponseWriter, r *http.Request, l login) {
	t.done(w, r, t.db.DeleteProgram(r.Context(), l.user.ID, r.PathValue("id")))
}

func (t trainer) activateProgram(w http.ResponseWriter, r *http.Request, l login) {
	t.done(w, r, t.db.ActivateProgram(r.Context(), l.user.ID, r.PathValue("id")))
}

func (t trainer) saveWorkout(w http.ResponseWriter, r *http.Request, l login) {
	var x store.Workout
	if !readJSON(w, r, &x) {
		return
	}
	x.ID = r.PathValue("id")
	c := &check{}
	c.id(x.ID)
	if x.DayID != "" {
		c.id(x.DayID)
	}
	c.text("Name der Einheit", x.DayName, 1, 80)
	c.text("Notiz", x.Note, 0, 2000)
	_, err := time.Parse(time.DateOnly, x.Date)
	c.that(err == nil, "Ungültiges Datum")
	for _, at := range []*time.Time{x.StartedAt, x.EndedAt} {
		c.that(at == nil || training.Storable(*at), "Ungültige Uhrzeit")
	}
	c.that(x.StartedAt == nil || x.EndedAt == nil || !x.EndedAt.Before(*x.StartedAt), "Das Ende liegt vor dem Beginn")
	c.that(len(x.Exercises) <= 100, "Höchstens 100 Übungen je Training")

	// Geht die Uhr eines Geräts vor, dürfen seine Änderungen nicht dauerhaft gewinnen.
	now := t.now().UnixMilli()
	x.ChangedAt = min(x.ChangedAt, now)
	for i := range x.Exercises {
		e := &x.Exercises[i]
		e.ChangedAt = min(e.ChangedAt, now)
		c.id(e.ID)
		c.plan(e.Plan)
		c.that(len(e.Done) <= 100, "Höchstens 100 Sätze je Übung")
		for j := range e.Done {
			s := &e.Done[j]
			s.ChangedAt = min(s.ChangedAt, now)
			c.id(s.ID)
			c.number("Gewicht", s.WeightG, 0, 2_000_000)
			c.number("Wiederholungen oder Sekunden", s.Value, 0, 100_000)
		}
	}
	if c.failed(w) {
		return
	}
	t.done(w, r, t.db.SaveWorkout(r.Context(), l.user.ID, x, t.now()))
}

// check sammelt den ersten Fehler in den Eingaben.
type check struct{ problem string }

var uuid = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

func (c *check) that(ok bool, problem string) {
	if !ok && c.problem == "" {
		c.problem = problem
	}
}

func (c *check) id(id string) { c.that(uuid.MatchString(id), "Ungültige ID") }

func (c *check) text(what, s string, shortest, longest int) {
	n := utf8.RuneCountInString(s)
	c.that(n >= shortest, what+" fehlt")
	c.that(n <= longest, what+" ist zu lang")
	c.that(!strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) && r != '\n' }), what+" enthält ungültige Zeichen")
}

func (c *check) number(what string, n, low, high int) {
	c.that(n >= low && n <= high, what+" muss zwischen "+strconv.Itoa(low)+" und "+strconv.Itoa(high)+" liegen")
}

func (c *check) plan(p store.Plan) {
	c.id(p.ExerciseID)
	c.number("Zahl der Sätze", p.Sets, 1, 20)
	c.number("Untergrenze", p.Min, 1, 3600)
	c.number("Obergrenze", p.Max, 1, 3600)
	c.that(p.Min <= p.Max, "Die Untergrenze liegt über der Obergrenze")
	c.number("Pause", p.RestS, 0, 3600)
	c.number("Supersatz", p.Superset, 0, 50)
	c.text("Notiz", p.Note, 0, 500)
}

// settings entfernt auch Leerzeichen am Rand.
func (c *check) settings(list []store.Setting) {
	c.that(len(list) <= store.MaxSettings, "Höchstens "+strconv.Itoa(store.MaxSettings)+" Einstellungen je Übung")
	for i := range list {
		x := &list[i]
		x.Name, x.Value = strings.TrimSpace(x.Name), strings.TrimSpace(x.Value)
		c.text("Name der Einstellung", x.Name, 1, 40)
		c.text("Wert der Einstellung", x.Value, 0, 40)
	}
}

func (c *check) failed(w http.ResponseWriter) bool {
	if c.problem != "" {
		writeError(w, http.StatusUnprocessableEntity, c.problem)
	}
	return c.problem != ""
}
