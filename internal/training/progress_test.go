package training

import (
	"reflect"
	"testing"
)

// Alle Werte sind erfunden.

func TestOneRepMax(t *testing.T) {
	for _, c := range [][3]int{{90000, 10, 120000}, {90000, 1, 90000}, {90000, 0, 0}, {0, 10, 0}, {82500, 8, 104500}} {
		if got := OneRepMax(c[0], c[1]); got != c[2] {
			t.Errorf("%d g × %d: %d, erwartet %d", c[0], c[1], got, c[2])
		}
	}
}

func done(workout, date string, kind Kind, weight int, values ...int) []Done {
	var out []Done
	for _, v := range values {
		out = append(out, Done{WorkoutID: workout, Date: date, Day: "Plan A", ExerciseID: "x", Kind: kind, WeightG: weight, Value: v})
	}
	return out
}

func TestStrength(t *testing.T) {
	join := func(lists ...[]Done) (all []Done) {
		for _, l := range lists {
			all = append(all, l...)
		}
		return all
	}
	for name, c := range map[string]struct {
		kind    Kind
		sets    []Done
		measure Measure
		want    []Point
	}{
		"bester Satz je Training": {KindWeight, join(done("a", "2026-01-05", KindWeight, 80000, 12, 9), done("a", "2026-01-05", KindWeight, 90000, 10), done("b", "2026-01-08", KindWeight, 100000, 1)), MeasureOneRepMax, []Point{
			{"a", "2026-01-05", "Plan A", 120000, 90000, 10, 80000*21 + 900000}, {"b", "2026-01-08", "Plan A", 100000, 100000, 1, 100000}}},
		"nicht geschafft zählt nicht": {KindWeight, done("a", "2026-01-05", KindWeight, 80000, 0), MeasureOneRepMax, []Point{}},
		"zwei am selben Tag":          {KindTime, join(done("a", "2026-01-05", KindTime, 5000, 40, 60), done("b", "2026-01-05", KindTime, 0, 50)), MeasureSeconds, []Point{{"a", "2026-01-05", "Plan A", 60, 5000, 60, 0}, {"b", "2026-01-05", "Plan A", 50, 0, 50, 0}}},
		"ohne Zusatzgewicht":          {KindBodyweight, done("a", "2026-01-05", KindBodyweight, 0, 8, 10), MeasureReps, []Point{{"a", "2026-01-05", "Plan A", 10, 0, 10, 0}}},
		"mit Zusatzgewicht": {KindBodyweight, join(done("a", "2026-01-05", KindBodyweight, 0, 12, 10), done("b", "2026-01-08", KindBodyweight, 5000, 6, 8)), MeasureExtra, []Point{
			{"a", "2026-01-05", "Plan A", 0, 0, 12, 0}, {"b", "2026-01-08", "Plan A", 5000, 5000, 8, 70000}}},
	} {
		if m, got := Strength(c.kind, c.sets); m != c.measure || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %s %+v", name, m, got)
		}
	}
}

