package training

import (
	"math"
	"slices"
	"strings"
	"time"
)

// CardioType ist die Art einer Ausdauereinheit.
type CardioType string

const (
	CardioRun        CardioType = "run"
	CardioTreadmill  CardioType = "treadmill"
	CardioWalk       CardioType = "walk"
	CardioHike       CardioType = "hike"
	CardioBike       CardioType = "bike"
	CardioIndoorBike CardioType = "indoor_bike"
	CardioElliptical CardioType = "elliptical"
	CardioRow        CardioType = "row"
	CardioStairs     CardioType = "stairs"
	CardioSwim       CardioType = "swim"
	CardioOther      CardioType = "other"
)

// cardioNames enthält jede Art mit ihren deutschen Namen. Der erste ist der aus der Oberfläche.
var cardioNames = map[CardioType][]string{
	CardioRun: {"laufen", "lauf"}, CardioTreadmill: {"laufband"}, CardioWalk: {"gehen", "spazieren", "walking"}, CardioHike: {"wandern"},
	CardioBike: {"rad", "radfahren", "fahrrad"}, CardioIndoorBike: {"ergometer", "heimtrainer", "spinning"},
	CardioElliptical: {"crosstrainer", "ellipsentrainer"}, CardioRow: {"rudern", "rudergerät"},
	CardioStairs: {"treppe/stepper", "treppensteigen", "treppe", "stepper"}, CardioSwim: {"schwimmen"}, CardioOther: {"sonstige", "sonstiges"},
}

func (t CardioType) Valid() bool { return cardioNames[t] != nil }

// CardioTypeOf versteht auch die deutschen Namen.
func CardioTypeOf(text string) (CardioType, bool) {
	text = strings.ToLower(text)
	for t, names := range cardioNames {
		if string(t) == text || slices.Contains(names, text) {
			return t, true
		}
	}
	return "", false
}

// Similar sagt, ob zwei Arten dieselbe Einheit meinen können. Ob ein Lauf auf dem Laufband war, weiß nicht jede Quelle,
// und was die eine beim Namen nennt, ist bei der anderen „Sonstige“.
func (t CardioType) Similar(o CardioType) bool {
	family := func(t CardioType) CardioType {
		switch t {
		case CardioTreadmill:
			return CardioRun
		case CardioIndoorBike:
			return CardioBike
		case CardioHike:
			return CardioWalk
		}
		return t
	}
	a, b := family(t), family(o)
	if b == CardioOther {
		a, b = b, a
	}
	return a == b || a == CardioOther && b != CardioRun && b != CardioBike && b != CardioSwim
}

// Overlap sagt, ob sich zwei Einheiten mindestens zur Hälfte der kürzeren überschneiden. Dann ist es dieselbe.
func Overlap(a time.Time, aS int, b time.Time, bS int) bool {
	start, end := a, a.Add(time.Duration(aS)*time.Second)
	if b.After(start) {
		start = b
	}
	if e := b.Add(time.Duration(bS) * time.Second); e.Before(end) {
		end = e
	}
	common := end.Sub(start)
	return common > 0 && 2*common >= time.Duration(min(aS, bS))*time.Second
}

// Speed ist das berechnete Tempo. Je Art zählt eine andere Angabe, die andere ist 0.
type Speed struct {
	PaceS int `json:"paceS"` // Sekunden je km, beim Schwimmen je 100 m, beim Rudern je 500 m
	PerHM int `json:"perHM"` // Meter je Stunde, beim Radfahren
	PerM  int `json:"perM"`  // Strecke, auf die sich PaceS bezieht
}

// SpeedOf rechnet das Tempo aus. Fehlt Dauer oder Strecke, ist es leer.
func SpeedOf(t CardioType, durationS, distanceM int) Speed {
	if durationS <= 0 || distanceM <= 0 {
		return Speed{}
	}
	if t == CardioBike || t == CardioIndoorBike {
		return Speed{PerHM: int(math.Round(float64(distanceM) * 3600 / float64(durationS)))}
	}
	per := 1000
	switch t {
	case CardioSwim:
		per = 100
	case CardioRow:
		per = 500
	}
	return Speed{PaceS: int(math.Round(float64(durationS) * float64(per) / float64(distanceM))), PerM: per}
}
