package transfer

import (
	"encoding/csv"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/mrcdlm/gymdeck/internal/store"
	"github.com/mrcdlm/gymdeck/internal/training"
)

// Export schreibt alle Daten eines Benutzers ins Austauschformat. Gelöschtes fehlt.
func Export(s store.State, now time.Time) File {
	f := File{
		Format: formatName, Version: formatVersion, ExportedAt: now.UTC().Format(time.RFC3339),
		Exercises: []Exercise{}, Programs: []Program{}, Workouts: []Workout{}, Cardio: []Cardio{}, BodyWeight: []Weight{},
	}
	names := map[string]string{}
	kinds := map[string]training.Kind{}
	for _, e := range s.Exercises {
		names[e.ID], kinds[e.ID] = e.Name, e.Kind
		out := Exercise{ID: e.ID, Name: e.Name, Kind: string(e.Kind), StepKg: Kg(e.StepG), Muscles: e.Muscles, Archived: e.Archived}
		for _, x := range e.Settings {
			out.Settings = append(out.Settings, Setting(x))
		}
		f.Exercises = append(f.Exercises, out)
	}
	for _, p := range s.Programs {
		out := Program{ID: p.ID, Name: p.Name, Schedule: string(p.Schedule), Active: p.Active, Created: &p.CreatedAt, Days: []Day{}}
		for _, d := range p.Days {
			day := Day{ID: d.ID, Name: d.Name, Weekday: d.Weekday, Exercises: []DayExercise{}}
			for _, e := range d.Exercises {
				day.Exercises = append(day.Exercises, DayExercise{e.ID, names[e.ExerciseID], toTarget(e.Plan)})
			}
			out.Days = append(out.Days, day)
		}
		f.Programs = append(f.Programs, out)
	}
	for _, w := range s.Workouts {
		if w.Deleted {
			continue
		}
		out := Workout{
			ID: w.ID, Date: w.Date, ProgramDay: w.DayName, ProgramDayID: w.DayID, Start: moment(w.StartedAt), End: moment(w.EndedAt),
			Note: w.Note, Source: w.Source, Created: &w.CreatedAt, Exercises: []WorkoutExercise{},
		}
		for _, e := range w.Exercises {
			target := toTarget(e.Plan)
			exercise := WorkoutExercise{ID: e.ID, Name: names[e.ExerciseID], Target: &target, Sets: []Set{}}
			for _, x := range e.Done {
				exercise.Sets = append(exercise.Sets, toSet(x, kinds[e.ExerciseID]))
			}
			out.Exercises = append(out.Exercises, exercise)
		}
		f.Workouts = append(f.Workouts, out)
	}
	for _, c := range s.Cardio {
		if c.Deleted {
			continue
		}
		out := Cardio{ID: c.ID, Date: c.Date, Type: string(c.Type), Start: moment(c.StartedAt), AvgHR: c.AvgHR, MaxHR: c.MaxHR, Note: c.Note, Route: c.Route, Source: c.Source, Created: &c.CreatedAt}
		if c.DurationS != nil {
			minutes := math.Round(float64(*c.DurationS)/60*10_000) / 10_000 // genau genug für ganze Sekunden
			out.DurationMin = &minutes
		}
		if c.DistanceM != nil {
			km := Km(*c.DistanceM)
			out.DistanceKm = &km
		}
		if c.SourceID != nil {
			out.SourceID = *c.SourceID
		}
		f.Cardio = append(f.Cardio, out)
	}
	for _, w := range s.Weights {
		if !w.Deleted {
			f.BodyWeight = append(f.BodyWeight, Weight{Date: w.Date, Kg: Kg(w.WeightG), Source: w.Source})
		}
	}
	return f
}

func toTarget(p store.Plan) Target {
	return Target{Sets: p.Sets, Min: p.Min, Max: p.Max, RestS: &p.RestS, Superset: p.Superset, Note: p.Note}
}

func toSet(x store.WorkoutSet, kind training.Kind) Set {
	s := Set{ID: x.ID, Warmup: x.Warmup}
	if kind == training.KindWeight || x.WeightG > 0 {
		kg := Kg(x.WeightG)
		s.Kg = &kg
	}
	if kind == training.KindTime {
		s.Seconds = &x.Value
	} else {
		s.Reps = &x.Value
	}
	return s
}

func moment(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// WriteCardio schreibt eine Zeile je Ausdauereinheit.
func WriteCardio(out io.Writer, f File) error {
	return writeCSV(out, cardioColumns, func(w *csv.Writer) {
		for _, c := range f.Cardio {
			minutes, km := "", ""
			if c.DurationMin != nil {
				minutes = comma(strconv.FormatFloat(*c.DurationMin, 'f', -1, 64))
			}
			if c.DistanceKm != nil {
				km = comma(c.DistanceKm.String())
			}
			_ = w.Write([]string{c.Date, c.Type, minutes, km, number(c.AvgHR), number(c.MaxHR), escape(c.Note)})
		}
	})
}

// WriteWeight schreibt eine Zeile je Tag.
func WriteWeight(out io.Writer, f File) error {
	return writeCSV(out, weightColumns, func(w *csv.Writer) {
		for _, x := range f.BodyWeight {
			_ = w.Write([]string{x.Date, comma(x.Kg.String())})
		}
	})
}

// WriteWorkouts schreibt eine Zeile je Satz.
func WriteWorkouts(out io.Writer, f File) error {
	return writeCSV(out, workoutColumns, func(w *csv.Writer) {
		for _, x := range f.Workouts {
			note := x.Note
			for _, e := range x.Exercises {
				for i, s := range e.Sets {
					kg, warmup := "", ""
					if s.Kg != nil {
						kg = comma(s.Kg.String())
					}
					if s.Warmup {
						warmup = "ja"
					}
					_ = w.Write([]string{x.Date, escape(x.ProgramDay), escape(e.Name), strconv.Itoa(i + 1), kg, number(s.Reps), number(s.Seconds), warmup, escape(note)})
					note = "" // steht nur in der ersten Zeile
				}
			}
		}
	})
}

func comma(s string) string { return strings.Replace(s, ".", ",", 1) }

func number(n *int) string {
	if n == nil {
		return ""
	}
	return strconv.Itoa(*n)
}

// writeCSV passt für ein deutsches Excel: Semikolon, Dezimalkomma, UTF-8 mit BOM.
func writeCSV(out io.Writer, columns []string, rows func(*csv.Writer)) error {
	if _, err := io.WriteString(out, "\ufeff"); err != nil {
		return err
	}
	w := csv.NewWriter(out)
	w.Comma, w.UseCRLF = ';', true
	_ = w.Write(columns)
	rows(w)
	w.Flush()
	return w.Error()
}

// escape verhindert, dass Excel einen Text wie „=1+1“ als Formel ausführt. unescape macht es beim Lesen rückgängig.
func escape(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func unescape(s string) string {
	if len(s) > 1 && s[0] == '\'' && strings.ContainsRune("=+-@", rune(s[1])) {
		return s[1:]
	}
	return s
}
