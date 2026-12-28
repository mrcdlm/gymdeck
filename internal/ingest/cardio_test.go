package ingest

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mrcdlm/gymdeck/internal/store"
	"github.com/mrcdlm/gymdeck/internal/training"
)

// Alle Werte sind erfunden.
var now = time.Date(2030, 1, 20, 12, 0, 0, 0, time.UTC)

func parse(t *testing.T, text string) []store.Cardio {
	t.Helper()
	list, _, err := Parse([]byte(text), "apple_health", now)
	if err != nil {
		t.Fatalf("%s: %v", text, err)
	}
	return list
}

func show(c store.Cardio) string {
	n := func(p *int) string {
		if p == nil {
			return "-"
		}
		return fmt.Sprint(*p)
	}
	start := "-"
	if c.StartedAt != nil {
		start = c.StartedAt.Format("15:04")
	}
	return strings.Join([]string{string(c.Type), c.Date, start, n(c.DurationS), n(c.DistanceM), n(c.AvgHR), n(c.MaxHR), c.Note}, " ")
}

const evening = `"start":"2030-01-10T18:30:00+01:00","end":"2030-01-10T19:00:00+01:00"`

func TestParse(t *testing.T) {
	for text, want := range map[string]string{
		`{"type":"run",` + evening + `,"distance_km":5.2,"avg_hr":141.4,"max_hr":170}`:                                      "run 2030-01-10 17:30 1800 5200 141 170 ",
		`{"type":"Laufen",` + evening + `,"distance_km":"5,2 km","avg_hr":"141,4 count/min","max_hr":" 170 "}`:              "run 2030-01-10 17:30 1800 5200 141 170 ",
		`{"type":"Rad","start":"2030-01-10T23:30:00+0000","duration_min":"32,5","distance_km":"","avg_hr":0,"max_hr":null}`: "bike 2030-01-11 23:30 1950 - - - ",
		`{"type":"Gehen",` + evening + `,"distance_km":"800\u00a0m"}`:                                                       "walk 2030-01-10 17:30 1800 800 - - ",
		`{"type":"Tennis",` + evening + `}`:                                      "other 2030-01-10 17:30 1800 - - - Tennis",
		`{"type":"Tennis",` + evening + `,"note":"locker"}`:                      "other 2030-01-10 17:30 1800 - - - locker",
		`[{"type":"LAUFBAND","start":"2030-01-10T18:30:00Z","duration_min":10}]`: "treadmill 2030-01-10 18:30 600 - - - ",
	} {
		if list := parse(t, text); len(list) != 1 || show(list[0]) != want {
			t.Errorf("%s\n%q statt %q", text, show(list[0]), want)
		}
	}
	list := parse(t, `{"type":"run",`+evening+`}`)
	if list[0].Source != "apple_health" || *list[0].SourceID != "2030-01-10T17:30:00Z/run" || *parse(t, `{"id":"x1","type":"run",`+evening+`}`)[0].SourceID != "x1" {
		t.Errorf("%+v", list[0])
	}
	if list, short, err := Parse([]byte(`[{"type":"run","start":"2030-01-10T18:30:00Z","end":"2030-01-10T18:30:59Z"}]`), "x", now); len(list) != 0 || short != 1 || err != nil {
		t.Error(list, short, err)
	}
	if len(parse(t, `[]`)) != 0 {
		t.Error("leere Liste dient als Verbindungstest")
	}
}

func TestParseRejects(t *testing.T) {
	for text, want := range map[string]string{
		``:                 "kein gültiges JSON",
		`Laufen`:           "kein gültiges JSON",
		`{"type":"run"} {`: "kein gültiges JSON",
		`[{"type":"run",` + evening + `},{"type":"run"}]`: "Einheit 2: start",
		`{` + evening + `}`:                                                          "Art fehlt",
		`{"type":"run","start":"gestern"}`:                                           "gestern",
		`{"type":"run","start":"2030-01-10T18:30:00Z"}`:                              "end",
		`{"type":"run","start":"2030-01-21T18:30:00Z","duration_min":5}`:             "Zukunft",
		`{"type":"run","start":"0000-01-01T00:00:00+14:00","duration_min":5}`:        "zu weit zurück",
		`{"type":"run","start":"2030-01-10T18:30:00Z","duration_min":1441}`:          "24 Stunden",
		`{"type":"run","start":"2030-01-10T18:30:00Z","end":"2030-01-10T18:00:00Z"}`: "24 Stunden",
		`{"type":"run",` + evening + `,"distance_km":"1.234,5"}`:                     "keine Zahl",
		`{"type":"run",` + evening + `,"distance_km":"5 Seemeilen"}`:                 "Einheit",
		`{"type":"run",` + evening + `,"distance_km":5200}`:                          "zu groß",
		`{"type":"run",` + evening + `,"distance_km":-1}`:                            "Zahl",
		`{"type":"run",` + evening + `,"avg_hr":300}`:                                "Puls",
		`{"type":"run",` + evening + `,"avg_hr":150,"max_hr":140}`:                   "Höchstpuls",
		`{"type":"run",` + evening + `,"avg_hr":[1]}`:                                "",
		`{"type":5,` + evening + `}`:                                                 "type",
		`{"type":"run",` + evening + `,"puls":140}`:                                  "puls",
		`{"type":"run",` + evening + `,"note":"` + strings.Repeat("x", 201) + `"}`:   "zu lang",
		`[` + strings.Repeat(`{},`, maxEntries) + `{}]`:                              "Höchstens",
	} {
		if _, _, err := Parse([]byte(text), "apple_health", now); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%.80s: %v, erwartet %q", text, err, want)
		}
	}
}

