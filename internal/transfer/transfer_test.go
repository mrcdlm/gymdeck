package transfer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mrcdlm/gymdeck/internal/store"
	"github.com/mrcdlm/gymdeck/internal/training"
)

var now = time.Date(2030, 1, 20, 12, 0, 0, 0, time.UTC)

func uid(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

func nobody([]string) (map[string]bool, error) { return nil, nil }

const example = `{
  "format": "gymdeck",
  "version": 1,
  "workouts": [
    {
      "date": "2030-01-05",
      "program_day": "Plan A",
      "note": "Beispielwerte",
      "exercises": [
        {
          "name": "Beinpresse",
          "sets": [
            { "kg": 20, "reps": 15, "warmup": true },
            { "kg": 52.5, "reps": 12 },
            { "kg": 52.5, "reps": 10 }
          ]
        },
        { "name": "Plank", "sets": [{ "seconds": 45 }] }
      ]
    }
  ],
  "cardio": [{ "date": "2030-01-06", "type": "run", "duration_min": 30.5, "distance_km": 5.2 }],
  "body_weight": [{ "date": "2030-01-07", "kg": 80.4 }],
  "schlaf": [{}]
}`

// state ist ein Konto mit Beinpresse im aktiven Plan A.
func state() store.State {
	plan := store.Plan{ExerciseID: uid(1), Sets: 3, Min: 8, Max: 12, RestS: 90}
	return store.State{
		Exercises: []store.Exercise{{ID: uid(1), Name: "Beinpresse", Kind: training.KindWeight, StepG: 5000, Muscles: []string{"Gesäß"}, Settings: []store.Setting{}}},
		Programs: []store.Program{{ID: uid(10), Name: "Ganzkörper", Schedule: training.ScheduleRotation, Active: true, Days: []store.ProgramDay{
			{ID: uid(11), Name: "Plan A", Exercises: []store.ProgramExercise{{ID: uid(12), Plan: plan}}}}}},
	}
}

func build(t *testing.T, file string, s store.State, mapping map[string]string) (Preview, *Import) {
	t.Helper()
	p, all, err := Build(Parse([]byte(file), now), "erika", s, nobody, mapping, now)
	if err != nil {
		t.Fatal(err)
	}
	return p, all
}

// choose nimmt alles außer schon Vorhandenem.
func choose(t *testing.T, p Preview, all *Import) *store.Changes {
	t.Helper()
	if len(p.Problems) > 0 {
		t.Fatal(p.Problems)
	}
	pick := map[string]Status{}
	for _, w := range p.Entries {
		if w.Status != StatusSame {
			pick[w.Key] = w.Status
		}
	}
	c, ok := all.Select(true, pick)
	if !ok {
		t.Fatal("Auswahl passt nicht zur Vorschau")
	}
	return c
}

// apply macht im Speicher, was die Datenbank beim Import tut.
func apply(s store.State, c *store.Changes) store.State {
	s.Exercises = append(s.Exercises, c.Exercises...)
	s.Programs = append(s.Programs, c.Programs...)
	for _, w := range c.Workouts {
		var kept []store.WorkoutExercise
		for _, e := range w.Exercises {
			if e.Removed {
				continue
			}
			var sets []store.WorkoutSet
			for _, x := range e.Done {
				if !x.Deleted {
					sets = append(sets, x)
				}
			}
			e.Done = sets
			kept = append(kept, e)
		}
		w.Exercises = kept
		replaced := false
		for i := range s.Workouts {
			if s.Workouts[i].ID == w.ID {
				s.Workouts[i], replaced = w, true
			}
		}
		if !replaced {
			s.Workouts = append(s.Workouts, w)
		}
	}
	for _, x := range c.Cardio {
		if i := slices.IndexFunc(s.Cardio, func(o store.Cardio) bool { return o.ID == x.ID }); i >= 0 {
			s.Cardio[i] = x
		} else {
			s.Cardio = append(s.Cardio, x)
		}
	}
	for _, x := range c.Weights {
		if i := slices.IndexFunc(s.Weights, func(o store.Weight) bool { return o.Date == x.Date }); i >= 0 {
			s.Weights[i] = x
		} else {
			s.Weights = append(s.Weights, x)
		}
	}
	return s
}

func TestImportByHand(t *testing.T) {
	p, all := build(t, example, state(), nil)
	if len(p.Notes) != 1 || !strings.Contains(p.Notes[0], `"schlaf"`) {
		t.Errorf("Hinweise: %v", p.Notes)
	}
	if want := []Unknown{{Name: "Plank", Kind: training.KindTime, Workouts: 1}}; !reflect.DeepEqual(p.Unknown, want) {
		t.Errorf("unbekannt: %v", p.Unknown)
	}
	c := choose(t, p, all)
	w := c.Workouts[0]
	if w.DayID != uid(11) || w.Date != "2030-01-05" || w.Note != "Beispielwerte" || w.StartedAt != nil || w.Source != "import" {
		t.Errorf("Training: %+v", w)
	}
	// Die Vorgabe kommt aus dem Plan, sonst aus dem Trainierten.
	press, plank := w.Exercises[0], w.Exercises[1]
	if press.Plan != state().Programs[0].Days[0].Exercises[0].Plan || plank.Min != 45 || plank.Max != 45 || plank.Sets != 1 {
		t.Errorf("Vorgaben: %+v, %+v", press.Plan, plank.Plan)
	}
	if s := press.Done; len(s) != 3 || !s[0].Warmup || s[1].WeightG != 52500 || s[1].Value != 12 || s[2].Value != 10 {
		t.Errorf("Sätze: %+v", s)
	}
	if len(c.Exercises) != 1 || c.Exercises[0].ID != plank.ExerciseID || c.Exercises[0].Kind != training.KindTime {
		t.Errorf("neue Übung: %+v", c.Exercises)
	}
	if len(c.Cardio) != 1 || *c.Cardio[0].DurationS != 1830 || *c.Cardio[0].DistanceM != 5200 || c.Cardio[0].AvgHR != nil || c.Cardio[0].Source != "import" {
		t.Errorf("Ausdauer: %+v", c.Cardio)
	}
	if want := []store.Weight{{Date: "2030-01-07", WeightG: 80400, Source: "import"}}; !reflect.DeepEqual(c.Weights, want) {
		t.Errorf("Gewicht: %+v", c.Weights)
	}
}

func TestSecondImportFindsEverything(t *testing.T) {
	csv := "date;program_day;exercise;set;kg;reps\n5.1.2030;Plan A;Beinpr.;1;52,5;12\n05.01.2030;Plan A;Beinpr.;2;50;10\n"
	for name, file := range map[string]string{"JSON": example, "CSV": csv} {
		s := state()
		p, all := build(t, file, s, map[string]string{"Beinpr.": uid(1)})
		s = apply(s, choose(t, p, all))
		s.Programs = nil // ein später geänderter Plan darf nichts daran ändern

		// Die Zuordnung ist auch ohne Angabe noch bekannt.
		p, _ = build(t, file, s, nil)
		for _, e := range p.Entries {
			if e.Status != StatusSame {
				t.Errorf("%s: %+v", name, e)
			}
		}
		if name == "CSV" && p.Unknown[0].Suggestion != uid(1) {
			t.Errorf("Vorschlag: %+v", p.Unknown)
		}
	}
}

func TestChangedAndDeleted(t *testing.T) {
	s := state()
	p, all := build(t, example, s, nil)
	s = apply(s, choose(t, p, all))

	fixed := strings.Replace(strings.Replace(example, `"reps": 10`, `"reps": 11`, 1), `{ "kg": 20, "reps": 15, "warmup": true },`, "", 1)
	fixed = strings.Replace(fixed, `,
        { "name": "Plank", "sets": [{ "seconds": 45 }] }`, "", 1)
	p, all = build(t, fixed, s, nil)
	if p.Entries[0].Status != StatusChanged {
		t.Fatal(p.Entries)
	}
	if c, ok := all.Select(true, map[string]Status{p.Entries[0].Key: StatusNew}); ok {
		t.Fatal("anderer Stand als in der Vorschau übernommen", c)
	}
	if c, ok := all.Select(true, nil); !ok || len(c.Workouts)+len(c.Cardio)+len(c.Weights) != 0 {
		t.Fatal("ohne Auswahl darf sich nichts ändern", c)
	}
	s = apply(s, choose(t, p, all))
	if e := s.Workouts[0].Exercises; len(e) != 1 || len(e[0].Done) != 2 || e[0].Done[1].Value != 11 {
		t.Fatalf("%+v", e)
	}

	s.Workouts[0].Deleted = true
	if p, _ = build(t, fixed, s, nil); p.Entries[0].Status != StatusDeleted {
		t.Fatal(p.Entries)
	}
}

func TestSameDayIsMarked(t *testing.T) {
	s := state()
	s.Workouts = []store.Workout{{ID: uid(50), Date: "2030-01-05", DayName: "Plan A"}}
	if p, _ := build(t, example, s, nil); !p.Entries[0].SameDay {
		t.Error("möglicher doppelter Eintrag nicht markiert")
	}
	s.Workouts[0].Date = "2030-01-04"
	if p, _ := build(t, example, s, nil); p.Entries[0].SameDay {
		t.Error("anderer Tag markiert")
	}
}

// full ist ein Konto, in dem jede Angabe vorkommt.
func full() store.State {
	start, end := now.Add(-48*time.Hour), now.Add(-47*time.Hour)
	s := state()
	s.Exercises = append(s.Exercises,
		store.Exercise{ID: uid(2), Name: "Klimmzug", Kind: training.KindBodyweight, StepG: 1250, Muscles: []string{}, Archived: true, Settings: []store.Setting{{Name: "Griff", Value: "breit; außen"}, {Name: "ohne Schuhe"}}},
		store.Exercise{ID: uid(3), Name: "=Plank; \"lang\"", Kind: training.KindTime, StepG: 0, Muscles: []string{"Bauch"}, Settings: []store.Setting{}})
	s.Programs[0].CreatedAt = now.Add(-100 * time.Hour)
	s.Programs[0].Active = false
	s.Programs[0].Days[0].Exercises[0].Superset = 2
	s.Programs = append(s.Programs, store.Program{ID: uid(20), Name: "Zweites", Schedule: training.ScheduleWeekdays, Active: true, CreatedAt: now.Add(-90 * time.Hour),
		Days: []store.ProgramDay{{ID: uid(21), Name: "Mittwoch", Weekday: 3}}})
	plan := func(id int) store.Plan {
		return store.Plan{ExerciseID: uid(id), Sets: 2, Min: 5, Max: 60, RestS: 0, Superset: 1, Note: "ruhig"}
	}
	at := now.UnixMilli()
	s.Workouts = []store.Workout{
		{ID: uid(100), DayID: uid(11), DayName: "Früher Plan A", Date: "2030-01-18", StartedAt: &start, EndedAt: &end, Note: "erste Zeile\nzweite", Source: "manual", ChangedAt: at, CreatedAt: start,
			Exercises: []store.WorkoutExercise{
				{ID: uid(101), Plan: plan(1), ChangedAt: at, Done: []store.WorkoutSet{{ID: uid(110), WeightG: 81250, Value: 9, ChangedAt: at}, {ID: uid(111), WeightG: 0, Value: 9, Warmup: true, ChangedAt: at}}},
				{ID: uid(102), Plan: plan(2), ChangedAt: at, Done: []store.WorkoutSet{{ID: uid(112), WeightG: 2500, Value: 5, ChangedAt: at}, {ID: uid(113), Value: 6, ChangedAt: at}}},
				{ID: uid(103), Plan: plan(3), ChangedAt: at, Done: []store.WorkoutSet{{ID: uid(114), Value: 60, ChangedAt: at}}},
			}},
		{ID: uid(200), DayName: "Frei", Date: "2030-01-19", Source: "import", ChangedAt: at, CreatedAt: end},
	}
	seconds, meters, avg, max := 1987, 5003, 141, 172
	s.Cardio = []store.Cardio{
		{ID: uid(300), Type: training.CardioRun, Date: "2030-01-18", StartedAt: &start, DurationS: &seconds, DistanceM: &meters, AvgHR: &avg, MaxHR: &max, Note: "=windig; kalt", Route: []string{"_p~iF~ps|U_ulLnnqC", "????"}, Source: "manual", CreatedAt: start},
		{ID: uid(301), Type: training.CardioSwim, Date: "2030-01-19", DistanceM: &meters, Source: "import", CreatedAt: end},
	}
	s.Weights = []store.Weight{{Date: "2030-01-17", WeightG: 80450, Source: "manual"}, {Date: "2030-01-18", WeightG: 80000, Source: "import"}}
	return s
}

func exported(t *testing.T, s store.State) string {
	t.Helper()
	b, err := json.Marshal(Export(s, now))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestExportIntoEmptyAccount(t *testing.T) {
	want := full()
	file := exported(t, want)
	p, all := build(t, file, store.State{}, nil)
	got := apply(store.State{}, choose(t, p, all))
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("anderer Stand:\n%+v\n%+v", got, want)
	}
	p, all = build(t, file, got, nil)
	c := choose(t, p, all)
	if len(c.Exercises)+len(c.Programs)+len(c.Workouts)+len(c.Cardio)+len(c.Weights) != 0 {
		t.Fatalf("zweiter Import ändert etwas: %+v", c)
	}
}

// Den Export eines anderen Benutzers darf man importieren. Er bekommt eigene IDs, auch beim zweiten Mal dieselben.
func TestExportOfSomeoneElse(t *testing.T) {
	file := exported(t, full())
	taken := func(ids []string) (map[string]bool, error) {
		out := map[string]bool{}
		for _, id := range ids {
			out[id] = strings.HasPrefix(id, "00000000-")
		}
		return out, nil
	}
	p, all, err := Build(Parse([]byte(file), now), "otto", store.State{}, taken, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	s := apply(store.State{}, choose(t, p, all))
	if strings.Contains(exported(t, s), "00000000-0000") {
		t.Fatal("fremde ID übernommen")
	}
	if s.Workouts[0].DayID != s.Programs[0].Days[0].ID {
		t.Fatal("Einheit nicht mehr verknüpft")
	}
	p, _, _ = Build(Parse([]byte(file), now), "otto", s, taken, nil, now)
	for _, w := range p.Entries {
		if w.Status != StatusSame {
			t.Errorf("zweites Mal: %+v", w)
		}
	}
}

func TestCSVRoundTrip(t *testing.T) {
	var b bytes.Buffer
	s := full()
	if err := WriteWorkouts(&b, Export(s, now)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), `;"'=Plank; ""lang""";`) || !strings.Contains(b.String(), ";81,25;9;") {
		t.Fatalf("CSV: %s", b.String())
	}
	p, all := build(t, b.String(), store.State{Exercises: s.Exercises}, nil)
	c := choose(t, p, all)
	if len(p.Unknown) != 0 || len(c.Workouts) != 1 {
		t.Fatalf("%+v", p)
	}
	for i, e := range c.Workouts[0].Exercises {
		before := s.Workouts[0].Exercises[i]
		if e.ExerciseID != before.ExerciseID || len(e.Done) != len(before.Done) {
			t.Fatalf("%+v", e)
		}
		for j, x := range e.Done {
			if y := before.Done[j]; x.WeightG != y.WeightG || x.Value != y.Value || x.Warmup != y.Warmup {
				t.Errorf("Satz %+v, erwartet %+v", x, y)
			}
		}
	}
}

// Ausdauer und Gewicht als CSV: hinaus, hinein, und beim zweiten Mal ist alles schon da.
func TestBodyCSVRoundTrip(t *testing.T) {
	s := full()
	for name, write := range map[string]func(io.Writer, File) error{"Ausdauer": WriteCardio, "Gewicht": WriteWeight} {
		var b bytes.Buffer
		if err := write(&b, Export(s, now)); err != nil {
			t.Fatal(err)
		}
		p, all := build(t, b.String(), store.State{}, nil)
		c := choose(t, p, all)
		if len(p.Entries) != 2 || len(p.Notes) != 0 {
			t.Fatalf("%s: %+v", name, p)
		}
		if name == "Ausdauer" {
			x, y := c.Cardio[0], s.Cardio[0]
			if x.Type != y.Type || *x.DurationS != *y.DurationS || *x.DistanceM != *y.DistanceM || *x.AvgHR != *y.AvgHR || *x.MaxHR != *y.MaxHR || x.Note != y.Note {
				t.Errorf("%+v", x)
			}
		} else if c.Weights[0].WeightG != 80450 {
			t.Errorf("%+v", c.Weights)
		}
		p, _ = build(t, b.String(), apply(store.State{}, c), nil)
		for _, e := range p.Entries {
			if e.Status != StatusSame {
				t.Errorf("%s, zweites Mal: %+v", name, e)
			}
		}
	}
}

// Von Hand geschriebene Tabellen: deutsche Arten, Dauer auch als Uhrzeit.
func TestCardioByHand(t *testing.T) {
	file := "date;type;duration_min;distance_km\n5.1.2030;Laufband;32:30;5,2\n5.1.2030;Rad;1:05:00;\n6.1.2030;Laufen;;10\n5.1.2030;laufband;10,5;\n"
	p, all := build(t, file, store.State{}, nil)
	c := choose(t, p, all).Cardio
	if len(c) != 4 || c[0].Type != training.CardioTreadmill || *c[0].DurationS != 1950 || *c[0].DistanceM != 5200 ||
		c[1].Type != training.CardioBike || *c[1].DurationS != 3900 || c[1].DistanceM != nil || c[2].DurationS != nil || *c[3].DurationS != 630 || c[0].ID == c[3].ID {
		t.Fatalf("%+v", c)
	}
}

func TestBodyStatus(t *testing.T) {
	s := full()
	file := `{"format":"gymdeck","version":1,"cardio":[{"id":"` + uid(300) + `","date":"2030-01-18","type":"run","duration_min":40},{"date":"2030-01-19","type":"swim","distance_km":1}],
"body_weight":[{"date":"2030-01-17","kg":79},{"date":"2030-01-18","kg":80},{"date":"2030-01-19","kg":81}]}`
	statuses := func() (out []Status) {
		p, _ := build(t, file, s, nil)
		for _, e := range p.Entries {
			out = append(out, e.Status)
		}
		return out
	}
	p, all := build(t, file, s, nil)
	if want := []Status{StatusChanged, StatusNew, StatusChanged, StatusSame, StatusNew}; !reflect.DeepEqual(statuses(), want) || p.Entries[0].SameDay || !p.Entries[1].SameDay {
		t.Fatalf("%+v", p.Entries)
	}
	// Was in der Datei fehlt, bleibt. Der Abgleich mit der Vorschau gilt auch hier.
	if c, ok := all.Select(false, map[string]Status{uid(300): StatusChanged}); !ok || *c.Cardio[0].DurationS != 2400 || *c.Cardio[0].AvgHR != 141 || len(c.Weights) != 0 {
		t.Fatalf("%+v", c)
	}
	for _, stale := range []map[string]Status{{uid(300): StatusNew}, {"2030-01-17": StatusNew}, {"2030-01-01": StatusNew}} {
		if _, ok := all.Select(false, stale); ok {
			t.Errorf("%v angenommen", stale)
		}
	}
	s.Cardio[0].Deleted, s.Weights[0].Deleted = true, true
	if got := statuses(); got[0] != StatusDeleted || got[2] != StatusDeleted {
		t.Fatal(got)
	}
}

func TestTimes(t *testing.T) {
	file := func(extra string) string {
		return `{"format":"gymdeck","version":1,"workouts":[{"date":"2030-01-05",` + extra + `"exercises":[{"name":"Beinpresse","sets":[{"kg":50,"reps":8}]}]}]}`
	}
	p, all := build(t, file(`"start":"18:30","duration_min":62.5,`), state(), nil)
	w := choose(t, p, all).Workouts[0]
	if start := time.Date(2030, 1, 5, 17, 30, 0, 0, time.UTC); !w.StartedAt.Equal(start) || !w.EndedAt.Equal(start.Add(62*time.Minute+30*time.Second)) || w.DayName != "Training" {
		t.Errorf("%v bis %v", w.StartedAt, w.EndedAt)
	}
	if p, _ = build(t, file(`"duration_min":60,`), state(), nil); len(p.Notes) != 1 || len(p.Problems) != 0 {
		t.Errorf("Dauer ohne Beginn: %+v", p)
	}
}

func TestProblemsHaveLines(t *testing.T) {
	head := "{\n \"format\": \"gymdeck\", \"version\": 1,\n \"workouts\": [\n"
	set := func(s string) string {
		return head + `{"date":"2030-01-05","exercises":[{"name":"Beinpresse","sets":[` + s + `]}]}` + "\n]}"
	}
	for _, c := range []struct {
		name, file string
		line       int
		text       string
	}{
		{"leer", " \n", 0, "leer"},
		{"kein UTF-8", "date;exercise;reps\n2030-01-05;R\xfccken;8", 0, "UTF-8"},
		{"abgeschnitten", head + `{"date":`, 4, "gültiges JSON"},
		{"Rest", example + "x", strings.Count(example, "\n") + 1, "Hinter dem Ende"},
		{"fremdes JSON", `{"a":1}`, 0, "keine Datei für gymdeck"},
		{"neuere Fassung", `{"format":"gymdeck","version":2}`, 0, "Version 1"},
		{"keine Liste", `{"format":"gymdeck","version":1,` + "\n" + `"workouts":{}}`, 2, "Liste"},
		{"doppelter Bereich", `{"workouts":[],` + "\n" + `"workouts":[]}`, 2, "doppelt"},
		{"Tippfehler", set(`{"kg":50,"rep":8}`), 4, `"rep"`},
		{"falsche Form", set(`{"kg":"schwer","reps":8}`), 4, "falsche Form"},
		{"halbe Wiederholung", set(`{"kg":50,"reps":8.5}`), 4, "falsche Form"},
		{"ohne Wiederholungen", set(`{"kg":50}`), 4, "Beinpresse, Satz 1"},
		{"beides", set(`{"kg":50,"reps":8,"seconds":8}`), 4, "nicht beides"},
		{"negativ", set(`{"kg":-1,"reps":8}`), 4, "zwischen 0 und 2000"},
		{"ohne Gewicht", set(`{"reps":8}`), 4, "Das Gewicht fehlt"},
		{"Sekunden statt Wdh", set(`{"kg":50,"seconds":8}`), 4, "keine Sekunden"},
		{"Datum", strings.Replace(set(`{"kg":50,"reps":8}`), "2030-01-05", "2030-02-30", 1), 4, "kein Datum"},
		{"Zukunft", strings.Replace(set(`{"kg":50,"reps":8}`), "2030-01-05", "2031-01-05", 1), 4, "Zukunft"},
		{"Uhrzeit", strings.Replace(set(`{"kg":50,"reps":8}`), `"exercises"`, `"start":"abends","exercises"`, 1), 4, "keine Uhrzeit"},
		{"ID", strings.Replace(set(`{"kg":50,"reps":8}`), `"exercises"`, `"id":"x","exercises"`, 1), 4, "Ungültige ID"},
		{"ID doppelt", set(`{"id":"` + uid(1) + `","kg":50,"reps":8},{"id":"` + uid(1) + `","kg":50,"reps":8}`), 4, "doppelt"},
		{"Muskel", `{"format":"gymdeck","version":1,"exercises":[` + "\n\n" + `{"name":"X","kind":"weight","step_kg":5,"muscles":["Ohr"]}]}`, 3, "Ohr"},
		{"Stufe", `{"format":"gymdeck","version":1,"exercises":[{"name":"X","kind":"weight","step_kg":100.5}]}`, 1, "Gewichtsstufe"},
		{"CSV-Spalte fehlt", "date;program_day;reps;set\n", 1, `"exercise" fehlt`},
		{"CSV-Spalte unbekannt", "date,exercise,reps,puls\n", 1, `"puls"`},
		{"Ausdauer ohne Art", "{\"format\":\"gymdeck\",\"version\":1,\"cardio\":[\n{\"date\":\"2030-01-05\",\"duration_min\":30}]}", 2, "Unbekannte Art"},
		{"Ausdauer leer", "{\"format\":\"gymdeck\",\"version\":1,\"cardio\":[\n{\"date\":\"2030-01-05\",\"type\":\"run\"}]}", 2, "Dauer oder Strecke fehlt"},
		{"Ausdauer Dauer", "{\"format\":\"gymdeck\",\"version\":1,\"cardio\":[\n{\"date\":\"2030-01-05\",\"type\":\"run\",\"duration_min\":-3}]}", 2, "Dauer muss"},
		{"Ausdauer Strecke", "{\"format\":\"gymdeck\",\"version\":1,\"cardio\":[\n{\"date\":\"2030-01-05\",\"type\":\"run\",\"distance_km\":5000}]}", 2, "Strecke muss"},
		{"Ausdauer Puls", "{\"format\":\"gymdeck\",\"version\":1,\"cardio\":[\n{\"date\":\"2030-01-05\",\"type\":\"run\",\"duration_min\":3,\"avg_hr\":180,\"max_hr\":150}]}", 2, "über dem Höchstpuls"},
		{"Gewicht doppelt", "date,kg\n2030-01-05,80\n2030-01-05,81\n", 3, "zwei Gewichte"},
		{"Gewicht zu klein", "date,kg\n2030-01-05,8\n", 2, "zwischen 20 und 400"},
		{"Gewicht fehlt", "date,kg\n2030-01-05,\n", 2, "zwischen 20 und 400"},
		{"CSV-Dauer", "date,type,duration_min\n2030-01-05,run,1:75\n", 2, `"1:75"`},
		{"CSV-Strecke", "date,type,duration_min,distance_km\n2030-01-05,run,30,weit\n", 2, "keine Strecke"},
		{"CSV-Zeile kurz", "date,exercise,kg,reps\n2030-01-05,Beinpresse,50,8\n2030-01-05,Beinpresse\n", 3, "2 Spalten statt 4"},
		{"CSV-Zahl", "date,exercise,kg,reps\n2030-01-05,Beinpresse,50,acht\n", 2, `"acht"`},
		{"CSV-Gewicht", "date,exercise,kg,reps\n2030-01-05,Beinpresse,NaN,8\n", 2, `"NaN"`},
		{"CSV-Anführungszeichen", "date,exercise,kg,reps\n2030-01-05,\"Bein,50,8\n", 2, "Anführungszeichen"},
	} {
		p, _ := build(t, c.file, state(), nil)
		if len(p.Problems) != 1 || p.Problems[0].Line != c.line || !strings.Contains(p.Problems[0].Text, c.text) {
			t.Errorf("%s: %v, erwartet Zeile %d mit %q", c.name, p.Problems, c.line, c.text)
		}
	}
}

func TestManyProblemsAreCut(t *testing.T) {
	p, _ := build(t, "date,exercise,reps\n"+strings.Repeat("x,y,z\n", 1000), state(), nil)
	if len(p.Problems) != maxProblems {
		t.Fatal(len(p.Problems))
	}
}

// Kleine Dateien, die beim Lesen riesig würden oder sehr lange dauerten, fallen früh auf.
func TestHugeFilesAreRefused(t *testing.T) {
	const head = `{"format":"gymdeck","version":1,`
	keys := strings.Builder{}
	for i := range 1000 {
		fmt.Fprintf(&keys, `,"x%d":1`, i)
	}
	for name, c := range map[string]struct{ file, want string }{
		"Ausdauer":            {head + `"cardio":[` + strings.Repeat("{},", maxEntries) + "{}]}", "zu viele Einträge"},
		"Programme":           {head + `"programs":[` + strings.Repeat("{},", maxPrograms) + "{}]}", "zu viele Einträge"},
		"Sätze":               {head + `"workouts":[{"exercises":[{"sets":[` + strings.Repeat("{},", 100) + "{}]}]}]}", "Zahl der Sätze"},
		"Übungen":             {head + `"workouts":[{"exercises":[` + strings.Repeat("{},", 100) + "{}]}]}", "Zahl der Übungen"},
		"ein großer Eintrag":  {head + `"workouts":[{"note":"` + strings.Repeat("x", maxEntrySize) + `"}]}`, "zu groß"},
		"unbekannte Bereiche": {`{"format":"gymdeck","version":1` + keys.String() + "}", "zu viele unbekannte"},
		"Zeilen":              {"date,kg\n" + strings.Repeat("2026-01-05,80\n", maxRows+1), "zu viele Zeilen"},
		"Spalten":             {"date,kg" + strings.Repeat(",", maxCells+1), "zu viele Spalten"},
	} {
		p := Parse([]byte(c.file), now)
		if len(p.Problems) == 0 || !strings.Contains(p.Problems[len(p.Problems)-1].Text, c.want) || len(p.Problems) > maxProblems || len(p.Notes) > maxProblems {
			t.Errorf("%s: %d Probleme, erwartet %q: %.300v", name, len(p.Problems), c.want, p.Problems)
		}
	}
	// Bei vielen Fehlern stimmt die Zeile weiterhin.
	p := Parse([]byte(head+"\"cardio\":[\n"+strings.Repeat("1,\n", 10_000)+"1]}"), now)
	if len(p.Problems) != maxProblems || p.Problems[0].Line != 2 || p.Problems[maxProblems-1].Line != maxProblems+1 {
		t.Error(len(p.Problems), p.Problems)
	}
}

// Solche Zeitpunkte ließen sich speichern, aber nicht mehr lesen. Danach ginge keine Liste mehr auf.
func TestImpossibleTimes(t *testing.T) {
	const before, after = "0000-01-01T00:00:00+14:00", "9999-12-31T23:59:59-12:00"
	for _, at := range []string{before, after} {
		for _, file := range []string{
			`"cardio":[{"date":"2026-01-05","type":"run","duration_min":30,"start":"` + at + `"}]`,
			`"cardio":[{"date":"2026-01-05","type":"run","duration_min":30,"created":"` + at + `"}]`,
			`"workouts":[{"date":"2026-01-05","exercises":[],"start":"` + at + `"}]`,
			`"workouts":[{"date":"2026-01-05","exercises":[],"end":"` + at + `"}]`,
			`"workouts":[{"date":"2026-01-05","exercises":[],"created":"` + at + `"}]`,
			`"programs":[{"name":"x","schedule":"free","days":[],"created":"` + at + `"}]`,
		} {
			if p := Parse([]byte(`{"format":"gymdeck","version":1,`+file+"}"), now); len(p.Problems) != 1 {
				t.Errorf("%s: %v", file, p.Problems)
			}
		}
	}
	for file, want := range map[string]int{
		`"workouts":[{"date":"2026-01-05","exercises":[],"start":"9999-12-31T23:00:00Z","duration_min":120}]`: 1,
		`"cardio":[{"date":"0026-01-05","type":"run","duration_min":30}]`:                                     1,
		`"cardio":[{"id":"` + uid(1) + `","date":"0026-01-05","type":"run","duration_min":30}]`:               0, // eigener Export
		`"body_weight":[{"date":"0026-01-05","kg":80}]`:                                                       1,
		`"body_weight":[{"date":"0026-01-05","kg":80,"source":"manual"}]`:                                     0,
		`"cardio":[{"date":"1970-01-01","type":"run","duration_min":30,"start":"00:00"}],"body_weight":[]`:    0,
	} {
		if p := Parse([]byte(`{"format":"gymdeck","version":1,`+file+"}"), now); len(p.Problems) != want {
			t.Errorf("%s: %v", file, p.Problems)
		}
	}
}

func TestMappingToMissingExercise(t *testing.T) {
	p, _ := build(t, example, state(), map[string]string{"Plank": uid(99)})
	if len(p.Problems) != 1 || !strings.Contains(p.Problems[0].Text, "Plank") {
		t.Fatal(p.Problems)
	}
}

func FuzzParse(f *testing.F) {
	f.Add(example)
	f.Add("date;type;duration_min;distance_km;avg_hr\n5.1.2030;Laufen;32:30;5,2;140\n")
	f.Add("date;kg\n5.1.2030;80,4\n")
	f.Add("date;exercise;kg;reps\n5.1.2030;Beinpresse;52,5;12\n")
	f.Add(`{"format":"gymdeck","version":1,"workouts":[null,{"exercises":[null,{"sets":[null]}]}],"programs":[null,{"days":[null]}],"exercises":[null]}`)
	f.Fuzz(func(t *testing.T, file string) {
		p, all, err := Build(Parse([]byte(file), now), "erika", state(), nobody, nil, now)
		if err != nil || p.Problems == nil {
			t.Fatal(err)
		}
		if len(p.Problems) == 0 {
			choose(t, p, all)
		}
	})
}

// Was die Uhr liefert, hat eine eigene Kennung. Wiederholen ergibt nichts Doppeltes, Angepasstes bleibt.
func TestCardioFromDevice(t *testing.T) {
	entry := func(id, start, kind, more string) string {
		return `{"source":"apple_health","source_id":"` + id + `","date":"2030-01-10","start":"2030-01-10T` + start + `:00Z","type":"` + kind + `","duration_min":30` + more + `}`
	}
	file := func(entries ...string) string {
		return `{"format":"gymdeck","version":1,"cardio":[` + strings.Join(entries, ",") + `]}`
	}
	a, b := entry("a", "08:00", "run", `,"distance_km":5,"avg_hr":140`), entry("b", "18:00", "other", `,"note":"Gehen"`)
	p, all := build(t, file(a, b), store.State{}, nil)
	c := choose(t, p, all).Cardio
	if len(c) != 2 || c[0].Source != "apple_health" || *c[0].SourceID != "a" || p.Entries[0].Name != "" || p.Entries[1].Name != "Gehen" {
		t.Fatalf("%+v %+v", c, p.Entries)
	}

	// Andere Reihenfolge, dazu Neues: Bekanntes bleibt gleich, auch mit eigener Notiz und Art.
	c[0].Type, c[0].Note = training.CardioTreadmill, "müde"
	s := store.State{Cardio: c}
	p, _ = build(t, file(entry("c", "06:00", "run", ""), b, a), s, nil)
	if got := []Status{p.Entries[0].Status, p.Entries[1].Status, p.Entries[2].Status}; !slices.Equal(got, []Status{StatusNew, StatusSame, StatusSame}) || p.Entries[0].SameDay {
		t.Fatalf("%+v", p.Entries)
	}
	// Der eigene Export kennt dieselbe Einheit unter ihrer ID.
	p, _ = build(t, exported(t, s), s, nil)
	if p.Entries[0].Status != StatusSame || p.Entries[1].Status != StatusSame {
		t.Fatalf("%+v", p.Entries)
	}
	// Ein anderes Konto mit denselben Kennungen aus einem fremden Export: Es bleibt bei einem Eintrag.
	other := slices.Clone(c)
	other[0].ID, other[1].ID = uid(400), uid(401)
	if p, _ = build(t, exported(t, store.State{Cardio: other}), s, nil); p.Entries[0].Key != c[0].ID || p.Entries[0].Status != StatusSame {
		t.Fatalf("%+v", p.Entries)
	}

	for name, broken := range map[string]string{
		"doppelt":       file(a, a),
		"ohne Herkunft": file(strings.Replace(a, "apple_health", "import", 1)),
		"fremde Quelle": file(strings.Replace(a, "apple_health", "sonstwas", 1)),
		"Steuerzeichen": file(strings.Replace(a, `"a"`, `"a\u0000"`, 1)),
	} {
		if p, _ := build(t, broken, store.State{}, nil); len(p.Problems) == 0 {
			t.Error(name)
		}
	}
}

func TestRouteFromDevice(t *testing.T) {
	const line = "_p~iF~ps|U_ulLnnqC"
	file := func(more string) string {
		return `{"format":"gymdeck","version":1,"cardio":[{"source":"apple_health","source_id":"a","date":"2030-01-10","type":"bike","duration_min":30` + more + `}]}`
	}
	with := file(`,"route":["` + line + `"]`)
	p, all := build(t, file(""), store.State{}, nil)
	s := store.State{Cardio: choose(t, p, all).Cardio}
	if p.Entries[0].Route || s.Cardio[0].Route != nil {
		t.Fatalf("%+v", p.Entries)
	}

	// Die Einheit ist schon da, nur die Strecke fehlt noch.
	if p, all = build(t, with, s, nil); p.Entries[0].Status != StatusRoute || !p.Entries[0].Route {
		t.Fatalf("%+v", p.Entries)
	}
	s.Cardio = choose(t, p, all).Cardio
	if !slices.Equal(s.Cardio[0].Route, []string{line}) {
		t.Fatalf("%+v", s.Cardio)
	}
	for name, again := range map[string]string{"dieselbe": with, "ohne": file(""), "anders ausgedünnt": file(`,"route":["????"]`)} {
		if p, all = build(t, again, s, nil); p.Entries[0].Status != StatusSame || !slices.Equal(all.cardio[0].Route, []string{line}) {
			t.Errorf("%s: %+v", name, p.Entries)
		}
	}

	// Gelöscht ist auch die Strecke weg. Holt man die Einheit zurück, kommt sie aus der Datei.
	s.Cardio[0].Deleted, s.Cardio[0].Route = true, nil
	if p, all = build(t, with, s, nil); p.Entries[0].Status != StatusDeleted || len(all.cardio[0].Route) != 1 {
		t.Errorf("%+v", p.Entries)
	}
	if p, _ = build(t, file(`,"route":["abc"]`), s, nil); len(p.Problems) != 1 || p.Problems[0].Line != 1 {
		t.Errorf("%+v", p.Problems)
	}
}

// Von Hand Eingetragenes am selben Tag: ohne Uhrzeit vielleicht dasselbe, sonst entscheidet die Überschneidung.
func TestDeviceMeetsOwnEntries(t *testing.T) {
	at := func(h, m int) *time.Time { x := time.Date(2030, 1, 10, h, m, 0, 0, time.UTC); return &x }
	half := 1800
	for name, c := range map[string]struct {
		own  store.Cardio
		want bool
	}{
		"ohne Uhrzeit":     {store.Cardio{Type: training.CardioRun, DurationS: &half}, true},
		"Laufband":         {store.Cardio{Type: training.CardioTreadmill, DurationS: &half}, true},
		"andere Art":       {store.Cardio{Type: training.CardioBike, DurationS: &half}, false},
		"überschneidet":    {store.Cardio{Type: training.CardioRun, StartedAt: at(8, 15), DurationS: &half}, true},
		"knapp zu wenig":   {store.Cardio{Type: training.CardioRun, StartedAt: at(8, 16), DurationS: &half}, false},
		"andere Tageszeit": {store.Cardio{Type: training.CardioRun, StartedAt: at(18, 0), DurationS: &half}, false},
		"gelöscht":         {store.Cardio{Type: training.CardioRun, DurationS: &half, Deleted: true}, false},
	} {
		c.own.ID, c.own.Date, c.own.Source = uid(500), "2030-01-10", "manual"
		p, _ := build(t, `{"format":"gymdeck","version":1,"cardio":[{"source":"apple_health","source_id":"a","date":"2030-01-10","start":"2030-01-10T08:00:00Z","type":"run","duration_min":30}]}`,
			store.State{Cardio: []store.Cardio{c.own}}, nil)
		if e := p.Entries[0]; e.Status != StatusNew || e.SameDay != c.want {
			t.Errorf("%s: %+v", name, e)
		}
	}
}
