// Package training enthält die Fachregeln als reine Funktionen, ohne Datenbank und ohne Uhr.
package training

import "slices"

// Kind ist die Satzart einer Übung.
type Kind string

const (
	KindWeight     Kind = "weight"     // Gewicht × Wiederholungen
	KindBodyweight Kind = "bodyweight" // Körpergewicht, Gewicht ist das Zusatzgewicht
	KindTime       Kind = "time"       // Sekunden statt Wiederholungen
)

func (k Kind) Valid() bool { return k == KindWeight || k == KindBodyweight || k == KindTime }

// Muscles sind alle Muskelgruppen in der Reihenfolge der Anzeige.
var Muscles = []string{
	"Brust", "Rücken", "unterer Rücken", "Schultern", "Bizeps", "Trizeps", "Unterarme",
	"Bauch", "Oberschenkel vorne", "Oberschenkel hinten", "Gesäß", "Waden",
}

// Set ist ein absolvierter Satz. Value sind Wiederholungen, bei Übungen auf Zeit Sekunden.
type Set struct {
	WeightG int
	Value   int
	Warmup  bool
}

// Target ist die Vorgabe aus dem Plan: Zahl der Sätze und Bereich.
type Target struct{ Sets, Min, Max int }

// Goal ist der Vorschlag fürs nächste Mal.
type Goal struct {
	WeightG int
	// Values enthält je Satz das Ziel. Leer heißt: Ziel ist der ganze Bereich.
	Values []int
	New    bool // keine Historie
	Raised bool // Gewicht wurde gerade erhöht
}

// secondsStep ist der Schritt bei Übungen auf Zeit, sonst steigt es um eine Wiederholung.
const secondsStep = 5

// Next schlägt nach der doppelten Progression das nächste Ziel vor. last sind die Sätze des letzten
// Trainings mit dieser Übung, stepG ist die Gewichtsstufe.
func Next(kind Kind, stepG int, t Target, last []Set) Goal {
	last = slices.DeleteFunc(slices.Clone(last), func(s Set) bool { return s.Warmup })
	if len(last) == 0 {
		return Goal{New: true}
	}
	// Bei gemischten Gewichten zählt das niedrigste.
	weight := slices.MinFunc(last, func(a, b Set) int { return a.WeightG - b.WeightG }).WeightG

	planned := last[:min(len(last), t.Sets)]
	done := len(planned) == t.Sets && !slices.ContainsFunc(planned, func(s Set) bool { return s.Value < t.Max })
	if done && kind != KindTime && stepG > 0 {
		return Goal{WeightG: weight + stepG, Raised: true}
	}
	step := 1
	if kind == KindTime {
		step = secondsStep
	}
	g := Goal{WeightG: weight, Values: make([]int, t.Sets)}
	for i := range g.Values {
		if i < len(planned) {
			g.Values[i] = min(planned[i].Value+step, t.Max)
		} else {
			g.Values[i] = t.Min // letztes Mal ausgelassen
		}
	}
	return g
}

// Schedule bestimmt, welche Einheit als Nächstes dran ist.
type Schedule string

const (
	ScheduleRotation Schedule = "rotation" // im Wechsel
	ScheduleWeekdays Schedule = "weekdays" // feste Wochentage
	ScheduleFree     Schedule = "free"     // frei wählbar, ohne Vorschlag
)

func (s Schedule) Valid() bool {
	return s == ScheduleRotation || s == ScheduleWeekdays || s == ScheduleFree
}

// Day ist eine Einheit des Programms. Weekday zählt 1 (Montag) bis 7 (Sonntag), 0 = keiner.
type Day struct {
	ID      string
	Weekday int
}

// NextDay liefert die vorgeschlagene Einheit oder "". lastID ist die zuletzt trainierte Einheit dieses
// Programms, today der heutige Wochentag, trainedToday sagt, ob lastID heute war.
func NextDay(s Schedule, days []Day, lastID string, today int, trainedToday bool) string {
	if len(days) == 0 {
		return ""
	}
	switch s {
	case ScheduleRotation:
		i := slices.IndexFunc(days, func(d Day) bool { return d.ID == lastID })
		return days[(i+1)%len(days)].ID
	case ScheduleWeekdays:
		best, distance := "", 8
		for _, d := range days {
			if d.Weekday == 0 {
				continue
			}
			n := (d.Weekday - today + 7) % 7
			if n == 0 && trainedToday && d.ID == lastID {
				n = 7
			}
			if n < distance {
				best, distance = d.ID, n
			}
		}
		return best
	}
	return ""
}
