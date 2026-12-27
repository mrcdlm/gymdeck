package transfer

import (
	"encoding/csv"
	"io"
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
		Exercises: []Exercise{}, Programs: []Program{}, Workouts: []Workout{},
	}
	names := map[string]string{}
	kinds := map[string]training.Kind{}
	for _, e := range s.Exercises {
		names[e.ID], kinds[e.ID] = e.Name, e.Kind
		f.Exercises = append(f.Exercises, Exercise{ID: e.ID, Name: e.Name, Kind: string(e.Kind), StepKg: Kg(e.StepG), Muscles: e.Muscles, Archived: e.Archived})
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

// WriteCSV schreibt eine Zeile je Satz, passend für ein deutsches Excel: Semikolon, Dezimalkomma, UTF-8 mit BOM.
func WriteCSV(out io.Writer, f File) error {
	if _, err := io.WriteString(out, "\ufeff"); err != nil {
		return err
	}
	w := csv.NewWriter(out)
	w.Comma, w.UseCRLF = ';', true
	_ = w.Write(csvColumns)
	number := func(n *int) string {
		if n == nil {
			return ""
		}
		return strconv.Itoa(*n)
	}
	for _, x := range f.Workouts {
		note := x.Note
		for _, e := range x.Exercises {
			for i, s := range e.Sets {
				kg, warmup := "", ""
				if s.Kg != nil {
					kg = strings.Replace(s.Kg.String(), ".", ",", 1)
				}
				if s.Warmup {
					warmup = "ja"
				}
				_ = w.Write([]string{x.Date, escape(x.ProgramDay), escape(e.Name), strconv.Itoa(i + 1), kg, number(s.Reps), number(s.Seconds), warmup, escape(note)})
				note = "" // steht nur in der ersten Zeile
			}
		}
	}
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
