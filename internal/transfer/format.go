// Package transfer übersetzt zwischen den Daten eines Benutzers und dem Austauschformat (JSON und CSV).
// Es rechnet nur. Gelesen und geschrieben wird in internal/store.
package transfer

import (
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"time"
)

const (
	formatName    = "gymdeck"
	formatVersion = 1
)

// File ist das Austauschformat. Pflicht ist bei Trainings nur, was man von Hand hinschreiben würde.
// Der Export füllt alles aus, damit ein Import in ein leeres Konto denselben Stand ergibt.
type File struct {
	Format     string     `json:"format"`
	Version    int        `json:"version"`
	ExportedAt string     `json:"exported_at,omitempty"`
	Exercises  []Exercise `json:"exercises"`
	Programs   []Program  `json:"programs"`
	Workouts   []Workout  `json:"workouts"`
	Cardio     []Cardio   `json:"cardio"`
	BodyWeight []Weight   `json:"body_weight"`
}

type Exercise struct {
	ID       string   `json:"id,omitempty"`
	Name     string   `json:"name"`
	Kind     string   `json:"kind"`
	StepKg   Kg       `json:"step_kg"`
	Muscles  []string `json:"muscles"`
	Archived bool     `json:"archived,omitempty"`

	Settings []Setting `json:"settings,omitempty"`

	line int
}

// Setting ist eine frei benannte Einstellung der Übung, z. B. die Sitzhöhe.
type Setting struct {
	Name  string `json:"name"`
	Value string `json:"value,omitempty"`
}

type Program struct {
	ID       string     `json:"id,omitempty"`
	Name     string     `json:"name"`
	Schedule string     `json:"schedule"`
	Active   bool       `json:"active,omitempty"`
	Created  *time.Time `json:"created,omitempty"`
	Days     []Day      `json:"days"`

	line int
}

type Day struct {
	ID        string        `json:"id,omitempty"`
	Name      string        `json:"name"`
	Weekday   int           `json:"weekday,omitempty"`
	Exercises []DayExercise `json:"exercises"`
}

type DayExercise struct {
	ID     string `json:"id,omitempty"`
	Name   string `json:"name"`
	Target Target `json:"target"`
}

// Target ist die Vorgabe. Ohne rest_s gilt die übliche Pause.
type Target struct {
	Sets     int    `json:"sets"`
	Min      int    `json:"min"`
	Max      int    `json:"max"`
	RestS    *int   `json:"rest_s,omitempty"`
	Superset int    `json:"superset,omitempty"`
	Note     string `json:"note,omitempty"`
}

type Workout struct {
	ID           string            `json:"id,omitempty"`
	Date         string            `json:"date"`
	ProgramDay   string            `json:"program_day,omitempty"`
	ProgramDayID string            `json:"program_day_id,omitempty"`
	Start        string            `json:"start,omitempty"` // Zeitpunkt oder nur „18:30“
	End          string            `json:"end,omitempty"`
	DurationMin  *float64          `json:"duration_min,omitempty"` // statt end
	Note         string            `json:"note,omitempty"`
	Source       string            `json:"source,omitempty"`
	Created      *time.Time        `json:"created,omitempty"`
	Exercises    []WorkoutExercise `json:"exercises"`

	line       int
	start, end *time.Time
}

type WorkoutExercise struct {
	ID     string  `json:"id,omitempty"`
	Name   string  `json:"name"`
	Target *Target `json:"target,omitempty"`
	Sets   []Set   `json:"sets"`

	line int // nur bei CSV
}

type Set struct {
	ID      string `json:"id,omitempty"`
	Kg      *Kg    `json:"kg,omitempty"`
	Reps    *int   `json:"reps,omitempty"`
	Seconds *int   `json:"seconds,omitempty"`
	Warmup  bool   `json:"warmup,omitempty"`

	line int // nur bei CSV
}

type Cardio struct {
	ID          string     `json:"id,omitempty"`
	Date        string     `json:"date"`
	Type        string     `json:"type"`
	Start       string     `json:"start,omitempty"`
	DurationMin *float64   `json:"duration_min,omitempty"`
	DistanceKm  *Km        `json:"distance_km,omitempty"`
	AvgHR       *int       `json:"avg_hr,omitempty"`
	MaxHR       *int       `json:"max_hr,omitempty"`
	Note        string     `json:"note,omitempty"`
	Route       []string   `json:"route,omitempty"` // aufgezeichnete Strecke, siehe training.CheckRoute
	Source      string     `json:"source,omitempty"`
	SourceID    string     `json:"source_id,omitempty"` // Kennung bei der Quelle, ersetzt die ID
	Created     *time.Time `json:"created,omitempty"`

	line   int
	start  *time.Time
	device bool // ohne eigene ID, kommt von einem Gerät
}

// seconds ist die Dauer in ganzen Sekunden.
func (c Cardio) seconds() *int {
	if c.DurationMin == nil {
		return nil
	}
	n := int(math.Round(*c.DurationMin * 60))
	return &n
}

// Weight ist das Körpergewicht an einem Tag.
type Weight struct {
	Date   string `json:"date"`
	Kg     Kg     `json:"kg"`
	Source string `json:"source,omitempty"`

	line int
}

// Km ist eine Strecke in Metern, die in der Datei in Kilometern steht. Gerechnet wird wie bei Kg.
type Km = Kg

// Kg ist ein Gewicht in Gramm, das in der Datei in Kilogramm steht.
type Kg int

func (k Kg) String() string { return strconv.FormatFloat(float64(k)/1000, 'f', -1, 64) }

func (k Kg) MarshalJSON() ([]byte, error) { return []byte(k.String()), nil }

func (k *Kg) UnmarshalJSON(b []byte) error {
	var f *float64
	if err := json.Unmarshal(b, &f); err != nil || f == nil {
		return errors.New("Gewicht ist keine Zahl")
	}
	return k.set(*f)
}

func (k *Kg) set(f float64) error {
	if math.IsNaN(f) || math.Abs(f) > 1e6 {
		return errors.New("Gewicht ist zu groß")
	}
	*k = Kg(math.Round(f * 1000))
	return nil
}

// Problem ist ein Fehler in der Datei. Line ist 0, wenn er zu keiner Zeile gehört.
type Problem struct {
	Line int    `json:"line"`
	Text string `json:"text"`
}
