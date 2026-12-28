package api

import (
	"math"
	"net/http"
	"slices"
	"time"

	"github.com/mrcdlm/gymdeck/internal/store"
	"github.com/mrcdlm/gymdeck/internal/training"
)

// volumeBars ist die Zahl der Balken beim Volumen, für Wochen und für Trainings.
const volumeBars = 12

// trailLen ist die Zahl der Trainings in der kleinen Verlaufslinie je Übung.
const trailLen = 12

// strengthJSON ist der Stand einer Übung: letztes Training und Veränderung seit dem ersten.
type strengthJSON struct {
	ID        string           `json:"id"`
	Name      string           `json:"name"`
	Kind      training.Kind    `json:"kind"`
	Measure   training.Measure `json:"measure"`
	First     training.Point   `json:"first"`
	Last      training.Point   `json:"last"`
	Best      training.Point   `json:"best"`
	Workouts  int              `json:"workouts"`
	ChangePct *int             `json:"changePct"` // nil = erst ein Training oder von 0 aus
	Trail     []int            `json:"trail"`     // Messwert der letzten Trainings, ältestes zuerst
}

// strengthOf fasst den Verlauf zusammen. points darf nicht leer sein.
func strengthOf(e store.Exercise, m training.Measure, points []training.Point) strengthJSON {
	out := strengthJSON{ID: e.ID, Name: e.Name, Kind: e.Kind, Measure: m, First: points[0], Last: points[len(points)-1], Best: points[0], Workouts: len(points)}
	for _, p := range points {
		if p.Score > out.Best.Score {
			out.Best = p
		}
	}
	for _, p := range points[max(0, len(points)-trailLen):] {
		out.Trail = append(out.Trail, p.Score)
	}
	if len(points) > 1 && out.First.Score > 0 {
		pct := int(math.Round(100 * (float64(out.Last.Score)/float64(out.First.Score) - 1)))
		out.ChangePct = &pct
	}
	return out
}

// progress liefert Heatmap, Volumen und den Stand je Übung, zuletzt trainierte zuerst.
func (t trainer) progress(w http.ResponseWriter, r *http.Request, l login) {
	exercises, err := t.db.Exercises(r.Context(), l.user.ID)
	if err != nil {
		t.fail(w, r, err)
		return
	}
	sets, err := t.db.WorkingSets(r.Context(), l.user.ID, "")
	if err != nil {
		t.fail(w, r, err)
		return
	}
	today := t.now().In(training.Berlin).Format(time.DateOnly)
	muscles, byExercise := map[string][]string{}, map[string][]training.Done{}
	order := map[string]int{} // Stelle des ersten Satzes im letzten Training
	for i, d := range sets {
		if done := byExercise[d.ExerciseID]; len(done) == 0 || done[len(done)-1].WorkoutID != d.WorkoutID {
			order[d.ExerciseID] = i
		}
		byExercise[d.ExerciseID] = append(byExercise[d.ExerciseID], d)
	}
	strength := []strengthJSON{}
	for _, e := range exercises {
		muscles[e.ID] = e.Muscles
		if m, points := training.Strength(e.Kind, byExercise[e.ID]); len(points) > 0 {
			strength = append(strength, strengthOf(e, m, points))
		}
	}
	slices.SortFunc(strength, func(a, b strengthJSON) int {
		if a.Last.WorkoutID != b.Last.WorkoutID {
			return order[b.ID] - order[a.ID]
		}
		return order[a.ID] - order[b.ID] // innerhalb eines Trainings wie im Plan
	})
	workouts := training.WorkoutVolumes(sets)
	writeJSON(w, http.StatusOK, map[string]any{
		"muscles":   training.Heatmap(sets, muscles, today),
		"exercises": strength,
		"weeks":     training.WeekVolumes(workouts, today, volumeBars),
		"workouts":  workouts[max(0, len(workouts)-volumeBars):],
	})
}

// summary fasst ein Training zusammen. Ohne Arbeitssatz gibt es nichts zu zeigen.
func (t trainer) summary(w http.ResponseWriter, r *http.Request, l login) {
	sets, err := t.db.WorkingSets(r.Context(), l.user.ID, "")
	if err != nil {
		t.fail(w, r, err)
		return
	}
	out, ok := training.Summarize(sets, r.PathValue("id"))
	if !ok {
		t.fail(w, r, store.ErrNotFound)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// exerciseProgress liefert den ganzen Verlauf einer Übung, ältestes Training zuerst.
func (t trainer) exerciseProgress(w http.ResponseWriter, r *http.Request, l login) {
	exercises, err := t.db.Exercises(r.Context(), l.user.ID)
	if err != nil {
		t.fail(w, r, err)
		return
	}
	i := slices.IndexFunc(exercises, func(e store.Exercise) bool { return e.ID == r.PathValue("id") })
	if i < 0 {
		t.fail(w, r, store.ErrNotFound)
		return
	}
	e := exercises[i]
	sets, err := t.db.WorkingSets(r.Context(), l.user.ID, e.ID)
	if err != nil {
		t.fail(w, r, err)
		return
	}
	out := map[string]any{"name": e.Name, "strength": nil, "points": []training.Point{}}
	if m, points := training.Strength(e.Kind, sets); len(points) > 0 {
		out["strength"], out["points"] = strengthOf(e, m, points), points
	}
	writeJSON(w, http.StatusOK, out)
}
