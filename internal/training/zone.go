package training

import "time"

// Berlin ist die Zeitzone für das Datum eines Trainings.
var Berlin = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		panic(err) // main bindet time/tzdata ein
	}
	return loc
}()
