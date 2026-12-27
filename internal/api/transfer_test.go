package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"mime/multipart"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mrcdlm/gymdeck/internal/transfer"
)

// download holt eine Datei wie der Browser.
func (d *device) download(path string) string {
	d.t.Helper()
	r := httptest.NewRequest("GET", path, nil)
	r.AddCookie(d.cookie)
	w := httptest.NewRecorder()
	d.h.ServeHTTP(w, r)
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Disposition"), `attachment; filename="gymdeck-`) || w.Header().Get("Cache-Control") != "no-store" {
		d.t.Fatalf("%s: %d %v", path, w.Code, w.Header())
	}
	return w.Body.String()
}

func (d *device) upload(path, file string, options any, want int) map[string]any {
	d.t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	o, _ := json.Marshal(options)
	_ = form.WriteField("options", string(o))
	part, _ := form.CreateFormFile("file", "x.json")
	_, _ = part.Write([]byte(file))
	_ = form.Close()
	r := httptest.NewRequest("POST", path, &body)
	r.Header.Set("Content-Type", form.FormDataContentType())
	r.AddCookie(d.cookie)
	w := httptest.NewRecorder()
	d.h.ServeHTTP(w, r)
	if w.Code != want {
		d.t.Fatalf("%s: %d %s, erwartet %d", path, w.Code, w.Body, want)
	}
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		d.t.Fatal(err)
	}
	return out
}

func (d *device) previewOf(file string) transfer.Preview {
	d.t.Helper()
	b, _ := json.Marshal(d.upload("/api/import/preview", file, map[string]any{}, 200))
	var p transfer.Preview
	if err := json.Unmarshal(b, &p); err != nil {
		d.t.Fatal(err)
	}
	return p
}

// importAll übernimmt alles aus der Vorschau, was nicht schon da ist.
func (d *device) importAll(file string) map[string]any {
	d.t.Helper()
	pick := map[string]transfer.Status{}
	for _, w := range d.previewOf(file).Workouts {
		if w.Status != transfer.StatusSame {
			pick[w.ID] = w.Status
		}
	}
	return d.upload("/api/import", file, importOptions{Programs: true, Workouts: pick}, 200)
}

var exportedAt = regexp.MustCompile(`"exported_at": "[^"]*"`)

func (d *device) state() string {
	return exportedAt.ReplaceAllString(d.download("/api/export/gymdeck.json"), "")
}

// Abnahme: Export und Import in eine leere Datenbank ergibt denselben Stand, zweimal importieren keine Dubletten.
func TestExportAndImport(t *testing.T) {
	old := newApp(t).setup()
	old.do("POST", "/api/programs/template", "", 204)
	o := old.overview()
	old.put("/api/workouts/"+uid(100), train(o, 100, "2026-01-05", 5, 12, 11, 9), 204)
	old.put("/api/workouts/"+uid(200), train(o, 200, "2026-01-12", 5, 12, 12, 12), 204)
	gone := train(o, 300, "2026-01-13", 5, 1)
	gone.Deleted = true
	old.put("/api/workouts/"+uid(300), gone, 204)
	file := old.download("/api/export/gymdeck.json")
	if strings.Contains(file, uid(300)) {
		t.Error("Gelöschtes im Export")
	}

	fresh := newApp(t).setup()
	if got := fresh.importAll(file); got["workouts"] != 2.0 || got["programs"] != 1.0 || got["exercises"] != 14.0 {
		t.Fatal(got)
	}
	if fresh.state() != old.state() {
		t.Fatalf("anderer Stand:\n%s\n%s", fresh.state(), old.state())
	}
	a, b := old.overview(), fresh.overview()
	if !reflect.DeepEqual(a.Goals, b.Goals) || a.NextDayID != b.NextDayID || !reflect.DeepEqual(a.Last, b.Last) {
		t.Fatalf("Ziele oder nächste Einheit weichen ab: %v %v", a, b)
	}
	if got := fresh.importAll(file); got["workouts"] != 0.0 || got["programs"] != 0.0 || got["exercises"] != 0.0 {
		t.Fatal("zweiter Import ändert etwas:", got)
	}
	if fresh.state() != old.state() {
		t.Fatal("zweiter Import hat den Stand verändert")
	}

	// Ein anderer Benutzer derselben Instanz bekommt eine eigene Kopie, das Original bleibt.
	before := old.state()
	max := old.invite("Max")
	max.importAll(file)
	if n := len(max.overview().Workouts); n != 2 {
		t.Fatal(n)
	}
	if got := max.importAll(file); got["workouts"] != 0.0 {
		t.Fatal(got)
	}
	if old.state() != before {
		t.Fatal("Import eines anderen Benutzers hat fremde Daten verändert")
	}
	for _, w := range max.overview().Workouts {
		if w.ID == uid(100) || w.ID == uid(200) {
			t.Fatal("fremde ID übernommen")
		}
	}
}

