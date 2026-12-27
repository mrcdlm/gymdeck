package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mrcdlm/gymdeck/internal/store"
)

type calendarJSON struct {
	Workouts []store.CalendarWorkout
	Cardio   []cardioJSON
}

func (d *device) calendar(from, to string) calendarJSON {
	d.t.Helper()
	b, _ := json.Marshal(d.do("GET", "/api/calendar?from="+from+"&to="+to, "", 200))
	var out calendarJSON
	if err := json.Unmarshal(b, &out); err != nil {
		d.t.Fatal(err)
	}
	return out
}

func TestCalendar(t *testing.T) {
	d := newApp(t).setup()
	raw := d.do("GET", "/api/calendar?from=2026-01-01&to=2026-01-31", "", 200)
	for _, k := range []string{"workouts", "cardio"} {
		if list, ok := raw[k].([]any); !ok || len(list) != 0 {
			t.Errorf("%s: %v", k, raw[k])
		}
	}

	d.do("POST", "/api/programs/template", "", 204)
	o := d.overview()
	warm := train(o, 300, "2026-01-08", 1, 10)
	warm.Exercises[0].Done[0].Warmup = true
	gone := train(o, 400, "2026-01-09", 1, 10)
	gone.Deleted = true
	for _, w := range []store.Workout{
		train(o, 100, "2026-01-07", 1, 12, 11), train(o, 200, "2026-01-05", 1, 12), train(o, 500, "2026-02-01", 1, 12),
		warm, gone, train(o, 600, "2026-01-10", 1), // nur aufgewärmt, gelöscht, ohne Satz: kein Training
	} {
		d.put("/api/workouts/"+w.ID, w, 204)
	}
	d.do("PUT", "/api/cardio/"+uid(1), run, 204)
	d.do("PUT", "/api/cardio/"+uid(2), strings.Replace(run, "2026-01-05", "2026-02-01", 1), 204)

	got := d.calendar("2026-01-05", "2026-01-31")
	if w := got.Workouts; len(w) != 2 || w[0].Date != "2026-01-05" || w[0].Sets != 1 || w[1].Sets != 2 || w[1].Name != "Plan A" || w[1].ID != uid(100) {
		t.Errorf("%+v", w)
	}
	if c := got.Cardio; len(c) != 1 || c[0].ID != uid(1) || c[0].PaceS != 360 {
		t.Errorf("%+v", c)
	}

	if other := d.invite("Max").calendar("2026-01-01", "2026-01-31"); len(other.Workouts)+len(other.Cardio) != 0 {
		t.Errorf("fremde Einträge sichtbar: %+v", other)
	}
	for _, q := range []string{"", "?from=2026-01-01", "?from=2026-01-02&to=2026-01-01", "?from=2026-01-01&to=2026-03-04", "?from=x&to=y"} {
		d.do("GET", "/api/calendar"+q, "", 400)
	}
	d.do("GET", "/api/calendar?from=2026-01-01&to=2026-03-03", "", 200)
}
