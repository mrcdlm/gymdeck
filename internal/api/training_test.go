package api

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mrcdlm/gymdeck/internal/store"
	"github.com/mrcdlm/gymdeck/internal/training"
)

func uid(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

type overviewJSON struct {
	Muscles   []string
	Exercises []store.Exercise
	Programs  []store.Program
	Workouts  []store.Workout
	Last      map[string]lastJSON
	Goals     map[string]goalJSON
	NextDayID string
}

func (d *device) overview() overviewJSON {
	d.t.Helper()
	b, _ := json.Marshal(d.do("GET", "/api/training", "", 200))
	var out overviewJSON
	if err := json.Unmarshal(b, &out); err != nil {
		d.t.Fatal(err)
	}
	return out
}

func (d *device) put(path string, v any, want int) map[string]any {
	d.t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		d.t.Fatal(err)
	}
	return d.do("PUT", path, string(b), want)
}

// invite legt einen zweiten Benutzer an.
func (d *device) invite(name string) *device {
	d.t.Helper()
	token := strings.TrimPrefix(d.do("POST", "/api/invites", "", 200)["path"].(string), "/einladung#")
	x := &device{app: d.app}
	x.do("POST", "/api/invite/accept", `{"token":"`+token+`","name":"`+name+`","password":"`+password+`"}`, 200)
	return x
}

// train ist ein Training der ersten Einheit: erste Übung mit 80 kg und einem Satz je Wert.
func train(o overviewJSON, id int, date string, at int64, values ...int) store.Workout {
	day := o.Programs[0].Days[0]
	e := store.WorkoutExercise{ID: uid(id + 1), Plan: day.Exercises[0].Plan, ChangedAt: at}
	for i, v := range values {
		e.Done = append(e.Done, store.WorkoutSet{ID: uid(id + 10 + i), WeightG: 80000, Value: v, ChangedAt: at})
	}
	return store.Workout{ID: uid(id), DayID: day.ID, DayName: day.Name, Date: date, ChangedAt: at, Exercises: []store.WorkoutExercise{e}}
}

func TestTrainingFlow(t *testing.T) {
	d := newApp(t).setup()

	// Ein neues Konto ist leer: Die Vorlage kommt nur auf Wunsch. Listen sind leer, nicht null.
	raw := d.do("GET", "/api/training", "", 200)
	for _, k := range []string{"exercises", "programs", "workouts"} {
		if list, ok := raw[k].([]any); !ok || len(list) != 0 {
			t.Errorf("%s: %v", k, raw[k])
		}
	}
	d.do("POST", "/api/programs/template", "", 204)
	o := d.overview()
	a, b := o.Programs[0].Days[0], o.Programs[0].Days[1]
	first := a.Exercises[0]
	if len(o.Muscles) != 12 || len(o.Exercises) != 14 || o.NextDayID != a.ID || len(o.Goals) != 13 || !o.Goals[first.ID].New || len(o.Last) != 0 {
		t.Fatalf("%+v", o)
	}

	// Beispiel aus der Spezifikation: 80 kg 12/11/9 ergibt 80 kg 12/12/10, danach ist die andere Einheit dran.
	w := train(o, 100, "2026-01-05", 1, 12, 11, 9)
	d.put("/api/workouts/"+w.ID, w, 204)
	d.put("/api/workouts/"+w.ID, w, 204)
	o = d.overview()
	if g := o.Goals[first.ID]; !reflect.DeepEqual(g, goalJSON{WeightG: 80000, Values: []int{12, 12, 10}}) {
		t.Errorf("Ziel: %+v", g)
	}
	if l := o.Last[first.ExerciseID]; l.Date != "2026-01-05" || !reflect.DeepEqual(l.Sets, []lastSetJSON{{80000, 12}, {80000, 11}, {80000, 9}}) {
		t.Errorf("letztes Mal: %+v", l)
	}
	if len(o.Workouts) != 1 || o.NextDayID != b.ID {
		t.Errorf("%d Trainings, als Nächstes %s", len(o.Workouts), o.NextDayID)
	}

	w = train(o, 200, "2026-01-07", 1, 12, 12, 12)
	d.put("/api/workouts/"+w.ID, w, 204)
	if g := d.overview().Goals[first.ID]; !reflect.DeepEqual(g, goalJSON{WeightG: 85000, Values: []int{}, Raised: true}) {
		t.Errorf("Ziel nach 12/12/12: %+v", g)
	}

	// Während eines Trainings bleiben die Ziele stehen, auch für seine eigenen Übungen.
	start := time.Now().Add(-time.Minute)
	w = train(o, 300, "2026-01-09", 1, 6)
	w.StartedAt = &start
	d.put("/api/workouts/"+w.ID, w, 204)
	o = d.overview()
	for _, id := range []string{first.ID, w.Exercises[0].ID} {
		if g := o.Goals[id]; g.WeightG != 85000 || !g.Raised {
			t.Errorf("Ziel während des Trainings: %+v", g)
		}
	}
}

