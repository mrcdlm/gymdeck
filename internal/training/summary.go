package training

import "slices"

// Summary fasst ein Training zusammen.
type Summary struct {
	Sets     int       `json:"sets"`
	VolumeG  int       `json:"volumeG"`
	Previous *Previous `json:"previous"` // nil = zum ersten Mal oder ohne Plan
	Records  []Record  `json:"records"`
}

// Previous ist das vorige Training derselben Einheit.
type Previous struct {
	Date    string `json:"date"`
	Sets    int    `json:"sets"`
	VolumeG int    `json:"volumeG"`
	ChangeG int    `json:"changeG"` // Volumen seitdem
}

// Record ist ein neuer Bestwert: besser als in jedem früheren Training mit dieser Übung.
type Record struct {
	ExerciseID string  `json:"exerciseId"`
	Kind       Kind    `json:"kind"`
	Measure    Measure `json:"measure"`
	Score      int     `json:"score"`
	Before     int     `json:"before"`
	WeightG    int     `json:"weightG"`
	Value      int     `json:"value"`
}

// Summarize fasst ein Training zusammen und vergleicht es nur mit früheren. sets sind alle Arbeitssätze, ältestes
// Training zuerst. Hat das Training keinen Arbeitssatz, kommt false. Wer eine Übung zum ersten
// Mal macht, stellt damit noch keinen Bestwert auf.
func Summarize(sets []Done, workoutID string) (Summary, bool) {
	from := slices.IndexFunc(sets, func(d Done) bool { return d.WorkoutID == workoutID })
	if from < 0 {
		return Summary{}, false
	}
	to := from
	for to < len(sets) && sets[to].WorkoutID == workoutID {
		to++
	}
	before, own := sets[:from], sets[from:to]
	out := Summary{Sets: len(own), Records: []Record{}}
	for _, d := range own {
		out.VolumeG += d.Volume()
	}

	if day := own[0].DayID; day != "" {
		out.Previous = previous(before, day)
		if out.Previous != nil {
			out.Previous.ChangeG = out.VolumeG - out.Previous.VolumeG
		}
	}

	var seen []string
	for _, d := range own {
		if slices.Contains(seen, d.ExerciseID) {
			continue
		}
		seen = append(seen, d.ExerciseID)
		var course []Done
		for _, x := range sets[:to] {
			if x.ExerciseID == d.ExerciseID {
				course = append(course, x)
			}
		}
		measure, points := Strength(d.Kind, course)
		n := len(points) - 1
		if n < 1 || points[n].WorkoutID != workoutID {
			continue
		}
		best := slices.MaxFunc(points[:n], func(a, b Point) int { return a.Score - b.Score }).Score
		if p := points[n]; p.Score > best {
			out.Records = append(out.Records, Record{d.ExerciseID, d.Kind, measure, p.Score, best, p.WeightG, p.Value})
		}
	}
	return out, true
}

// previous sucht das letzte Training einer Einheit.
func previous(sets []Done, dayID string) *Previous {
	var out *Previous
	id := ""
	for _, d := range slices.Backward(sets) {
		switch {
		case out == nil && d.DayID == dayID:
			out, id = &Previous{Date: d.Date}, d.WorkoutID
		case out == nil:
			continue
		case d.WorkoutID != id:
			return out
		}
		out.Sets++
		out.VolumeG += d.Volume()
	}
	return out
}
