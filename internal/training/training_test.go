package training

import (
	"reflect"
	"testing"
)

func sets(weight int, values ...int) []Set {
	var out []Set
	for _, v := range values {
		out = append(out, Set{WeightG: weight, Value: v})
	}
	return out
}

func TestNext(t *testing.T) {
	plan := Target{Sets: 3, Min: 8, Max: 12}
	mixed := []Set{{WeightG: 80000, Value: 12}, {WeightG: 75000, Value: 12}, {WeightG: 75000, Value: 10}}
	warm := append([]Set{{WeightG: 40000, Value: 15, Warmup: true}}, sets(80000, 12, 12, 12)...)
	for name, c := range map[string]struct {
		kind Kind
		step int
		plan Target
		last []Set
		want Goal
	}{
		"Beispiel aus der Spezifikation": {KindWeight, 5000, plan, sets(80000, 12, 11, 9), Goal{WeightG: 80000, Values: []int{12, 12, 10}}},
		"alles geschafft":                {KindWeight, 5000, plan, sets(80000, 12, 12, 12), Goal{WeightG: 85000, Raised: true}},
		"mehr als die Obergrenze":        {KindWeight, 5000, plan, sets(80000, 14, 13, 12), Goal{WeightG: 85000, Raised: true}},
		"zu wenige Sätze":                {KindWeight, 5000, plan, sets(80000, 12, 12), Goal{WeightG: 80000, Values: []int{12, 12, 8}}},
		"Zusatzsatz schadet nicht":       {KindWeight, 5000, plan, sets(80000, 12, 12, 12, 6), Goal{WeightG: 85000, Raised: true}},
		"gemischt: niedrigstes Gewicht":  {KindWeight, 5000, plan, mixed, Goal{WeightG: 75000, Values: []int{12, 12, 11}}},
		"Aufwärmen zählt nicht":          {KindWeight, 5000, plan, warm, Goal{WeightG: 85000, Raised: true}},
		"nur aufgewärmt":                 {KindWeight, 5000, plan, warm[:1], Goal{New: true}},
		"ohne Historie":                  {KindWeight, 5000, plan, nil, Goal{New: true}},
		"Körpergewicht bekommt Zusatz":   {KindBodyweight, 2500, plan, sets(0, 12, 12, 12), Goal{WeightG: 2500, Raised: true}},
		"ohne Gewichtsstufe":             {KindWeight, 0, plan, sets(80000, 12, 12, 12), Goal{WeightG: 80000, Values: []int{12, 12, 12}}},
		"Zeit steigt um 5 s":             {KindTime, 0, Target{2, 30, 60}, sets(0, 40, 58), Goal{Values: []int{45, 60}}},
		"Zeit bleibt an der Obergrenze":  {KindTime, 5000, Target{2, 30, 60}, sets(0, 60, 60), Goal{Values: []int{60, 60}}},
	} {
		if got := Next(c.kind, c.step, c.plan, c.last); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, erwartet %+v", name, got, c.want)
		}
	}
}

func TestNextDay(t *testing.T) {
	days := []Day{{"a", 1}, {"b", 4}, {"c", 0}}
	for _, c := range []struct {
		s       Schedule
		last    string
		today   int
		trained bool
		want    string
	}{
		{ScheduleRotation, "", 1, false, "a"},
		{ScheduleRotation, "a", 1, true, "b"},
		{ScheduleRotation, "c", 1, false, "a"},
		{ScheduleRotation, "gelöscht", 1, false, "a"},
		{ScheduleWeekdays, "", 1, false, "a"},
		{ScheduleWeekdays, "a", 1, true, "b"},
		{ScheduleWeekdays, "a", 1, false, "a"},
		{ScheduleWeekdays, "", 5, false, "a"},
		{ScheduleFree, "a", 1, false, ""},
	} {
		if got := NextDay(c.s, days, c.last, c.today, c.trained); got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
	if NextDay(ScheduleRotation, nil, "", 1, false) != "" {
		t.Error("ohne Einheiten kein Vorschlag")
	}
}

// Startvorlage: Sätze je Muskelgruppe laut Spezifikation, bei 2× Plan A und 2× Plan B.
func TestTemplate(t *testing.T) {
	total, muscles, names := 0, map[string]int{}, map[string]bool{}
	for _, d := range Template.Days {
		for _, e := range d.Exercises {
			total += 2 * e.Sets
			for _, m := range e.Muscles {
				muscles[m] += 2 * e.Sets
			}
			if names[e.Name] {
				t.Errorf("%s doppelt", e.Name)
			}
			names[e.Name] = true
		}
	}
	if total != 66 {
		t.Errorf("%d Sätze, erwartet 66", total)
	}
	for m, want := range map[string]int{"Oberschenkel vorne": 16, "Brust": 12, "Rücken": 12, "Gesäß": 12, "Waden": 0, "Unterarme": 0} {
		if muscles[m] != want {
			t.Errorf("%s: %d, erwartet %d", m, muscles[m], want)
		}
	}
}