func TestSettings(t *testing.T) {
	d := newApp(t).setup()
	e := store.Exercise{ID: uid(1), Name: "Erfundene Übung", Kind: "weight", StepG: 2500, Muscles: []string{"Waden"}}
	check := func(want ...store.Setting) {
		t.Helper()
		if got := d.overview().Exercises[0]; !reflect.DeepEqual(got.Settings, append([]store.Setting{}, want...)) || got.StepG != 2500 {
			t.Errorf("%+v, erwartet %+v", got, want)
		}
	}
	d.put("/api/exercises/"+e.ID, e, 204)
	check()
	path := "/api/exercises/" + e.ID + "/settings"
	d.do("PUT", path, `{"settings":[{"name":" Sitzhöhe ","value":"4"},{"name":"Füße eng","value":""}]}`, 204)
	want := []store.Setting{{Name: "Sitzhöhe", Value: "4"}, {Name: "Füße eng"}}
	check(want...)
	// Ein älteres Gerät kennt die Einstellungen nicht und darf sie nicht löschen.
	d.do("PUT", "/api/exercises/"+e.ID, `{"name":"Erfundene Übung","kind":"weight","stepG":2500,"muscles":[],"archived":false}`, 204)
	check(want...)
	d.do("PUT", path, `{"settings":[{"name":"","value":"4"}]}`, 422)
	d.do("PUT", "/api/exercises/"+uid(9)+"/settings", `{"settings":[]}`, 404)
	check(want...)
	d.do("PUT", path, `{"settings":[]}`, 204)
	check()
}

func TestStuckGoalAndSummary(t *testing.T) {
	d := newApp(t).setup()
	d.do("POST", "/api/programs/template", "", 204)
	o := d.overview()
	first := o.Programs[0].Days[0].Exercises[0]
	for i, day := range []string{"05", "07", "09", "12"} {
		if g := d.overview().Goals[first.ID]; g.Lowered {
			t.Errorf("zu früh gesenkt: %+v", g)
		}
		w := train(o, 100*(i+1), "2026-01-"+day, 1, 10, 9, 8)
		d.put("/api/workouts/"+w.ID, w, 204)
	}
	if g := d.overview().Goals[first.ID]; !reflect.DeepEqual(g, goalJSON{WeightG: 70000, Values: []int{}, Lowered: true}) {
		t.Errorf("Ziel bei Stillstand: %+v", g)
	}

	w := train(o, 500, "2026-01-14", 1, 12, 9, 8)
	d.put("/api/workouts/"+w.ID, w, 204)
	b, _ := json.Marshal(d.do("GET", "/api/workouts/"+w.ID+"/summary", "", 200))
	var s training.Summary
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	if s.Sets != 3 || s.VolumeG != 80000*29 || s.Previous == nil || s.Previous.Date != "2026-01-12" || s.Previous.ChangeG != 160000 ||
		len(s.Records) != 1 || s.Records[0].ExerciseID != first.ExerciseID || s.Records[0].Score != 112000 || s.Records[0].Before != 106667 {
		t.Errorf("%s", b)
	}
	d.do("GET", "/api/workouts/"+uid(999)+"/summary", "", 404)
}

