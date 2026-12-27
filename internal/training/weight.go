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
