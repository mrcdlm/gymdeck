package api

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/mrcdlm/gymdeck/internal/training"
)

type progressJSON struct {
	Muscles   []training.Muscle
	Exercises []strengthJSON
	Weeks     []training.WeekVolume
	Workouts  []training.WorkoutVolume
	Points    []training.Point
	Name      string
	Strength  *strengthJSON
}

func (d *device) progress(path string) progressJSON {
	d.t.Helper()
	b, _ := json.Marshal(d.do("GET", "/api/progress"+path, "", 200))
	var out progressJSON
	if err := json.Unmarshal(b, &out); err != nil {
		d.t.Fatal(err)
	}
	return out
}

func TestProgress(t *testing.T) {
	d := newApp(t).setup()
	raw := d.do("GET", "/api/progress", "", 200)
	for _, k := range []string{"exercises", "weeks", "workouts"} {
		if list, ok := raw[k].([]any); !ok || len(list) != 0 {
			t.Errorf("%s: %v", k, raw[k])
		}
	}

	d.do("POST", "/api/programs/template", "", 204)
	o := d.overview()
	back := func(n int) string {
		return time.Now().In(training.Berlin).AddDate(0, 0, -n).Format(time.DateOnly)
	}
	// 80 kg: erst 10, dann 15 Wdh. Aufwärmsatz, entfernte Übung und gelöschtes Training zählen nirgends.
	old, last := train(o, 100, back(60), 1, 10, 8), train(o, 200, back(1), 1, 30, 15, 12)
	last.Exercises[0].Done[0].Warmup = true
	second := last.Exercises[0]
	second.ID, second.ExerciseID, second.Done = uid(250), o.Programs[0].Days[0].Exercises[1].ExerciseID, nil
	second.Done = append(second.Done, last.Exercises[0].Done[1])
	second.Done[0].ID = uid(251)
	last.Exercises = append(last.Exercises, second)
	removed := train(o, 300, back(2), 1, 20)
	removed.Exercises[0].Removed = true
	gone := train(o, 400, back(3), 1, 20)
	gone.Deleted = true
	d.put("/api/workouts/"+last.ID, last, 204)
	d.put("/api/workouts/"+old.ID, old, 204)
	d.put("/api/workouts/"+removed.ID, removed, 204)
	d.put("/api/workouts/"+gone.ID, gone, 204)

	p := d.progress("")
	if len(p.Exercises) != 2 {
		t.Fatalf("%+v", p.Exercises)
	}
	e := p.Exercises[0]
	if e.ID != old.Exercises[0].ExerciseID || e.Measure != training.MeasureOneRepMax || e.Workouts != 2 || e.First.Date != back(60) ||
		e.Last.Score != 120000 || e.Last.Value != 15 || e.Best.Score != 120000 || e.ChangePct == nil || *e.ChangePct != 12 {
		t.Errorf("%+v", e)
	}
	if !reflect.DeepEqual(e.Trail, []int{e.First.Score, 120000}) {
		t.Errorf("Verlauf: %v", e.Trail)
	}
	if one := p.Exercises[1]; one.ID != second.ExerciseID || one.Workouts != 1 || one.ChangePct != nil {
		t.Errorf("%+v", one)
	}
	// Nur das neue Training liegt in den 28 Tagen: 2 Sätze Beinpresse, 1 Satz Brustpresse.
	for _, m := range p.Muscles {
		want := map[string]int{"Oberschenkel vorne": 2, "Gesäß": 2, "Brust": 1}[m.Name]
		if m.Sets != want {
			t.Errorf("%s: %d, erwartet %d", m.Name, m.Sets, want)
		}
	}
	if w := p.Workouts; len(w) != 2 || w[0].VolumeG != 80000*18 || w[1].VolumeG != 80000*(27+15) || w[1].ID != last.ID {
		t.Errorf("%+v", w)
	}
	if w := p.Weeks; len(w) < 9 || len(w) > 10 || w[0].VolumeG != 80000*18 {
		t.Errorf("%+v", w)
	}

	one := d.progress("/exercises/" + e.ID)
	if one.Name != "Beinpresse" || one.Strength == nil || one.Strength.Last.Score != 120000 || len(one.Points) != 2 || one.Points[1].VolumeG != 80000*27 || one.Points[1].Day != "Plan A" {
		t.Errorf("%+v", one)
	}
	never := d.progress("/exercises/" + o.Programs[0].Days[0].Exercises[2].ExerciseID)
	if never.Name != "Latzug" || never.Strength != nil || never.Points == nil {
		t.Errorf("%+v", never)
	}

	other := d.invite("Max")
	if p := other.progress(""); len(p.Exercises)+len(p.Weeks)+len(p.Workouts) != 0 {
		t.Errorf("fremde Werte sichtbar: %+v", p)
	}
	other.do("GET", "/api/progress/exercises/"+e.ID, "", 404)
	d.do("GET", "/api/progress/exercises/x", "", 404)
}