func TestImportOverwritesOnlyWhatIsChosen(t *testing.T) {
	d := newApp(t).setup()
	d.do("POST", "/api/programs/template", "", 204)
	o := d.overview()
	d.put("/api/workouts/"+uid(100), train(o, 100, "2026-01-05", 5, 12, 11, 9), 204)
	d.put("/api/workouts/"+uid(200), train(o, 200, "2026-01-12", 5, 12), 204)
	file := d.download("/api/export/gymdeck.json")

	// Danach ändert sich beides, und das erste bekommt einen Satz dazu.
	d.put("/api/workouts/"+uid(100), train(o, 100, "2026-01-05", 9, 8, 8, 8, 8), 204)
	d.put("/api/workouts/"+uid(200), train(o, 200, "2026-01-12", 9, 10), 204)
	p := d.previewOf(file)
	if p.Workouts[0].Status != transfer.StatusChanged || p.Workouts[1].Status != transfer.StatusChanged {
		t.Fatal(p.Workouts)
	}
	pick := map[string]transfer.Status{uid(100): transfer.StatusChanged}
	d.upload("/api/import", file, importOptions{Workouts: pick}, 200)
	values := map[string][]int{}
	for _, w := range d.overview().Workouts {
		for _, s := range w.Exercises[0].Done {
			values[w.ID] = append(values[w.ID], s.Value)
		}
	}
	if want := map[string][]int{uid(100): {12, 11, 9}, uid(200): {10}}; !maps.EqualFunc(values, want, func(a, b []int) bool { return reflect.DeepEqual(a, b) }) {
		t.Fatal(values)
	}
	// Inzwischen ist es gleich: Die alte Vorschau gilt nicht mehr.
	d.upload("/api/import", file, importOptions{Workouts: pick}, 409)
	d.upload("/api/import", file, importOptions{Workouts: map[string]transfer.Status{uid(999): transfer.StatusNew}}, 409)

	// Ein Gerät mit älterer Änderung überschreibt den Import nicht.
	d.put("/api/workouts/"+uid(100), train(o, 100, "2026-01-05", 9, 8, 8, 8, 8), 204)
	if p := d.previewOf(file); p.Workouts[0].Status != transfer.StatusSame {
		t.Fatal(p.Workouts[0])
	}
}

