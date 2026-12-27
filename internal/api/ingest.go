package api

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/mrcdlm/gymdeck/internal/auth"
	"github.com/mrcdlm/gymdeck/internal/ingest"
	"github.com/mrcdlm/gymdeck/internal/store"
	"github.com/mrcdlm/gymdeck/internal/training"
)

func (t trainer) ingestRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/tokens", t.user(t.tokens))
	mux.HandleFunc("POST /api/tokens", t.user(t.createToken))
	mux.HandleFunc("DELETE /api/tokens/{id}", t.user(t.deleteToken))
	mux.HandleFunc("POST /api/ingest/cardio", t.source(t.ingestCardio))
}

type tokenJSON struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
}

func (t trainer) tokens(w http.ResponseWriter, r *http.Request, l login) {
	list, err := t.db.Tokens(r.Context(), l.user.ID)
	if err != nil {
		t.fail(w, r, err)
		return
	}
	out := []tokenJSON{}
	for _, x := range list {
		out = append(out, tokenJSON{x.ID, x.Name, x.CreatedAt, x.LastUsedAt})
	}
	writeJSON(w, http.StatusOK, out)
}

func (t trainer) createToken(w http.ResponseWriter, r *http.Request, l login) {
	var in struct{ Name string }
	if !readJSON(w, r, &in) {
		return
	}
	c := &check{}
	in.Name = strings.TrimSpace(in.Name)
	c.text("Name", in.Name, 1, 40)
	if c.failed(w) {
		return
	}
	token, err := t.auth.CreateToken(r.Context(), l.user.ID, in.Name, "apple_health")
	if errors.Is(err, store.ErrTooManyTokens) {
		writeError(w, http.StatusConflict, "Es gibt schon 10 Schlüssel. Lösche zuerst einen, den du nicht mehr brauchst")
		return
	}
	if err != nil {
		t.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": token})
}

func (t trainer) deleteToken(w http.ResponseWriter, r *http.Request, l login) {
	t.done(w, r, t.db.DeleteToken(r.Context(), l.user.ID, r.PathValue("id")))
}

// source lässt nur Anfragen mit einem Schlüssel durch. Eine Sitzung zählt hier nicht, und der Schlüssel zählt sonst nirgends.
func (t trainer) source(next func(http.ResponseWriter, *http.Request, store.Token)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		kind, value, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		x, err := store.Token{}, store.ErrNotFound
		if strings.EqualFold(kind, "Bearer") {
			x, err = t.auth.Token(r.Context(), strings.TrimSpace(value))
		}
		switch {
		case errors.Is(err, store.ErrNotFound):
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeError(w, http.StatusUnauthorized, "Der Schlüssel fehlt oder ist ungültig")
		case err != nil:
			t.fail(w, r, err)
		default:
			next(w, r, x)
		}
	}
}

func (t trainer) ingestCardio(w http.ResponseWriter, r *http.Request, x store.Token) {
	data, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "Die Lieferung ist zu groß")
		return
	}
	now := t.now()
	list, short, err := ingest.Parse(data, x.Source, now)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	// Einen Tag Spielraum: Eine Einheit kann über Mitternacht gehen.
	from, to := "9999", ""
	for _, c := range list {
		day := c.StartedAt.In(training.Berlin)
		from, to = min(from, day.AddDate(0, 0, -1).Format(time.DateOnly)), max(to, day.AddDate(0, 0, 1).Format(time.DateOnly))
	}
	var result ingest.Result
	err = t.db.Deliver(r.Context(), x, from, to, now, func(known []store.Cardio) (changes []store.Cardio) {
		changes, result = ingest.Merge(known, list, auth.NewID)
		return changes
	})
	if errors.Is(err, store.ErrNotFound) { // Schlüssel gerade gelöscht
		writeError(w, http.StatusUnauthorized, "Der Schlüssel fehlt oder ist ungültig")
		return
	}
	if err != nil {
		t.fail(w, r, err)
		return
	}
	result.Ignored += short
	// Nur Zahlen, keine Inhalte.
	t.log.Info("Daten empfangen", "quelle", x.Source, "neu", result.Created, "ergaenzt", result.Updated, "unveraendert", result.Unchanged, "ausgelassen", result.Ignored)
	writeJSON(w, http.StatusOK, result)
}