func TestTrainingOfOthersIsNotFound(t *testing.T) {
	d := newApp(t).setup()
	other := d.invite("Max")
	d.do("POST", "/api/programs/template", "", 204)
	other.do("POST", "/api/programs/template", "", 204)
	o := d.overview()
	w := train(o, 100, "2026-01-05", 1, 12)
	d.put("/api/workouts/"+w.ID, w, 204)
	before := d.overview()

	p, e := o.Programs[0], o.Exercises[0]
	other.put("/api/exercises/"+e.ID, e, 404)
	other.do("DELETE", "/api/exercises/"+e.ID, "", 404)
	other.do("PUT", "/api/exercises/"+e.ID+"/settings", `{"settings":[{"name":"Sitz","value":"9"}]}`, 404)
	other.do("GET", "/api/workouts/"+w.ID+"/summary", "", 404)
	other.put("/api/programs/"+p.ID, p, 404)
	other.do("POST", "/api/programs/"+p.ID+"/activate", "", 404)
	other.do("DELETE", "/api/programs/"+p.ID, "", 404)
	w = train(other.overview(), 100, "2026-01-05", 2, 1)
	other.put("/api/workouts/"+w.ID, w, 404)

	if after := d.overview(); !reflect.DeepEqual(before, after) {
		t.Errorf("Daten verändert:\n%+v\n%+v", before, after)
	}
	if o := other.overview(); len(o.Workouts) != 0 || !o.Programs[0].Active {
		t.Errorf("%+v", o)
	}
}

// Geht die Uhr eines Geräts vor, darf ein anderes seine Einträge danach trotzdem korrigieren.
func TestFastClockDoesNotWinForever(t *testing.T) {
	d := newApp(t).setup()
	d.do("POST", "/api/programs/template", "", 204)
	o := d.overview()
	w := train(o, 100, "2026-01-05", time.Now().AddDate(1, 0, 0).UnixMilli(), 5)
	w.Note = "falsche Uhr"
	d.put("/api/workouts/"+w.ID, w, 204)

	w = train(o, 100, "2026-01-05", time.Now().UnixMilli(), 6)
	w.Note, w.Exercises[0].Sets = "richtige Uhr", 4
	d.put("/api/workouts/"+w.ID, w, 204)
	got := d.overview().Workouts[0]
	if got.Note != "richtige Uhr" || got.Exercises[0].Sets != 4 || got.Exercises[0].Done[0].Value != 6 {
		t.Errorf("%+v", got)
	}
}

