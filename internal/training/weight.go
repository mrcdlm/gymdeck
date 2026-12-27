package training

import (
	"math"
	"time"
)

// DayWeight ist das Körpergewicht an einem Tag.
type DayWeight struct {
	Date    string `json:"date"`
	WeightG int    `json:"weightG"`
}

// Week fasst eine Woche (Mo–So) zusammen. Der Durchschnitt ist der Hauptwert, einzelne Tage schwanken zu stark.
type Week struct {
	Monday  string      `json:"monday"`
	MeanG   int         `json:"meanG"`
	ChangeG *int        `json:"changeG"` // zur vorigen Woche mit Werten, nil = es gibt keine
	Days    []DayWeight `json:"days"`
}

// Weeks erwartet höchstens einen Wert je Tag, neueste zuerst, und liefert die Wochen in derselben Reihenfolge.
func Weeks(days []DayWeight) []Week {
	weeks := []Week{}
	for _, d := range days {
		monday := Monday(d.Date)
		if n := len(weeks); n == 0 || weeks[n-1].Monday != monday {
			weeks = append(weeks, Week{Monday: monday})
		}
		w := &weeks[len(weeks)-1]
		w.Days = append(w.Days, d)
	}
	for i := range weeks {
		sum := 0
		for _, d := range weeks[i].Days {
			sum += d.WeightG
		}
		weeks[i].MeanG = int(math.Round(float64(sum) / float64(len(weeks[i].Days))))
		if i > 0 {
			change := weeks[i-1].MeanG - weeks[i].MeanG
			weeks[i-1].ChangeG = &change
		}
	}
	return weeks
}

// Monday liefert den Montag der Woche. Ein ungültiges Datum kommt unverändert zurück.
func Monday(date string) string {
	t, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, -(int(t.Weekday())+6)%7).Format(time.DateOnly)
}

// Grenzen für das Körpergewicht, gegen Tippfehler.
const (
	MinWeightG = 20_000
	MaxWeightG = 400_000
)

// TrendWeeks ist der Zeitraum der Trendlinie, minTrendWeeks die kleinste Zahl von Wochen mit Werten.
const (
	TrendWeeks    = 12
	minTrendWeeks = 3
)

// Trend ist die Gerade durch die Wochenmittel, vom ersten bis zum letzten gewogenen Tag.
type Trend struct {
	From     string `json:"from"`
	To       string `json:"to"`
	FromG    int    `json:"fromG"`
	ToG      int    `json:"toG"`
	PerWeekG int    `json:"perWeekG"`
}

// WeightTrend rechnet eine lineare Regression über die Wochenmittel der letzten zwölf Wochen, sonst nil.
// Eine Woche liegt in der Mitte ihrer gewogenen Tage. weeks: neueste zuerst, wie von Weeks.
func WeightTrend(weeks []Week, today string) *Trend {
	oldest := addDays(today, -7*TrendWeeks)
	n := 0
	for n < len(weeks) && weeks[n].Monday >= oldest {
		n++
	}
	if n < minTrendWeeks {
		return nil
	}
	weeks = weeks[:n]
	first, last := weeks[n-1].Days, weeks[0].Days
	t := Trend{From: first[len(first)-1].Date, To: last[0].Date}
	start, err := time.Parse(time.DateOnly, t.From)
	if err != nil {
		return nil
	}
	day := func(date string) float64 {
		d, _ := time.Parse(time.DateOnly, date)
		return d.Sub(start).Hours() / 24
	}

	xs, meanX, meanY := make([]float64, n), 0.0, 0.0
	for i, w := range weeks {
		for _, d := range w.Days {
			xs[i] += day(d.Date) / float64(len(w.Days))
		}
		meanX += xs[i] / float64(n)
		meanY += float64(w.MeanG) / float64(n)
	}
	var xy, xx float64
	for i, w := range weeks {
		xy += (xs[i] - meanX) * (float64(w.MeanG) - meanY)
		xx += (xs[i] - meanX) * (xs[i] - meanX)
	}
	slope := xy / xx // drei Wochen liegen nie auf demselben Tag
	at := func(x float64) int { return int(math.Round(meanY + slope*(x-meanX))) }
	t.FromG, t.ToG, t.PerWeekG = at(0), at(day(t.To)), int(math.Round(slope*7))
	return &t
}
