package store

import (
	"reflect"
	"testing"

	"github.com/mrcdlm/gymdeck/internal/training"
)

func TestOwnWeightWinsOverDevices(t *testing.T) {
	s, ctx := gym(t), t.Context()
	weights := func(want ...training.DayWeight) {
		t.Helper()
		got, err := s.Weights(ctx, erika)
		if ok(t, err); !reflect.DeepEqual(got, append([]training.DayWeight{}, want...)) {
			t.Errorf("%+v, erwartet %+v", got, want)
		}
	}
	day := func(g int) training.DayWeight { return training.DayWeight{Date: "2030-01-07", WeightG: g} }
	for _, x := range []struct {
		source string
		g      int
	}{{"apple_health", 81000}, {"garmin", 82000}} {
		if _, err := s.db.Exec(`INSERT INTO body_weight (user_id, local_date, source, weight_g) VALUES (?, '2030-01-07', ?, ?)`, erika, x.source, x.g); err != nil {
			t.Fatal(err)
		}
	}
	weights(day(82000))
	ok(t, s.SaveWeight(ctx, erika, Weight{Date: "2030-01-07", WeightG: 80000}))
	weights(day(80000))
	ok(t, s.SaveWeight(ctx, erika, Weight{Date: "2030-01-07", WeightG: 79000, Source: "import"}))
	weights(day(79000)) // Import und Hand teilen sich den Tag
	state, err := s.Snapshot(ctx, erika)
	if ok(t, err); len(state.Weights) != 1 || state.Weights[0].Source != "import" {
		t.Errorf("%+v", state.Weights)
	}
	ok(t, s.DeleteWeight(ctx, erika, "2030-01-07"))
	weights() // darunter kommt kein anderer Wert zum Vorschein
	want(t, s.DeleteWeight(ctx, erika, "2030-01-07"), ErrNotFound)
}

func TestCardioIDsOfOthers(t *testing.T) {
	s, ctx := gym(t), t.Context()
	mine := Cardio{ID: uid(300), Type: training.CardioRun, Date: "2030-01-07", DurationS: new(60), CreatedAt: noon}
	ok(t, s.SaveCardio(ctx, erika, mine))
	want(t, s.SaveCardio(ctx, otto, mine), ErrNotFound)
	want(t, s.DeleteCardio(ctx, otto, mine.ID), ErrNotFound)
	if _, err := s.CardioByID(ctx, otto, mine.ID); err == nil {
		t.Error("fremde Einheit gelesen")
	}
	// Beim Ändern bleibt die Herkunft.
	mine.Source, mine.Note = "import", "neu"
	ok(t, s.SaveCardio(ctx, erika, mine))
	if c, err := s.CardioByID(ctx, erika, mine.ID); err != nil || c.Source != "manual" || c.Note != "neu" {
		t.Errorf("%+v, %v", c, err)
	}
}