func TestTrainingInputIsChecked(t *testing.T) {
	d := newApp(t).setup()
	d.do("POST", "/api/programs/template", "", 204)
	o := d.overview()

	workout := func(change func(*store.Workout)) {
		t.Helper()
		w := train(o, 100, "2026-01-05", 1, 10)
		change(&w)
		d.put("/api/workouts/"+w.ID, w, 422)
	}
	start := time.Date(2026, 1, 5, 18, 0, 0, 0, time.UTC)
	end := start.Add(-time.Minute)
	workout(func(w *store.Workout) { w.ID = "x" })
	workout(func(w *store.Workout) { w.DayID = "x" })
	workout(func(w *store.Workout) { w.DayName = "" })
	workout(func(w *store.Workout) { w.Date = "05.01.2026" })
	workout(func(w *store.Workout) { w.Date = "2026-02-30" })
	workout(func(w *store.Workout) { w.StartedAt, w.EndedAt = &start, &end })
	// Ein Jahr mit fünf Stellen ließe sich nicht mehr lesen.
	far := time.Date(9999, 12, 31, 23, 59, 0, 0, time.FixedZone("", -12*60*60))
	workout(func(w *store.Workout) { w.StartedAt = &far })
	workout(func(w *store.Workout) { w.EndedAt = &far })
	workout(func(w *store.Workout) { w.Note = strings.Repeat("ü", 2001) })
	workout(func(w *store.Workout) { w.Exercises[0].Min = 13 })
	workout(func(w *store.Workout) { w.Exercises[0].Done[0].WeightG = -1 })
	workout(func(w *store.Workout) { w.Exercises[0].Done[0].Value = -1 })
	workout(func(w *store.Workout) {
		w.Exercises[0].Done[0].ID = strings.ToUpper("abcdef00-0000-4000-8000-000000000000")
	})
	workout(func(w *store.Workout) { w.Exercises[0].Done = make([]store.WorkoutSet, 101) })

	exercise := func(want int, change func(*store.Exercise)) {
		t.Helper()
		e := store.Exercise{ID: uid(1), Name: "Erfundene Übung", Kind: "weight", StepG: 2500, Muscles: []string{"Waden"}}
		change(&e)
		d.put("/api/exercises/"+e.ID, e, want)
	}
	exercise(422, func(e *store.Exercise) { e.Name = "  " })
	exercise(422, func(e *store.Exercise) { e.Name = "a\x00b" })
	exercise(422, func(e *store.Exercise) { e.Kind = "strecke" })
	exercise(422, func(e *store.Exercise) { e.StepG = -1 })
	exercise(422, func(e *store.Exercise) { e.Muscles = []string{"Nase"} })
	exercise(409, func(e *store.Exercise) { e.Name = " beinpresse " })
	exercise(422, func(e *store.Exercise) { e.Settings = []store.Setting{{Name: " ", Value: "4"}} })
	exercise(422, func(e *store.Exercise) { e.Settings = []store.Setting{{Name: "Sitz", Value: strings.Repeat("4", 41)}} })
	exercise(422, func(e *store.Exercise) { e.Settings = make([]store.Setting, store.MaxSettings+1) })
	exercise(204, func(*store.Exercise) {})
	d.do("DELETE", "/api/exercises/"+o.Programs[0].Days[0].Exercises[0].ExerciseID, "", 409)

	program := func(change func(*store.Program)) {
		t.Helper()
		p := d.overview().Programs[0]
		change(&p)
		d.put("/api/programs/"+p.ID, p, 422)
	}
	program(func(p *store.Program) { p.Name = "" })
	program(func(p *store.Program) { p.Schedule = "täglich" })
	program(func(p *store.Program) { p.Days[0].Weekday = 8 })
	program(func(p *store.Program) { p.Days[0].Exercises[0].Sets = 0 })
	program(func(p *store.Program) { p.Days[0].Exercises[0].RestS = -1 })

	d.do("GET", "/api/workouts", "", 400)
	d.do("GET", "/api/workouts?offset=-1", "", 400)
}

func TestOlderWorkoutsArePaged(t *testing.T) {
	d := newApp(t).setup()
	d.do("POST", "/api/programs/template", "", 204)
	o := d.overview()
	for i := range recentWorkouts + 2 {
		w := train(o, 1000*(i+1), fmt.Sprintf("2026-01-%02d", i+1), 1, 10)
		d.put("/api/workouts/"+w.ID, w, 204)
	}
	if got := d.overview().Workouts; len(got) != recentWorkouts || got[0].Date != "2026-01-22" {
		t.Errorf("%d Trainings, neuestes %s", len(got), got[0].Date)
	}
	r := httptest.NewRequest("GET", fmt.Sprintf("/api/workouts?offset=%d", recentWorkouts), nil)
	r.AddCookie(d.cookie)
	rec := httptest.NewRecorder()
	d.h.ServeHTTP(rec, r)
	var rest []store.Workout
	if err := json.Unmarshal(rec.Body.Bytes(), &rest); err != nil || len(rest) != 2 || rest[1].Date != "2026-01-01" {
		t.Errorf("%v %+v", err, rest)
	}
}

func TestTrainingStaysOutOfLog(t *testing.T) {
	d := newApp(t).setup()
	d.do("POST", "/api/programs/template", "", 204)
	w := train(d.overview(), 100, "2026-01-05", 1, 10)
	w.Note, w.Exercises[0].Done[0].WeightG = "erfundene-notiz", 87654
	d.put("/api/workouts/"+w.ID, w, 204)
	w.Exercises[0].ExerciseID = uid(999)
	d.put("/api/workouts/"+w.ID, w, 404)
	if s := d.log.String(); strings.Contains(s, "erfundene-notiz") || strings.Contains(s, "87654") {
		t.Errorf("Trainingsdaten im Log:\n%s", s)
	}
}
