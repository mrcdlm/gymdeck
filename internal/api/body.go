package api

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/mrcdlm/gymdeck/internal/store"
	"github.com/mrcdlm/gymdeck/internal/training"
)

// Seitengrößen der Listen.
const (
	cardioPage = 20
	weekPage   = 12
)

func (t trainer) bodyRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/calendar", t.user(t.calendar))
	mux.HandleFunc("GET /api/progress", t.user(t.progress))
	mux.HandleFunc("GET /api/progress/exercises/{id}", t.user(t.exerciseProgress))
	mux.HandleFunc("GET /api/cardio", t.user(t.cardio))
	mux.HandleFunc("PUT /api/cardio/{id}", t.user(t.saveCardio))
	mux.HandleFunc("DELETE /api/cardio/{id}", t.user(t.deleteCardio))
	mux.HandleFunc("GET /api/body-weight", t.user(t.weights))
	mux.HandleFunc("PUT /api/body-weight/{date}", t.user(t.saveWeight))
	mux.HandleFunc("DELETE /api/body-weight/{date}", t.user(t.deleteWeight))
}

type cardioInput struct {
	Type      training.CardioType `json:"type"`
	Date      string              `json:"date"`
	Time      string              `json:"time"` // „18:30“ in Deutschland, leer = unbekannt
	DurationS *int                `json:"durationS"`
	DistanceM *int                `json:"distanceM"`
	AvgHR     *int                `json:"avgHr"`
	MaxHR     *int                `json:"maxHr"`
	Note      string              `json:"note"`
}

type cardioJSON struct {
	ID string `json:"id"`
	cardioInput
	Source string `json:"source"`
	Route  bool   `json:"route"` // Es gibt eine aufgezeichnete Strecke
	training.Speed
}

func toCardioJSON(c store.Cardio) cardioJSON {
	out := cardioJSON{ID: c.ID, Source: c.Source, Route: len(c.Route) > 0, cardioInput: cardioInput{
		Type: c.Type, Date: c.Date, DurationS: c.DurationS, DistanceM: c.DistanceM, AvgHR: c.AvgHR, MaxHR: c.MaxHR, Note: c.Note,
	}}
	if c.StartedAt != nil {
		out.Time = c.StartedAt.In(training.Berlin).Format("15:04")
	}
	if c.DurationS != nil && c.DistanceM != nil {
		out.Speed = training.SpeedOf(c.Type, *c.DurationS, *c.DistanceM)
	}
	return out
}

func (t trainer) cardio(w http.ResponseWriter, r *http.Request, l login) {
	offset, ok := offsetOf(w, r)
	if !ok {
		return
	}
	// Einer mehr zeigt, ob es weitergeht.
	list, err := t.db.Cardio(r.Context(), l.user.ID, cardioPage+1, offset)
	if err != nil {
		t.fail(w, r, err)
		return
	}
	more := len(list) > cardioPage
	entries := []cardioJSON{}
	for _, c := range list[:min(len(list), cardioPage)] {
		entries = append(entries, toCardioJSON(c))
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries, "more": more})
}

