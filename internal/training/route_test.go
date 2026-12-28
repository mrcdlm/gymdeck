package training

import (
	"slices"
	"strings"
	"testing"
)

func TestCheckRoute(t *testing.T) {
	const line = "_p~iF~ps|U_ulLnnqC_mqNvxq`@" // Beispiel aus der Beschreibung des Formats, drei Punkte
	if n, ok := routePoints(line); n != 3 || !ok {
		t.Fatalf("%d Punkte, %v", n, ok)
	}
	for name, c := range map[string]struct {
		lines []string
		ok    bool
	}{
		"keine":                 {nil, true},
		"zwei Abschnitte":       {[]string{line, line}, true},
		"leerer Abschnitt":      {[]string{""}, false},
		"nur ein Punkt":         {[]string{"_p~iF~ps|U"}, false},
		"abgeschnitten":         {[]string{line[:len(line)-1]}, false},
		"Länge fehlt":           {[]string{"_p~iF~ps|U_ulL"}, false},
		"fremde Zeichen":        {[]string{"_p~iF ps|U??"}, false},
		"außerhalb der Erde":    {[]string{"_ibE_ibE~~~~~~~~~~"}, false},
		"zu großer Sprung":      {[]string{"~~~~~~~~~~"}, false},
		"zu viele Punkte":       {[]string{strings.Repeat("??", maxRoutePoints+1)}, false},
		"zu viele zusammen":     {slices.Repeat([]string{strings.Repeat("??", 100)}, 201), false},
		"zu viele Abschnitte":   {slices.Repeat([]string{"????"}, maxRouteLines+1), false},
		"Nordpol, Datumsgrenze": {[]string{"_cidP_gsia@??"}, true},
		"Breite über 90 Grad":   {[]string{"_mljP???"}, false},
	} {
		if err := CheckRoute(c.lines); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}
