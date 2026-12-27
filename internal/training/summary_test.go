package training

import (
	"reflect"
	"testing"
)

// Alle Werte sind erfunden.
func TestSummarize(t *testing.T) {
	at := func(day, exercise string, list []Done) []Done {
		for i := range list {
			list[i].DayID, list[i].ExerciseID = day, exercise
		}
		return list
	}
	var all []Done
	for _, l := range [][]Done{
		at("A", "presse", done("1", "2026-01-05", KindWeight, 80000, 10, 10)),
		at("A", "plank", done("1", "2026-01-05", KindTime, 0, 40)),
		at("B", "presse", done("2", "2026-01-07", KindWeight, 85000, 10)),
		at("A", "presse", done("3", "2026-01-09", KindWeight, 85000, 10, 9)),
		at("A", "plank", done("3", "2026-01-09", KindTime, 0, 45)),
		at("A", "neu", done("3", "2026-01-09", KindWeight, 20000, 12)),
		at("A", "presse", done("4", "2026-01-12", KindWeight, 90000, 10)),
		at("", "presse", done("5", "2026-01-14", KindWeight, 60000, 0)),
	} {
		all = append(all, l...)
	}
	for id, want := range map[string]Summary{
		"1": {Sets: 3, VolumeG: 1600000, Records: []Record{}},
		// 85 kg × 10 gab es schon in der anderen Einheit, das ist kein neuer Bestwert. Spätere Trainings zählen nicht.
		"3": {4, 85000*19 + 240000, &Previous{"2026-01-05", 3, 1600000, 85000*19 + 240000 - 1600000},
			[]Record{{"plank", KindTime, MeasureSeconds, 45, 40, 0, 45}}},
		"4": {1, 900000, &Previous{"2026-01-09", 4, 85000*19 + 240000, 900000 - 85000*19 - 240000},
			[]Record{{"presse", KindWeight, MeasureOneRepMax, 120000, 113333, 90000, 10}}},
		"5": {Sets: 1, Records: []Record{}},
	} {
		if got, ok := Summarize(all, id); !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v %+v, erwartet %+v %+v", id, got, got.Previous, want, want.Previous)
		}
	}
	if _, ok := Summarize(all, "x"); ok {
		t.Error("unbekanntes Training hat eine Zusammenfassung")
	}
}