// Testfall aus der Spezifikation: 2× Plan A und 2× Plan B aus der Startvorlage.
func TestHeatmap(t *testing.T) {
	muscles := map[string][]string{}
	var sets []Done
	for i, date := range []string{"2026-01-05", "2026-01-08", "2026-01-12", "2026-02-01"} {
		for _, e := range Template.Days[i%2].Exercises {
			muscles[e.Name] = e.Muscles
			for range e.Sets {
				sets = append(sets, Done{Date: date, ExerciseID: e.Name, Kind: KindWeight, WeightG: 50000, Value: 10})
			}
		}
	}
	if len(sets) != 66 {
		t.Fatalf("%d Sätze", len(sets))
	}
	want := []Muscle{
		{"Brust", 12, 2, []ExerciseSets{{"Brustpresse", 6}, {"Schrägbankdrücken Maschine", 6}}},
		{"Rücken", 12, 2, []ExerciseSets{{"Latzug", 6}, {"Rudern sitzend", 6}}},
		{"unterer Rücken", 4, 1, []ExerciseSets{{"Rückenstrecker", 4}}},
		{"Schultern", 4, 1, []ExerciseSets{{"Schulterpresse", 4}}},
		{"Bizeps", 4, 1, []ExerciseSets{{"Bizepsmaschine", 4}}},
		{"Trizeps", 4, 1, []ExerciseSets{{"Trizepsmaschine", 4}}},
		{"Unterarme", 0, 0, []ExerciseSets{}},
		{"Bauch", 4, 1, []ExerciseSets{{"Bauchmaschine/Crunch", 4}}},
		{"Oberschenkel vorne", 16, 3, []ExerciseSets{{"Beinpresse", 6}, {"Beinpresse Füße tief", 6}, {"Beinstrecker", 4}}},
		{"Oberschenkel hinten", 6, 1, []ExerciseSets{{"Beinbeuger", 6}}},
		{"Gesäß", 12, 2, []ExerciseSets{{"Beinpresse", 6}, {"Beinpresse Füße tief", 6}}},
		{"Waden", 0, 0, []ExerciseSets{}},
	}
	if got := Heatmap(sets, muscles, "2026-02-01"); !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
	// Einen Tag später ist das erste Training 28 Tage her und fällt heraus.
	if got := Heatmap(sets, muscles, "2026-02-02"); got[8].Sets != 13 || got[8].Level != 2 {
		t.Errorf("%+v", got[8])
	}
	for sets, want := range map[int]int{0: 0, 1: 1, 7: 1, 8: 2, 15: 2, 16: 3, 40: 3} {
		if got := heatLevel(sets); got != want {
			t.Errorf("%d Sätze: Stufe %d, erwartet %d", sets, got, want)
		}
	}
}

func TestVolume(t *testing.T) {
	sets := append(done("a", "2026-01-04", KindWeight, 80000, 10, 10), done("b", "2026-01-05", KindBodyweight, 5000, 10)...)
	sets = append(sets, done("b", "2026-01-05", KindTime, 10000, 60)...)
	sets = append(sets, done("c", "2026-01-20", KindBodyweight, 0, 10)...)
	workouts := WorkoutVolumes(sets)
	if want := []WorkoutVolume{{"a", "2026-01-04", "Plan A", 1600000}, {"b", "2026-01-05", "Plan A", 50000}, {"c", "2026-01-20", "Plan A", 0}}; !reflect.DeepEqual(workouts, want) {
		t.Errorf("%+v", workouts)
	}
	// Sonntag gehört zur alten Woche, die Woche ohne Training bleibt sichtbar.
	want := []WeekVolume{{"2025-12-29", 1, 1600000}, {"2026-01-05", 1, 50000}, {"2026-01-12", 0, 0}, {"2026-01-19", 1, 0}}
	if got := WeekVolumes(workouts, "2026-01-21", 12); !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
	if got := WeekVolumes(workouts, "2026-01-21", 2); !reflect.DeepEqual(got, want[2:]) {
		t.Errorf("%+v", got)
	}
	if got := WeekVolumes(nil, "2026-01-21", 12); got == nil || len(got) != 0 {
		t.Error("ohne Trainings muss die Liste leer sein, nicht null")
	}
}

func TestWeightTrend(t *testing.T) {
	// Genau auf einer Geraden: 100 g weniger am Tag.
	days := []DayWeight{{"2026-01-21", 78400}, {"2026-01-19", 78600}, {"2026-01-14", 79100}, {"2026-01-07", 79800}, {"2026-01-05", 80000}}
	if got, want := WeightTrend(Weeks(days), "2026-01-22"), (&Trend{"2026-01-05", "2026-01-21", 80000, 78400, -700}); !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
	if got := WeightTrend(Weeks(days[:3]), "2026-01-22"); got != nil {
		t.Errorf("zwei Wochen sind zu wenig: %+v", got)
	}
	// Ältere Wochen zählen nicht mehr mit.
	if got := WeightTrend(Weeks(append(days[:4:4], DayWeight{"2025-06-02", 95000})), "2026-01-22"); got == nil || got.From != "2026-01-07" {
		t.Errorf("%+v", got)
	}
	if got := WeightTrend(Weeks(days), "2026-06-01"); got != nil {
		t.Errorf("lange her: %+v", got)
	}
}
