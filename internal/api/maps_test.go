package api

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Erfundene Strecke.
const (
	routeLine = "_p~iF~ps|U_ulLnnqC_mqNvxq`@"
	routeFile = `{"format":"gymdeck","version":1,"cardio":[{"source":"apple_health","source_id":"a","date":"2026-01-05","type":"run","duration_min":30,"note":"erfundene-notiz","route":["` + routeLine + `"]}]}`
)

func (d *device) routes() string {
	d.t.Helper()
	r := httptest.NewRequest("GET", "/api/routes", nil)
	r.AddCookie(d.cookie)
	w := httptest.NewRecorder()
	d.h.ServeHTTP(w, r)
	return strings.TrimSpace(w.Body.String())
}

func TestRoutes(t *testing.T) {
	d := newApp(t).setup()
	d.do("PUT", "/api/cardio/"+uid(1), run, 204)
	d.do("GET", "/api/routes/"+uid(1), "", 404) // ohne Strecke
	if got := d.routes(); got != "[]" {
		t.Fatal(got)
	}
	d.importAll(routeFile)
	list := d.cardioList("").Entries
	var id string
	for _, e := range list {
		if e.Route {
			id = e.ID
		}
	}
	if len(list) != 2 || id == "" || id == uid(1) {
		t.Fatalf("%+v", list)
	}
	lines := func() any { return d.do("GET", "/api/routes/"+id, "", 200)["lines"].([]any)[0] }
	if lines() != routeLine || !strings.Contains(d.routes(), id) || strings.Contains(d.routes(), uid(1)) {
		t.Fatal(d.routes())
	}

	// Beim Ändern bleibt die Strecke, denn das Formular kennt sie nicht.
	d.do("PUT", "/api/cardio/"+id, run, 204)
	if lines() != routeLine {
		t.Error("Strecke beim Ändern verloren")
	}
	if file := d.download("/api/export/gymdeck.json"); !strings.Contains(file, routeLine) {
		t.Error("Strecke fehlt im Export")
	}
	if strings.Contains(d.log.String(), routeLine) {
		t.Error("Strecke im Log")
	}

	max := d.invite("Max")
	max.do("GET", "/api/routes/"+id, "", 404)
	if got := max.routes(); got != "[]" {
		t.Error("fremde Strecke sichtbar:", got)
	}

	// Gelöscht heißt hier wirklich weg: Auch nach dem Zurückholen von Hand ist keine Strecke mehr da.
	d.do("DELETE", "/api/cardio/"+id, "", 204)
	d.do("GET", "/api/routes/"+id, "", 404)
	d.do("PUT", "/api/cardio/"+id, run, 204)
	d.do("GET", "/api/routes/"+id, "", 404)
}

func TestMapFiles(t *testing.T) {
	d := newApp(t).setup()
	read := func(path, area, match string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		r.AddCookie(d.cookie)
		if area != "" {
			r.Header.Set("Range", area)
		}
		if match != "" {
			r.Header.Set("If-Match", match)
		}
		w := httptest.NewRecorder()
		d.h.ServeHTTP(w, r)
		return w
	}
	const file = "/api/map/karte.pmtiles"
	if got := d.do("GET", "/api/map", "", 200); got["base"] != false || got["terrain"] != false {
		t.Fatal(got)
	}
	if w := read(file, "bytes=0-3", ""); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if err := os.WriteFile(filepath.Join(d.maps, "karte.pmtiles"), []byte("PMTiles und mehr"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := d.do("GET", "/api/map", "", 200); got["base"] != true || got["terrain"] != false {
		t.Fatal(got)
	}
	d.log.Reset()
	w := read(file, "bytes=2-6", "")
	etag := w.Header().Get("ETag")
	if w.Code != 206 || w.Body.String() != "Tiles" || etag == "" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %q %v", w.Code, w.Body, w.Header())
	}
	if d.log.Len() > 0 {
		t.Error("Ausschnitte im Log:", d.log.String())
	}
	for name, c := range map[string]struct {
		path, area, match string
		want              int
	}{
		"unverändert":       {file, "bytes=0-3", etag, 206},
		"inzwischen anders": {file, "bytes=0-3", `"alt"`, 412},
		"hinter dem Ende":   {file, "bytes=100-200", "", 416},
		"alles auf einmal":  {file, "", "", 400},
		"bis zum Ende":      {file, "bytes=0-", "", 400},
		"mehrere":           {file, "bytes=0-3,5-6", "", 400},
		"zu groß":           {file, "bytes=0-99999999", "", 400},
		"fehlt":             {"/api/map/gelaende.pmtiles", "bytes=0-3", "", 404},
		"andere Datei":      {"/api/map/gymdeck.db", "bytes=0-3", "", 404},
	} {
		if w := read(c.path, c.area, c.match); w.Code != c.want {
			t.Errorf("%s: %d statt %d", name, w.Code, c.want)
		}
	}
	d.cookie = nil
	d.do("GET", "/api/map", "", 401)
	d.do("GET", file, "", 401)
}
