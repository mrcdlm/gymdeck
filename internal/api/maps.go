package api

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/mrcdlm/gymdeck/internal/store"
)

// Kartendaten im Format PMTiles. Sie liegen neben dem Programm und nicht im Image, siehe docs/karte.md.
const (
	mapPath     = "/api/map/"
	baseFile    = "karte.pmtiles"
	terrainFile = "gelaende.pmtiles"
)

// mapper liefert Strecken und Kartendaten. Der Browser liest aus den Dateien nur kleine Ausschnitte über den Range-Header.
// So steht in keiner Adresse und in keinem Log, wo jemand unterwegs war.
type mapper struct {
	trainer
	dir string
}

func (m mapper) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/routes", m.user(m.cardioRoutes))
	mux.HandleFunc("GET /api/routes/{id}", m.user(m.cardioRoute))
	mux.HandleFunc("GET /api/map", m.user(m.available))
	for _, name := range []string{baseFile, terrainFile} {
		mux.HandleFunc("GET "+mapPath+name, m.user(func(w http.ResponseWriter, r *http.Request, _ login) { m.serve(w, r, name) }))
	}
}

type routeJSON struct {
	cardioJSON
	Lines []string `json:"lines"`
}

func (m mapper) cardioRoutes(w http.ResponseWriter, r *http.Request, l login) {
	list, err := m.db.CardioRoutes(r.Context(), l.user.ID)
	if err != nil {
		m.fail(w, r, err)
		return
	}
	out := []routeJSON{}
	for _, c := range list {
		out = append(out, routeJSON{toCardioJSON(c), c.Route})
	}
	writeJSON(w, http.StatusOK, out)
}

func (m mapper) cardioRoute(w http.ResponseWriter, r *http.Request, l login) {
	c, err := m.db.CardioByID(r.Context(), l.user.ID, r.PathValue("id"))
	if err == nil && len(c.Route) == 0 {
		err = store.ErrNotFound
	}
	if err != nil {
		m.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, routeJSON{toCardioJSON(c), c.Route})
}

func (m mapper) available(w http.ResponseWriter, _ *http.Request, _ login) {
	has := func(name string) bool {
		info, err := os.Stat(filepath.Join(m.dir, name))
		return err == nil && info.Mode().IsRegular()
	}
	writeJSON(w, http.StatusOK, map[string]bool{"base": has(baseFile), "terrain": has(terrainFile)})
}

// maxArea begrenzt einen Ausschnitt. Kacheln und Verzeichnisse sind viel kleiner.
const maxArea = 16 << 20

var area = regexp.MustCompile(`^bytes=(\d{1,15})-(\d{1,15})$`)

func (m mapper) serve(w http.ResponseWriter, r *http.Request, name string) {
	// Die Dateien sind mehrere GB groß. Mehrere Bereiche auf einmal oder If-Range lieferten sie ganz.
	limits := area.FindStringSubmatch(r.Header.Get("Range"))
	small := false
	if limits != nil {
		from, _ := strconv.ParseInt(limits[1], 10, 64)
		to, _ := strconv.ParseInt(limits[2], 10, 64)
		small = to-from < maxArea
	}
	if !small || len(r.Header.Values("Range")) > 1 || r.Header.Get("If-Range") != "" {
		writeError(w, http.StatusBadRequest, "Kartendaten gibt es nur in Ausschnitten")
		return
	}
	f, err := os.Open(filepath.Join(m.dir, name))
	if err != nil {
		writeError(w, http.StatusNotFound, "Nicht gefunden")
		return
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		writeError(w, http.StatusNotFound, "Nicht gefunden")
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	// Ausschnitte im Zwischenspeicher bringt Safari durcheinander. Der ETag zeigt, ob die Datei inzwischen eine andere ist.
	h.Set("Cache-Control", "no-store")
	h.Set("ETag", fmt.Sprintf(`"%x-%x"`, info.Size(), info.ModTime().UnixNano()))
	http.ServeContent(w, r, "", info.ModTime(), f)
}
