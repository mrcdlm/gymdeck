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
	// Lowered: Seit einigen Trainings geht es nicht voran, deshalb mit weniger Gewicht neu aufbauen.
	Lowered bool
}

// secondsStep ist der Schritt bei Übungen auf Zeit, sonst steigt es um eine Wiederholung.
const secondsStep = 5

// HistoryLen ist die Zahl der Trainings, die Next höchstens braucht.
const HistoryLen = 8

// Next schlägt nach der doppelten Progression das nächste Ziel vor. history sind die Sätze der letzten
// Trainings mit dieser Übung, neuestes zuerst, stepG ist die Gewichtsstufe.
func Next(kind Kind, stepG int, t Target, history ...[]Set) Goal {
	var last []Set
	if len(history) > 0 {
		last = working(history[0])
	}
	if len(last) == 0 {
		return Goal{New: true}
	}
	weight := lowest(last)

	planned := last[:min(len(last), t.Sets)]
	done := len(planned) == t.Sets && !slices.ContainsFunc(planned, func(s Set) bool { return s.Value < t.Max })
	if done && kind != KindTime && stepG > 0 {
		return Goal{WeightG: weight + stepG, Raised: true}
	}
	if less := lighter(kind, stepG, weight); !done && less < weight && stuck(t, history) {
		return Goal{WeightG: less, Lowered: true}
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

func working(sets []Set) []Set {
	return slices.DeleteFunc(slices.Clone(sets), func(s Set) bool { return s.Warmup })
}

// lowest ist das Gewicht eines Trainings: Bei gemischten Gewichten zählt das niedrigste.
func lowest(sets []Set) int {
	return slices.MinFunc(sets, func(a, b Set) int { return a.WeightG - b.WeightG }).WeightG
}

// stuckAfter: So viele Trainings ohne Fortschritt gelten als Stillstand.
const stuckAfter = 3

// stuck erkennt Stillstand: Mit demselben Gewicht waren die letzten drei Trainings nicht besser als das beste davor.
// Verglichen wird die Summe der geplanten Sätze. Wer sich zuletzt gesteigert hat, etwa nach einer Pause, steht nicht still.
func stuck(t Target, history [][]Set) bool {
	var totals []int // neuestes zuerst, nur solange das Gewicht gleich ist
	for _, sets := range history {
		sets = working(sets)
		if len(sets) == 0 || lowest(sets) != lowest(working(history[0])) {
			break
		}
		total := 0
		for _, s := range sets[:min(len(sets), t.Sets)] {
			total += s.Value
		}
		totals = append(totals, total)
	}
	return len(totals) > stuckAfter && totals[0] <= totals[1] &&
		slices.Max(totals[:stuckAfter]) <= slices.Max(totals[stuckAfter:])
}

// lighter senkt um etwa 10 %, in ganzen Stufen und mindestens um eine. Wäre das mehr als ein Viertel oder gibt es
// nichts zu senken, bleibt das Gewicht. Beim Körpergewicht darf das Zusatzgewicht ganz wegfallen.
func lighter(kind Kind, stepG, weight int) int {
	if stepG <= 0 {
		return weight
	}
	cut := max(1, (weight+5*stepG)/(10*stepG)) * stepG
	if cut > weight || kind != KindBodyweight && 4*cut > weight {
		return weight
	}
	return weight - cut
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
