package training

import (
	"math"
	"slices"
	"time"
)

// Done ist ein Arbeitssatz mit seinem Training. Aufwärmsätze kommen hier nie vor.
type Done struct {
	WorkoutID  string
	Date       string
	DayID      string // leer = frei oder die Einheit gibt es nicht mehr
	Day        string // Name der Einheit
	ExerciseID string
	Kind       Kind
	WeightG    int
	Value      int
}

// OneRepMax schätzt nach Epley das Gewicht für eine einzige Wiederholung.
func OneRepMax(weightG, reps int) int {
	switch {
	case reps <= 0:
		return 0
	case reps == 1:
		return weightG
	}
	return int(math.Round(float64(weightG) * (1 + float64(reps)/30)))
}

// Volume ist kg × Wdh in Gramm. Bei Körpergewicht zählt nur das Zusatzgewicht, Übungen auf Zeit haben keins.
func (d Done) Volume() int {
	if d.Kind == KindTime {
		return 0
	}
	return d.WeightG * d.Value
}

// Measure sagt, woran sich der Fortschritt einer Übung ablesen lässt.
type Measure string

const (
	MeasureOneRepMax Measure = "oneRepMax" // Gramm
	MeasureExtra     Measure = "extra"     // Zusatzgewicht in Gramm
	MeasureReps      Measure = "reps"
	MeasureSeconds   Measure = "seconds"
)

// Point ist der beste Satz einer Übung in einem Training.
type Point struct {
	WorkoutID string `json:"workoutId"`
	Date      string `json:"date"`
	Day       string `json:"day"`
	Score     int    `json:"score"`
	WeightG   int    `json:"weightG"`
	Value     int    `json:"value"`
	VolumeG   int    `json:"volumeG"` // alle Sätze der Übung in diesem Training
}

// Strength liefert den Verlauf einer Übung, je Training einen Punkt. sets sind die Sätze nur dieser Übung, älteste zuerst.
// Bei Körpergewicht zählt das Zusatzgewicht, sobald es je eines gab, sonst die Wiederholungen. Eine Mischung
// sähe nach jeder Steigerung des Gewichts wie ein Rückschritt aus.
func Strength(kind Kind, sets []Done) (Measure, []Point) {
	measure := MeasureOneRepMax
	switch {
	case kind == KindTime:
		measure = MeasureSeconds
	case kind == KindBodyweight && slices.ContainsFunc(sets, func(d Done) bool { return d.WeightG > 0 && d.Value > 0 }):
		measure = MeasureExtra
	case kind == KindBodyweight:
		measure = MeasureReps
	}
	points := []Point{}
	for _, d := range sets {
		if d.Value <= 0 {
			continue // nichts geschafft
		}
		score := d.Value
		switch measure {
		case MeasureOneRepMax:
			score = OneRepMax(d.WeightG, d.Value)
		case MeasureExtra:
			score = d.WeightG
		}
		if n := len(points); n == 0 || points[n-1].WorkoutID != d.WorkoutID {
			points = append(points, Point{WorkoutID: d.WorkoutID, Date: d.Date, Day: d.Day, Score: -1})
		}
		p := &points[len(points)-1]
		p.VolumeG += d.Volume()
		if score > p.Score || score == p.Score && d.Value > p.Value {
			p.Score, p.WeightG, p.Value = score, d.WeightG, d.Value
		}
	}
	return measure, points
}

// HeatDays ist der Zeitraum der Heatmap, heute eingeschlossen.
const HeatDays = 28

// Muscle zählt die Sätze einer Muskelgruppe. Level ist die Stufe der Farbe, 0 = untrainiert.
type Muscle struct {
	Name  string `json:"name"`
	Sets  int    `json:"sets"`
	Level int    `json:"level"`
	// Exercises sind die Übungen hinter der Zahl, die mit den meisten Sätzen zuerst.
	Exercises []ExerciseSets `json:"exercises"`
}

// ExerciseSets zählt die Sätze einer Übung.
type ExerciseSets struct {
	ID   string `json:"id"`
	Sets int    `json:"sets"`
}

// Heatmap zählt jeden Satz der letzten 28 Tage für jede zugeordnete Muskelgruppe voll. muscles gilt je Übung.
func Heatmap(sets []Done, muscles map[string][]string, today string) []Muscle {
	from := addDays(today, 1-HeatDays)
	count := map[string]int{}
	parts := map[string][]ExerciseSets{}
	for _, d := range sets {
		if d.Date < from || d.Date > today {
			continue
		}
		for _, m := range muscles[d.ExerciseID] {
			count[m]++
			i := slices.IndexFunc(parts[m], func(e ExerciseSets) bool { return e.ID == d.ExerciseID })
			if i < 0 {
				i = len(parts[m])
				parts[m] = append(parts[m], ExerciseSets{ID: d.ExerciseID})
			}
			parts[m][i].Sets++
		}
	}
	out := make([]Muscle, 0, len(Muscles))
	for _, name := range Muscles {
		slices.SortStableFunc(parts[name], func(a, b ExerciseSets) int { return b.Sets - a.Sets })
		out = append(out, Muscle{Name: name, Sets: count[name], Level: heatLevel(count[name]), Exercises: append([]ExerciseSets{}, parts[name]...)})
	}
	return out
}

func heatLevel(sets int) int {
	switch {
	case sets == 0:
		return 0
	case sets < 8:
		return 1
	case sets < 16:
		return 2
	}
	return 3
}

// WorkoutVolume ist das Volumen eines Trainings.
type WorkoutVolume struct {
	ID      string `json:"id"`
	Date    string `json:"date"`
	Day     string `json:"day"`
	VolumeG int    `json:"volumeG"`
}

// WorkoutVolumes erwartet die Sätze nach Trainings geordnet und behält die Reihenfolge.
func WorkoutVolumes(sets []Done) []WorkoutVolume {
	out := []WorkoutVolume{}
	for _, d := range sets {
		if n := len(out); n == 0 || out[n-1].ID != d.WorkoutID {
			out = append(out, WorkoutVolume{ID: d.WorkoutID, Date: d.Date, Day: d.Day})
		}
		out[len(out)-1].VolumeG += d.Volume()
	}
	return out
}

// WeekVolume ist das Volumen einer Woche (Mo–So).
type WeekVolume struct {
	Monday   string `json:"monday"`
	Workouts int    `json:"workouts"`
	VolumeG  int    `json:"volumeG"`
}

// WeekVolumes liefert höchstens die letzten n Wochen bis heute, älteste zuerst. Wochen ohne Training
// zählen mit 0, aber nicht vor dem ersten Training.
func WeekVolumes(workouts []WorkoutVolume, today string, n int) []WeekVolume {
	out := []WeekVolume{}
	if len(workouts) == 0 {
		return out
	}
	this := Monday(today)
	from := max(Monday(workouts[0].Date), addDays(this, -7*(n-1)))
	for m := from; m <= this; m = addDays(m, 7) {
		out = append(out, WeekVolume{Monday: m})
	}
	for _, w := range workouts {
		i := slices.IndexFunc(out, func(x WeekVolume) bool { return x.Monday == Monday(w.Date) })
		if i >= 0 {
			out[i].Workouts++
			out[i].VolumeG += w.VolumeG
		}
	}
	return out
}

// addDays verschiebt ein Datum. Ein ungültiges kommt unverändert zurück.
func addDays(date string, n int) string {
	t, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, n).Format(time.DateOnly)
}
