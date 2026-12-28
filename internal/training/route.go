package training

import "errors"

// Grenzen für die Strecke einer Einheit. Der Browser dünnt vorher aus, übrig bleiben meist ein paar Hundert Punkte.
const (
	maxRouteLines  = 1000
	maxRoutePoints = 20_000
)

var ErrRoute = errors.New("Die Strecke ist ungültig")

// CheckRoute prüft eine Strecke. Jeder Abschnitt ist eine Linie im Format „Encoded Polyline“ mit fünf Nachkommastellen:
// abwechselnd Breite und Länge, jeweils als Abstand zum vorigen Punkt.
func CheckRoute(lines []string) error {
	if len(lines) > maxRouteLines {
		return ErrRoute
	}
	total := 0
	for _, line := range lines {
		n, ok := routePoints(line)
		if total += n; !ok || n < 2 || total > maxRoutePoints {
			return ErrRoute
		}
	}
	return nil
}

func routePoints(line string) (n int, ok bool) {
	limits := [2]int{90 * 1e5, 180 * 1e5}
	var at [2]int
	for i := 0; i < len(line); n++ {
		for axis := range at {
			value, shift := 0, 0
			for {
				if i == len(line) || line[i] < 63 || line[i] > 126 || shift > 25 {
					return n, false
				}
				b := int(line[i]) - 63
				i++
				value |= b & 31 << shift
				shift += 5
				if b < 32 {
					break
				}
			}
			if value&1 == 1 {
				value = ^value
			}
			at[axis] += value >> 1
			if at[axis] < -limits[axis] || at[axis] > limits[axis] {
				return n, false
			}
		}
	}
	return n, true
}