func merge(known []store.Cardio, list []store.Cardio) ([]store.Cardio, Result) {
	n := 0
	return Merge(known, list, func() string { n++; return fmt.Sprint("neu", n) })
}

// Zuerst kommen nur die Zeiten an, später Puls und Strecke. Danach ändert eine Wiederholung nichts mehr.
func TestValuesComeLater(t *testing.T) {
	bare, full := parse(t, `{"type":"run",`+evening+`}`), parse(t, `{"type":"run",`+evening+`,"distance_km":5,"avg_hr":140,"max_hr":170}`)
	state, r := merge(nil, bare)
	if r != (Result{Created: 1}) || state[0].ID != "neu1" {
		t.Fatal(state, r)
	}
	changes, r := merge(state, full)
	if r != (Result{Updated: 1}) || changes[0].ID != "neu1" || show(changes[0]) != "run 2030-01-10 17:30 1800 5000 140 170 " {
		t.Fatal(changes, r)
	}
	for _, again := range [][]store.Cardio{full, bare} {
		if c, r := merge(changes, again); len(c) != 0 || r != (Result{Unchanged: 1}) {
			t.Fatal(c, r)
		}
	}
	// Dieselbe Einheit zweimal in einer Lieferung.
	if c, r := merge(nil, append(parse(t, `{"type":"run",`+evening+`}`), full...)); len(c) != 1 || r != (Result{Created: 1, Unchanged: 1}) || *c[0].AvgHR != 140 {
		t.Fatal(c, r)
	}
}

func TestMergeWithOwnEntries(t *testing.T) {
	at := func(h, m int) *time.Time { x := time.Date(2030, 1, 10, h, m, 0, 0, time.UTC); return &x }
	n := func(i int) *int { return &i }
	for name, c := range map[string]struct {
		own  store.Cardio
		want Result
	}{
		"überschneidet, z. B. aus dem ZIP-Export": {store.Cardio{Type: training.CardioRun, StartedAt: at(17, 32), DurationS: n(1700)}, Result{Updated: 1}},
		"Laufband":                  {store.Cardio{Type: training.CardioTreadmill, StartedAt: at(17, 32), DurationS: n(1700)}, Result{Updated: 1}},
		"zugleich andere Art":       {store.Cardio{Type: training.CardioBike, StartedAt: at(17, 30), DurationS: n(1800)}, Result{Created: 1}},
		"andere Tageszeit":          {store.Cardio{Type: training.CardioRun, StartedAt: at(7, 0), DurationS: n(1800)}, Result{Created: 1}},
		"ohne Uhrzeit, gerundet":    {store.Cardio{Type: training.CardioRun, DurationS: n(1500)}, Result{Updated: 1}},
		"ohne Uhrzeit, viel länger": {store.Cardio{Type: training.CardioRun, DurationS: n(3600)}, Result{Created: 1}},
		"ohne Uhrzeit, viel weiter": {store.Cardio{Type: training.CardioRun, DistanceM: n(10_000)}, Result{Created: 1}},
		"gelöscht":                  {store.Cardio{Type: training.CardioRun, StartedAt: at(17, 30), DurationS: n(1800), Deleted: true}, Result{Ignored: 1}},
		"ohne Uhrzeit gelöscht":     {store.Cardio{Type: training.CardioRun, DurationS: n(1800), Deleted: true}, Result{Created: 1}},
	} {
		c.own.ID, c.own.Date, c.own.Source, c.own.Note = "alt", "2030-01-10", "manual", "am Kanal"
		changes, r := merge([]store.Cardio{c.own}, parse(t, `{"type":"run",`+evening+`,"distance_km":5,"avg_hr":140}`))
		if r != c.want {
			t.Errorf("%s: %+v", name, r)
		}
		if r.Updated == 1 {
			if got := changes[0]; got.ID != "alt" || got.Source != "manual" || got.Note != "am Kanal" || got.Type != c.own.Type || *got.DurationS != *c.own.DurationS || *got.AvgHR != 140 || got.StartedAt == nil {
				t.Errorf("%s: %+v", name, got)
			}
		}
	}
}

// Ergänzter Puls darf dem vorhandenen nicht widersprechen, sonst ließe sich der Eintrag nicht mehr speichern.
func TestPulseStaysPlausible(t *testing.T) {
	top := 130
	known := parse(t, `{"type":"run",`+evening+`}`)
	known[0].ID, known[0].MaxHR = "alt", &top
	if c, r := merge(known, parse(t, `{"type":"run",`+evening+`,"avg_hr":140}`)); r.Unchanged != 1 {
		t.Fatal(c, r)
	}
}
