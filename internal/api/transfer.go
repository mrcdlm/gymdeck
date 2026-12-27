package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/mrcdlm/gymdeck/internal/store"
	"github.com/mrcdlm/gymdeck/internal/training"
	"github.com/mrcdlm/gymdeck/internal/transfer"
)

// maxImport reicht für viele Jahre Training.
const maxImport = 16 << 20

// importWait: So lange wartet ein Import auf einen anderen. Es läuft immer nur einer, weil jeder viel Speicher braucht.
const importWait = 10 * time.Second

// transferer enthält Export und Import der eigenen Daten.
type transferer struct {
	trainer
	slot chan struct{}
}

func (t transferer) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/export/gymdeck.json", t.user(t.exportJSON))
	mux.HandleFunc("GET /api/export/workouts.csv", t.user(t.exportCSV("trainings", transfer.WriteWorkouts)))
	mux.HandleFunc("GET /api/export/cardio.csv", t.user(t.exportCSV("ausdauer", transfer.WriteCardio)))
	mux.HandleFunc("GET /api/export/body_weight.csv", t.user(t.exportCSV("gewicht", transfer.WriteWeight)))
	mux.HandleFunc("POST /api/import/preview", t.user(t.previewImport))
	mux.HandleFunc("POST /api/import", t.user(t.runImport))
}

func (t transferer) export(w http.ResponseWriter, r *http.Request, l login, contentType, name string) (transfer.File, bool) {
	state, err := t.db.Snapshot(r.Context(), l.user.ID)
	if err != nil {
		t.fail(w, r, err)
		return transfer.File{}, false
	}
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Set("Content-Disposition", `attachment; filename="`+name+`"`)
	h.Set("Cache-Control", "no-store")
	return transfer.Export(state, t.now()), true
}

func (t transferer) today() string { return t.now().In(training.Berlin).Format(time.DateOnly) }

func (t transferer) exportJSON(w http.ResponseWriter, r *http.Request, l login) {
	if f, ok := t.export(w, r, l, "application/json; charset=utf-8", "gymdeck-"+t.today()+".json"); ok {
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", " ")
		_ = enc.Encode(f)
	}
}

func (t transferer) exportCSV(name string, write func(io.Writer, transfer.File) error) func(http.ResponseWriter, *http.Request, login) {
	return func(w http.ResponseWriter, r *http.Request, l login) {
		if f, ok := t.export(w, r, l, "text/csv; charset=utf-8", "gymdeck-"+name+"-"+t.today()+".csv"); ok {
			_ = write(w, f)
		}
	}
}

type importOptions struct {
	Mapping  map[string]string          `json:"mapping"`
	Programs bool                       `json:"programs"`
	Entries  map[string]transfer.Status `json:"entries"`
}

// read liest Datei und Auswahl aus dem Formular. release gibt den Platz für den nächsten Import frei.
func (t transferer) read(w http.ResponseWriter, r *http.Request) (p *transfer.Parsed, o importOptions, release func(), ok bool) {
	timeout := time.NewTimer(importWait)
	defer timeout.Stop()
	select {
	case t.slot <- struct{}{}:
	case <-timeout.C:
		writeError(w, http.StatusServiceUnavailable, "Es läuft gerade ein anderer Import, bitte gleich noch einmal versuchen")
		return nil, o, nil, false
	case <-r.Context().Done():
		return nil, o, nil, false
	}
	release = func() { <-t.slot }
	data, err := readForm(r, &o)
	if err != nil {
		release()
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "Die Datei ist zu groß, erlaubt sind 16 MB")
		} else {
			writeError(w, http.StatusBadRequest, "Ungültige Anfrage")
		}
		return nil, o, nil, false
	}
	return transfer.Parse(data, t.now()), o, release, true
}

func readForm(r *http.Request, o *importOptions) ([]byte, error) {
	form, err := r.MultipartReader()
	if err != nil {
		return nil, err
	}
	var data []byte
	for {
		part, err := form.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch part.FormName() {
		case "file":
			if data, err = io.ReadAll(part); err != nil {
				return nil, err
			}
		case "options":
			dec := json.NewDecoder(part)
			dec.DisallowUnknownFields()
			if err := dec.Decode(o); err != nil {
				return nil, err
			}
		default:
			return nil, errors.New("unbekanntes Feld")
		}
	}
	return data, nil
}

func (t transferer) previewImport(w http.ResponseWriter, r *http.Request, l login) {
	file, o, release, ok := t.read(w, r)
	if !ok {
		return
	}
	defer release()
	var preview transfer.Preview
	err := t.db.Import(r.Context(), l.user.ID, t.now(), func(s store.State, taken store.Taken) (_ *store.Changes, err error) {
		preview, _, err = transfer.Build(file, l.user.ID, s, taken, o.Mapping, t.now())
		return nil, err
	})
	if err != nil {
		t.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

var (
	errImportStale   = errors.New("Die Daten haben sich inzwischen geändert, bitte die Vorschau neu laden")
	errImportInvalid = errors.New("Die Datei enthält Fehler, bitte die Vorschau ansehen")
)

func (t transferer) runImport(w http.ResponseWriter, r *http.Request, l login) {
	file, o, release, ok := t.read(w, r)
	if !ok {
		return
	}
	defer release()
	var done store.Changes
	err := t.db.Import(r.Context(), l.user.ID, t.now(), func(s store.State, taken store.Taken) (*store.Changes, error) {
		preview, all, err := transfer.Build(file, l.user.ID, s, taken, o.Mapping, t.now())
		if err != nil {
			return nil, err
		}
		if len(preview.Problems) > 0 {
			return nil, errImportInvalid
		}
		c, ok := all.Select(o.Programs, o.Entries)
		if !ok {
			return nil, errImportStale
		}
		done = *c
		return c, nil
	})
	switch {
	case errors.Is(err, errImportStale):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, errImportInvalid):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusConflict, "Eine ID aus der Datei gehört in gymdeck schon zu einem anderen Eintrag. Es wurde nichts übernommen")
	case err != nil:
		t.fail(w, r, err)
	default:
		// Nur Zahlen, keine Inhalte.
		t.log.Info("Import übernommen", "trainings", len(done.Workouts), "ausdauer", len(done.Cardio), "gewichte", len(done.Weights), "programme", len(done.Programs), "uebungen", len(done.Exercises))
		writeJSON(w, http.StatusOK, map[string]int{
			"workouts": len(done.Workouts), "cardio": len(done.Cardio), "weights": len(done.Weights), "programs": len(done.Programs), "exercises": len(done.Exercises),
		})
	}
}
