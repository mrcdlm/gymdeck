package api

import (
	"net/http"
	"time"

	"github.com/mrcdlm/gymdeck/internal/store"
)

// maxCalendarDays reicht für einen Monat samt den angefangenen Wochen davor und danach.
const maxCalendarDays = 62

// calendar liefert, was in einem Zeitraum trainiert wurde.
func (t trainer) calendar(w http.ResponseWriter, r *http.Request, l login) {
	from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
	first, err1 := time.Parse(time.DateOnly, from)
	last, err2 := time.Parse(time.DateOnly, to)
	if err1 != nil || err2 != nil || last.Before(first) || !last.Before(first.AddDate(0, 0, maxCalendarDays)) {
		writeError(w, http.StatusBadRequest, "Ungültiger Zeitraum")
		return
	}
	workouts, err := t.db.CalendarWorkouts(r.Context(), l.user.ID, from, to)
	if err != nil {
		t.fail(w, r, err)
		return
	}
	list, err := t.db.CardioBetween(r.Context(), l.user.ID, from, to)
	if err != nil {
		t.fail(w, r, err)
		return
	}
	cardio := []cardioJSON{}
	for _, c := range list {
		cardio = append(cardio, toCardioJSON(c))
	}
	writeJSON(w, http.StatusOK, map[string]any{"workouts": append([]store.CalendarWorkout{}, workouts...), "cardio": cardio})
}
