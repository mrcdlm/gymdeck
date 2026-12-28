package training

import "time"

// FirstDay ist der früheste Tag, den man eintragen kann. Davor ist es ein Tippfehler wie „0026“.
const FirstDay = "1970-01-01"

// Storable sagt, ob ein Zeitpunkt in die Datenbank darf. Ein Jahr außerhalb von vier Stellen ließe sich dort nicht mehr
// lesen, und mit einem einzigen solchen Eintrag käme keine Liste mehr zustande.
func Storable(t time.Time) bool {
	year := t.UTC().Year()
	return year >= 1 && year <= 9999
}

// Berlin ist die Zeitzone für das Datum eines Trainings.
var Berlin = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		panic(err) // main bindet time/tzdata ein
	}
	return loc
}()
