package training

import "testing"

func TestSpeed(t *testing.T) {
	for _, c := range []struct {
		kind              CardioType
		seconds, distance int
		want              Speed
	}{
		{CardioRun, 1800, 5000, Speed{PaceS: 360, PerM: 1000}},
		{CardioTreadmill, 1000, 3000, Speed{PaceS: 333, PerM: 1000}},
		{CardioSwim, 1500, 1000, Speed{PaceS: 150, PerM: 100}},
		{CardioBike, 5400, 30000, Speed{PerHM: 20000}},
		{CardioRun, 0, 5000, Speed{}},
		{CardioBike, 60, 0, Speed{}},
	} {
		if got := SpeedOf(c.kind, c.seconds, c.distance); got != c.want {
			t.Errorf("%s: %+v, erwartet %+v", c.kind, got, c.want)
		}
	}
}

func TestWeeks(t *testing.T) {
	// Sonntag gehört zur alten Woche, auch über den Jahreswechsel. Dazwischen fehlt eine Woche.
	weeks := Weeks([]DayWeight{{"2026-01-14", 80000}, {"2026-01-12", 80501}, {"2026-01-04", 81000}, {"2025-12-29", 82000}})
	if len(weeks) != 2 || weeks[0].Monday != "2026-01-12" || weeks[1].Monday != "2025-12-29" {
		t.Fatalf("%+v", weeks)
	}
	if weeks[0].MeanG != 80251 || weeks[1].MeanG != 81500 || *weeks[0].ChangeG != -1249 || weeks[1].ChangeG != nil || len(weeks[0].Days) != 2 {
		t.Errorf("%+v", weeks)
	}
	if got := Weeks(nil); got == nil || len(got) != 0 {
		t.Error("ohne Werte muss die Liste leer sein, nicht null")
	}
}
