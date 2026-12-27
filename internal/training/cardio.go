package training

import "math"

// CardioType ist die Art einer Ausdauereinheit.
type CardioType string

const (
	CardioRun       CardioType = "run"
	CardioTreadmill CardioType = "treadmill"
	CardioBike      CardioType = "bike"
	CardioSwim      CardioType = "swim"
	CardioOther     CardioType = "other"
)

func (t CardioType) Valid() bool {
	switch t {
	case CardioRun, CardioTreadmill, CardioBike, CardioSwim, CardioOther:
		return true
	}
	return false
}

// Speed ist das berechnete Tempo. Je Art zählt eine andere Angabe, die andere ist 0.
type Speed struct {
	PaceS int `json:"paceS"` // Sekunden je km, beim Schwimmen je 100 m
	PerHM int `json:"perHM"` // Meter je Stunde, beim Radfahren
	PerM  int `json:"perM"`  // Strecke, auf die sich PaceS bezieht
}

// SpeedOf rechnet das Tempo aus. Fehlt Dauer oder Strecke, ist es leer.
func SpeedOf(t CardioType, durationS, distanceM int) Speed {
	if durationS <= 0 || distanceM <= 0 {
		return Speed{}
	}
	if t == CardioBike {
		return Speed{PerHM: int(math.Round(float64(distanceM) * 3600 / float64(durationS)))}
	}
	per := 1000
	if t == CardioSwim {
		per = 100
	}
	return Speed{PaceS: int(math.Round(float64(durationS) * float64(per) / float64(distanceM))), PerM: per}
}