func offsetOf(w http.ResponseWriter, r *http.Request) (int, bool) {
	text := r.URL.Query().Get("offset")
	if text == "" {
		return 0, true
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < 0 {
		writeError(w, http.StatusBadRequest, "Ungültige Anfrage")
		return 0, false
	}
	return n, true
}

func (t trainer) saveCardio(w http.ResponseWriter, r *http.Request, l login) {
	var in cardioInput
	if !readJSON(w, r, &in) {
		return
	}
	id := r.PathValue("id")
	c := &check{}
	c.id(id)
	c.that(in.Type.Valid(), "Unbekannte Art")
	c.day(in.Date, t.now())
	c.that(in.DurationS != nil || in.DistanceM != nil, "Dauer oder Strecke fehlt")
	c.optional("Dauer in Sekunden", in.DurationS, 1, 24*60*60)
	c.optional("Strecke in Metern", in.DistanceM, 1, 1_000_000)
	c.optional("Durchschnittspuls", in.AvgHR, 30, 250)
	c.optional("Höchstpuls", in.MaxHR, 30, 250)
	c.that(in.AvgHR == nil || in.MaxHR == nil || *in.AvgHR <= *in.MaxHR, "Der Durchschnittspuls liegt über dem Höchstpuls")
	c.text("Notiz", in.Note, 0, 2000)
	var start *time.Time
	if in.Time != "" {
		at, err := time.ParseInLocation("2006-01-02 15:04", in.Date+" "+in.Time, training.Berlin)
		c.that(err == nil, "Ungültige Uhrzeit")
		start = &at
	}
	if c.failed(w) {
		return
	}
	// Eine Uhr liefert den Beginn auf die Sekunde. Der bleibt, solange Tag und Uhrzeit dieselben sind.
	old, err := t.db.CardioByID(r.Context(), l.user.ID, id)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		t.fail(w, r, err)
		return
	}
	if before := toCardioJSON(old); before.Date == in.Date && before.Time == in.Time {
		start = old.StartedAt
	}
	t.done(w, r, t.db.SaveCardio(r.Context(), l.user.ID, store.Cardio{
		ID: id, Type: in.Type, Date: in.Date, StartedAt: start, DurationS: in.DurationS, DistanceM: in.DistanceM,
		AvgHR: in.AvgHR, MaxHR: in.MaxHR, Note: in.Note, CreatedAt: t.now(),
	}))
}

func (t trainer) deleteCardio(w http.ResponseWriter, r *http.Request, l login) {
	t.done(w, r, t.db.DeleteCardio(r.Context(), l.user.ID, r.PathValue("id")))
}

func (t trainer) weights(w http.ResponseWriter, r *http.Request, l login) {
	offset, ok := offsetOf(w, r)
	if !ok {
		return
	}
	days, err := t.db.Weights(r.Context(), l.user.ID)
	if err != nil {
		t.fail(w, r, err)
		return
	}
	weeks := training.Weeks(days)
	from := min(offset, len(weeks))
	to := min(from+weekPage, len(weeks))
	writeJSON(w, http.StatusOK, map[string]any{
		"entries": weeks[from:to], "more": to < len(weeks),
		"trend": training.WeightTrend(weeks, t.now().In(training.Berlin).Format(time.DateOnly)),
	})
}

func (t trainer) saveWeight(w http.ResponseWriter, r *http.Request, l login) {
	var in struct{ WeightG int }
	if !readJSON(w, r, &in) {
		return
	}
	date := r.PathValue("date")
	c := &check{}
	c.day(date, t.now())
	c.that(in.WeightG >= training.MinWeightG && in.WeightG <= training.MaxWeightG, "Das Gewicht muss zwischen 20 und 400 kg liegen")
	if c.failed(w) {
		return
	}
	t.done(w, r, t.db.SaveWeight(r.Context(), l.user.ID, store.Weight{Date: date, WeightG: in.WeightG}))
}

func (t trainer) deleteWeight(w http.ResponseWriter, r *http.Request, l login) {
	t.done(w, r, t.db.DeleteWeight(r.Context(), l.user.ID, r.PathValue("date")))
}

func (c *check) optional(what string, n *int, low, high int) {
	if n != nil {
		c.number(what, *n, low, high)
	}
}

// day prüft ein Datum. Ein Tag Spielraum, falls die Uhr des Geräts vorgeht.
func (c *check) day(date string, now time.Time) {
	_, err := time.Parse(time.DateOnly, date)
	c.that(err == nil, "Ungültiges Datum")
	c.that(date >= training.FirstDay, "Das Datum liegt zu weit zurück")
	c.that(date <= now.In(training.Berlin).AddDate(0, 0, 1).Format(time.DateOnly), "Das Datum liegt in der Zukunft")
}