func TestImportIsAllOrNothing(t *testing.T) {
	d := newApp(t).setup()
	good := `{"date":"2026-01-05","exercises":[{"name":"Rudern","sets":[{"id":"` + uid(1) + `","kg":40,"reps":10}]}]}`
	d.importAll(`{"format":"gymdeck","version":1,"workouts":[` + good + `]}`)
	before := d.state()

	bad := `{"format":"gymdeck","version":1,"workouts":[{"date":"2026-01-06","exercises":[{"name":"Neu","sets":[{"kg":40,"reps":10}]}]},{"date":"2026-01-07"},{"date":"x"}]}`
	if p := d.previewOf(bad); len(p.Problems) != 1 {
		t.Fatal(p.Problems)
	}
	d.upload("/api/import", bad, importOptions{Programs: true}, 422)

	// Der Satz gehört schon zu einem anderen Training: Der Fehler kommt erst beim Schreiben, nach dem ersten Training.
	stolen := `{"format":"gymdeck","version":1,"workouts":[{"date":"2026-01-06","exercises":[{"name":"Neu","sets":[{"kg":40,"reps":10}]}]},` +
		strings.Replace(good, "2026-01-05", "2026-01-08", 1) + `]}`
	pick := map[string]transfer.Status{}
	for _, w := range d.previewOf(stolen).Workouts {
		pick[w.ID] = w.Status
	}
	d.upload("/api/import", stolen, importOptions{Workouts: pick}, 409)
	if d.state() != before {
		t.Fatal("gescheiterter Import hat etwas hinterlassen")
	}
}

func TestImportLimitsAndLog(t *testing.T) {
	a := newApp(t)
	d := a.setup()
	d.upload("/api/import/preview", strings.Repeat("x", maxImport), nil, 413)
	d.upload("/api/import/preview", strings.Repeat("x", maxImport/2), nil, 200) // größer als sonst erlaubt
	d.do("POST", "/api/import/preview", "{}", 400)
	d.do("PUT", "/api/exercises/"+uid(1), `{"name":"`+strings.Repeat("x", maxBody)+`"}`, 413) // sonst gilt die alte Grenze
	d.upload("/api/import", `{"format":"gymdeck","version":1}`, map[string]any{"fremd": 1}, 400)

	d.importAll(`{"format":"gymdeck","version":1,"workouts":[{"date":"2026-01-05","note":"streng geheim","exercises":[{"name":"Geheimübung","sets":[{"kg":47.5,"reps":13}]}]}]}`)
	d.download("/api/export/workouts.csv")
	for _, secret := range []string{"geheim", "Geheim", "47.5", "47500"} {
		if strings.Contains(a.log.String(), secret) {
			t.Errorf("%q steht im Log", secret)
		}
	}
	for _, e := range []string{"GET /api/export/gymdeck.json", "GET /api/export/workouts.csv", "POST /api/import/preview", "POST /api/import"} {
		method, path, _ := strings.Cut(e, " ")
		(&device{app: a}).do(method, path, "", 401)
	}
}

// Zehn Jahre Training müssen in vertretbarer Zeit und innerhalb der Grenze durchgehen.
func TestImportOfManyYears(t *testing.T) {
	f := transfer.File{Format: "gymdeck", Version: 1}
	reps, kg := 10, transfer.Kg(52500)
	first := time.Date(2016, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range 1500 {
		w := transfer.Workout{Date: first.AddDate(0, 0, 2*i).Format(time.DateOnly), ProgramDay: "Plan A"}
		for e := range 6 {
			x := transfer.WorkoutExercise{Name: fmt.Sprintf("Übung %d", e)}
			for range 3 {
				x.Sets = append(x.Sets, transfer.Set{Kg: &kg, Reps: &reps})
			}
			w.Exercises = append(w.Exercises, x)
		}
		f.Workouts = append(f.Workouts, w)
	}
	b, _ := json.Marshal(f)
	d := newApp(t).setup()
	start := time.Now()
	if got := d.importAll(string(b)); got["workouts"] != 1500.0 {
		t.Fatal(got)
	}
	took := time.Since(start)
	export := d.download("/api/export/gymdeck.json")
	t.Logf("Import %s, Export %.1f MB", took.Round(time.Millisecond), float64(len(export))/(1<<20))
	if len(export) > maxImport {
		t.Error("der eigene Export passt nicht mehr durch den Import")
	}
	if took > 30*time.Second {
		t.Errorf("Import dauert %s", took)
	}
}
