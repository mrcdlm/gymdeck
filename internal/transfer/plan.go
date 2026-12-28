package transfer

import (
	"cmp"
	"crypto/sha256"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mrcdlm/gymdeck/internal/store"
	"github.com/mrcdlm/gymdeck/internal/training"
)

// Status sagt, was ein Import mit einem Eintrag tun würde.
type Status string

const (
	StatusNew     Status = "new"
	StatusSame    Status = "same"    // schon vorhanden, nichts zu tun
	StatusChanged Status = "changed" // vorhanden, die Datei hat einen anderen Stand
	StatusDeleted Status = "deleted" // in gymdeck gelöscht, käme zurück
	StatusRoute   Status = "route"   // vorhanden, nur die aufgezeichnete Strecke käme dazu
)

// Preview zeigt vor dem Import, was passieren würde.
type Preview struct {
	Problems  []Problem        `json:"problems"`
	Notes     []string         `json:"notes"`
	Unknown   []Unknown        `json:"unknown"`
	Exercises []string         `json:"exercises"` // werden aus der Datei angelegt
	Programs  []PreviewProgram `json:"programs"`
	Entries   []Entry          `json:"entries"`
}

// Unknown ist eine Übung, die nur als Name in Trainings vorkommt. Man ordnet sie zu oder legt sie an.
type Unknown struct {
	Name       string        `json:"name"`
	Kind       training.Kind `json:"kind"`
	Workouts   int           `json:"workouts"`
	Suggestion string        `json:"suggestion"` // ID einer vorhandenen Übung oder leer
}

type PreviewProgram struct {
	Name   string `json:"name"`
	Status Status `json:"status"`
}

// Entry ist ein Training, eine Ausdauereinheit oder ein Körpergewicht in der Vorschau.
type Entry struct {
	Key     string    `json:"key"` // ID, beim Gewicht der Tag
	Kind    EntryKind `json:"kind"`
	Date    string    `json:"date"`
	Status  Status    `json:"status"`
	SameDay bool      `json:"sameDay"` // an diesem Tag gibt es schon etwas Ähnliches, vielleicht dasselbe

	Name      string              `json:"name,omitempty"`
	Exercises int                 `json:"exercises,omitempty"`
	Sets      int                 `json:"sets,omitempty"`
	Type      training.CardioType `json:"type,omitempty"`
	DurationS *int                `json:"durationS,omitempty"`
	DistanceM *int                `json:"distanceM,omitempty"`
	Route     bool                `json:"route,omitempty"` // mit aufgezeichneter Strecke
	WeightG   int                 `json:"weightG,omitempty"`
}

type EntryKind string

const (
	KindWorkout EntryKind = "workout"
	KindCardio  EntryKind = "cardio"
	KindWeight  EntryKind = "weight"
)

// builder rechnet aus der Datei und dem Stand des Benutzers alles aus. IDs, die in der Datei fehlen, entstehen aus dem
// Inhalt. Deshalb erkennt ein zweiter Import dieselben Einträge wieder.
type builder struct {
	*Parsed
	userID  string
	now     time.Time
	state   store.State
	foreign map[string]bool

	exercises map[string]store.Exercise // vorhandene nach fold(Name)
	byID      map[string]store.Exercise
	use       map[string]store.Exercise // Name aus der Datei → Übung, die gemeint ist
	fresh     []store.Exercise          // neue in der Reihenfolge der Datei
	days      map[string]string         // ID der Einheit in der Datei → ID in gymdeck
	preview   Preview
}

// Build berechnet die Vorschau und alles, was übernommen werden könnte. mapping ordnet Namen aus der Datei vorhandenen Übungen
// zu (leer = neu anlegen). Für Namen, die darin fehlen, gilt der Vorschlag.
func Build(p *Parsed, userID string, s store.State, taken store.Taken, mapping map[string]string, now time.Time) (Preview, *Import, error) {
	b := &builder{
		Parsed: p, userID: userID, now: now, state: s,
		exercises: map[string]store.Exercise{}, byID: map[string]store.Exercise{}, use: map[string]store.Exercise{}, days: map[string]string{},
	}
	b.preview = Preview{Notes: append([]string{}, p.Notes...), Unknown: []Unknown{}, Exercises: []string{}, Programs: []PreviewProgram{}, Entries: []Entry{}}
	out := &Import{}
	if len(p.Problems) == 0 {
		var err error
		if b.foreign, err = taken(b.fileIDs()); err != nil {
			return b.preview, nil, err
		}
		b.assignIDs()
		b.matchExercises(mapping)
		out.programs = b.matchPrograms()
		out.workouts = b.matchWorkouts()
		out.cardio = b.matchCardio()
		out.weights = b.matchWeights()
		out.exercises, out.preview = b.fresh, b.preview
	}
	b.preview.Problems = append([]Problem{}, p.Problems...)
	return b.preview, out, nil
}

func (b *builder) fileIDs() []string {
	ids := []string{}
	for _, e := range b.Exercises {
		ids = append(ids, e.ID)
	}
	for _, p := range b.Programs {
		ids = append(ids, p.ID)
	}
	for _, w := range b.Workouts {
		ids = append(ids, w.ID)
	}
	for _, c := range b.Cardio {
		ids = append(ids, c.ID)
	}
	return ids
}

// derive macht aus Text immer dieselbe ID. Der Benutzer steckt mit drin, damit zwei Benutzer dieselbe Datei importieren können.
func (b *builder) derive(parts ...string) string {
	h := sha256.Sum256([]byte(b.userID + "\x00" + strings.Join(parts, "\x00")))
	h[6], h[8] = h[6]&0x0f|0x80, h[8]&0x3f|0x80 // UUID, Version 8
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

// assignIDs füllt fehlende IDs. Gehört ein Eintrag schon einem anderen Benutzer (z. B. aus dessen Export), bekommt er
// samt allem darunter eigene IDs.
func (b *builder) assignIDs() {
	for i := range b.Exercises {
		e := &b.Exercises[i]
		if e.ID == "" || b.foreign[e.ID] {
			e.ID = b.derive("exercise", cmp.Or(e.ID, fold(e.Name)))
		}
	}
	for i := range b.Programs {
		p := &b.Programs[i]
		foreign := b.foreign[p.ID]
		if p.ID == "" || foreign {
			p.ID = b.derive("program", cmp.Or(p.ID, fold(p.Name)+"\x00"+strconv.Itoa(i)))
		}
		for j := range p.Days {
			d := &p.Days[j]
			original := d.ID
			if d.ID == "" || foreign {
				d.ID = b.derive("day", p.ID, cmp.Or(d.ID, strconv.Itoa(j)))
			}
			if original != "" {
				b.days[original] = d.ID
			}
			for k := range d.Exercises {
				if e := &d.Exercises[k]; e.ID == "" || foreign {
					e.ID = b.derive("entry", d.ID, cmp.Or(e.ID, strconv.Itoa(k)))
				}
			}
		}
	}
	bySource := map[string]string{} // Kennung bei der Quelle → ID
	for _, c := range b.state.Cardio {
		if c.SourceID != nil {
			bySource[c.Source+"\x00"+*c.SourceID] = c.ID
		}
	}
	numbers := map[string]int{} // laufende Nummer am Tag
	for i := range b.Cardio {
		c := &b.Cardio[i]
		if c.SourceID != "" {
			c.device = c.ID == ""
			if known := bySource[c.Source+"\x00"+c.SourceID]; known != "" {
				c.ID = known
			} else if c.device || b.foreign[c.ID] {
				c.ID = b.derive("cardio", c.Source, c.SourceID)
			}
		} else if c.ID == "" {
			key := c.Date + "\x00" + c.Type
			numbers["cardio"+key]++
			c.ID = b.derive("cardio", key, strconv.Itoa(numbers["cardio"+key]))
			c.Source = "import"
		} else if b.foreign[c.ID] {
			c.ID = b.derive("cardio", c.ID)
		}
	}
	for i := range b.Workouts {
		w := &b.Workouts[i]
		foreign := b.foreign[w.ID]
		if w.ID == "" {
			key := w.Date + "\x00" + fold(w.ProgramDay)
			numbers[key]++
			w.ID = b.derive("workout", key, strconv.Itoa(numbers[key]))
			w.Source = "import"
		} else if foreign {
			w.ID = b.derive("workout", w.ID)
		}
		counts := map[string]int{}
		for j := range w.Exercises {
			e := &w.Exercises[j]
			counts[fold(e.Name)]++
			if e.ID == "" || foreign {
				e.ID = b.derive("entry", w.ID, cmp.Or(e.ID, fold(e.Name)+"\x00"+strconv.Itoa(counts[fold(e.Name)])))
			}
			for k := range e.Sets {
				if s := &e.Sets[k]; s.ID == "" || foreign {
					s.ID = b.derive("set", e.ID, cmp.Or(s.ID, strconv.Itoa(k)))
				}
			}
		}
	}
}

// matchExercises findet zu jedem Namen die gemeinte Übung: vorhanden, in der Datei beschrieben oder unbekannt.
func (b *builder) matchExercises(mapping map[string]string) {
	for _, e := range b.state.Exercises {
		b.exercises[fold(e.Name)], b.byID[e.ID] = e, e
	}
	create := func(e store.Exercise) {
		b.use[fold(e.Name)] = e
		b.fresh = append(b.fresh, e)
	}
	for _, e := range b.Exercises {
		if known, ok := b.byID[e.ID]; ok {
			b.use[fold(e.Name)] = known // vielleicht inzwischen umbenannt
		} else if known, ok := b.exercises[fold(e.Name)]; ok {
			b.use[fold(e.Name)] = known
		} else {
			settings := []store.Setting{}
			for _, x := range e.Settings {
				settings = append(settings, store.Setting(x))
			}
			create(store.Exercise{ID: e.ID, Name: e.Name, Kind: training.Kind(e.Kind), StepG: int(e.StepKg), Muscles: append([]string{}, e.Muscles...), Archived: e.Archived, Settings: settings})
			b.preview.Exercises = append(b.preview.Exercises, e.Name)
		}
	}

	// Frühere Zuordnung: Unter welcher Übung steht der Eintrag seit dem letzten Import?
	before := map[string]string{}
	for _, w := range b.state.Workouts {
		for _, e := range w.Exercises {
			before[e.ID] = e.ExerciseID
		}
	}
	unknown := map[string]*Unknown{}
	var order []string
	note := func(name, id string, sets []Set) {
		key := fold(name)
		if _, ok := b.use[key]; ok {
			return
		}
		if e, ok := b.exercises[key]; ok {
			b.use[key] = e
			return
		}
		u := unknown[key]
		if u == nil {
			u = &Unknown{Name: name, Kind: training.KindBodyweight}
			unknown[key] = u
			order = append(order, key)
		}
		if id != "" {
			u.Workouts++
			u.Suggestion = cmp.Or(u.Suggestion, before[id])
		}
		for _, s := range sets {
			switch {
			case s.Seconds != nil:
				u.Kind = training.KindTime
			case s.Kg != nil && u.Kind != training.KindTime:
				u.Kind = training.KindWeight
			}
		}
	}
	for _, p := range b.Programs {
		for _, d := range p.Days {
			for _, e := range d.Exercises {
				note(e.Name, "", nil)
			}
		}
	}
	for _, w := range b.Workouts {
		for _, e := range w.Exercises {
			note(e.Name, e.ID, e.Sets)
		}
	}
	for _, key := range order {
		u := unknown[key]
		if u.Suggestion == "" {
			for _, e := range b.state.Exercises {
				if strings.EqualFold(e.Name, u.Name) {
					u.Suggestion = e.ID
				}
			}
		}
		b.preview.Unknown = append(b.preview.Unknown, *u)
		id, chosen := mapping[u.Name]
		if !chosen {
			id = u.Suggestion
		}
		if e, ok := b.byID[id]; ok {
			b.use[key] = e
		} else if id != "" {
			b.problem(0, "%s: Die zugeordnete Übung gibt es nicht mehr", u.Name)
			b.use[key] = store.Exercise{}
		} else {
			create(b.invent(u))
		}
	}
}

// invent legt eine unbekannte Übung an. Kennt die Startvorlage den Namen, kommen die Muskelgruppen von dort.
func (b *builder) invent(u *Unknown) store.Exercise {
	e := store.Exercise{ID: b.derive("exercise", fold(u.Name)), Name: u.Name, Kind: u.Kind, StepG: training.TemplateStepG, Muscles: []string{}, Settings: []store.Setting{}}
	templates := slices.Clone(training.TemplateExtra)
	for _, d := range training.Template.Days {
		templates = append(templates, d.Exercises...)
	}
	for _, t := range templates {
		if strings.EqualFold(t.Name, u.Name) {
			e.Muscles = t.Muscles
		}
	}
	return e
}

// matchPrograms: Vorhandene Programme bleiben, wie sie sind.
func (b *builder) matchPrograms() []store.Program {
	var fresh []store.Program
	for i, p := range b.Programs {
		status := StatusNew
		if slices.ContainsFunc(b.state.Programs, func(x store.Program) bool { return x.ID == p.ID }) {
			status = StatusSame
		}
		b.preview.Programs = append(b.preview.Programs, PreviewProgram{p.Name, status})
		if status == StatusSame {
			continue
		}
		out := store.Program{ID: p.ID, Name: p.Name, Schedule: training.Schedule(p.Schedule), Active: p.Active, CreatedAt: b.created(p.Created, i, len(b.Programs))}
		for _, d := range p.Days {
			day := store.ProgramDay{ID: d.ID, Name: d.Name, Weekday: d.Weekday}
			for _, e := range d.Exercises {
				day.Exercises = append(day.Exercises, store.ProgramExercise{ID: e.ID, Plan: toPlan(b.use[fold(e.Name)].ID, e.Target)})
			}
			out.Days = append(out.Days, day)
		}
		fresh = append(fresh, out)
	}
	return fresh
}

// created behält die Reihenfolge der Datei, wenn sie keine Zeiten nennt.
func (b *builder) created(t *time.Time, i, n int) time.Time {
	if t != nil && t.Before(b.now) {
		return *t
	}
	return b.now.Add(time.Duration(i-n) * time.Second)
}

func toPlan(exerciseID string, t Target) store.Plan {
	p := store.Plan{ExerciseID: exerciseID, Sets: t.Sets, Min: t.Min, Max: t.Max, RestS: training.TemplateRestS, Superset: t.Superset, Note: t.Note}
	if t.RestS != nil {
		p.RestS = *t.RestS
	}
	return p
}

type candidate struct {
	store.Workout
	status Status
	needs  []string // Übungen
}

func (b *builder) matchWorkouts() []candidate {
	existing, onDay := map[string]store.Workout{}, map[string][]string{}
	for _, w := range b.state.Workouts {
		existing[w.ID] = w
		if !w.Deleted {
			onDay[w.Date] = append(onDay[w.Date], w.ID)
		}
	}
	inFile := map[string]bool{}
	for _, w := range b.Workouts {
		inFile[w.ID] = true
	}
	var out []candidate
	for i := range b.Workouts {
		w := &b.Workouts[i]
		old, known := existing[w.ID]
		c := b.workout(w, old, known)
		c.CreatedAt = b.created(w.Created, i, len(b.Workouts))
		row := Entry{Key: w.ID, Kind: KindWorkout, Date: w.Date, Name: w.ProgramDay, Exercises: len(w.Exercises), Status: c.status}
		for _, e := range w.Exercises {
			row.Sets += len(e.Sets)
		}
		row.SameDay = c.status == StatusNew && slices.ContainsFunc(onDay[w.Date], func(id string) bool { return !inFile[id] })
		b.preview.Entries = append(b.preview.Entries, row)
		out = append(out, c)
	}
	return out
}

type cardioCandidate struct {
	store.Cardio
	status Status
}

func (b *builder) matchCardio() []cardioCandidate {
	existing := map[string]store.Cardio{}
	inFile := map[string]bool{}
	for _, c := range b.state.Cardio {
		existing[c.ID] = c
	}
	for _, c := range b.Cardio {
		inFile[c.ID] = true
	}
	var out []cardioCandidate
	for i, c := range b.Cardio {
		old, known := existing[c.ID]
		x := cardioCandidate{status: StatusNew, Cardio: store.Cardio{
			ID: c.ID, Type: training.CardioType(c.Type), Date: c.Date, Note: c.Note, Source: c.Source, CreatedAt: b.created(c.Created, i, len(b.Cardio)),
			// Was in der Datei fehlt, bleibt, wie es ist.
			StartedAt: cmp.Or(c.start, old.StartedAt), DurationS: cmp.Or(c.seconds(), old.DurationS), DistanceM: cmp.Or((*int)(c.DistanceKm), old.DistanceM),
			AvgHR: cmp.Or(c.AvgHR, old.AvgHR), MaxHR: cmp.Or(c.MaxHR, old.MaxHR), Route: c.Route,
		}}
		if len(c.Route) == 0 || c.device && len(old.Route) > 0 {
			x.Route = old.Route // eine Aufzeichnung ändert sich nicht, höchstens die Art, sie auszudünnen
		}
		if c.SourceID != "" {
			x.SourceID = &c.SourceID
		}
		if known && c.device {
			x.Type, x.Note = old.Type, old.Note // hat der Benutzer vielleicht angepasst
		}
		name := ""
		if x.Type == training.CardioOther {
			name = x.Note
		}
		switch {
		case known && old.Deleted:
			x.status = StatusDeleted
		case known && x.Type == old.Type && x.Date == old.Date && x.Note == old.Note && sameTime(x.StartedAt, old.StartedAt) &&
			same(x.DurationS, old.DurationS) && same(x.DistanceM, old.DistanceM) && same(x.AvgHR, old.AvgHR) && same(x.MaxHR, old.MaxHR):
			switch {
			case slices.Equal(x.Route, old.Route):
				x.status = StatusSame
			case len(old.Route) == 0:
				x.status = StatusRoute
			default:
				x.status = StatusChanged
			}
		case known:
			x.status = StatusChanged
		}
		b.preview.Entries = append(b.preview.Entries, Entry{
			Key: c.ID, Kind: KindCardio, Date: c.Date, Status: x.status, Name: name, Type: x.Type, DurationS: x.DurationS, DistanceM: x.DistanceM, Route: len(x.Route) > 0,
			SameDay: x.status == StatusNew && slices.ContainsFunc(b.state.Cardio, func(o store.Cardio) bool {
				return !o.Deleted && !inFile[o.ID] && maybeSame(o, x.Cardio)
			}),
		})
		out = append(out, x)
	}
	return out
}

// maybeSame: Mit Beginn und Dauer entscheidet die Überschneidung, sonst der Tag.
func maybeSame(a, b store.Cardio) bool {
	if !a.Type.Similar(b.Type) {
		return false
	}
	if a.StartedAt != nil && b.StartedAt != nil && a.DurationS != nil && b.DurationS != nil {
		return training.Overlap(*a.StartedAt, *a.DurationS, *b.StartedAt, *b.DurationS)
	}
	return a.Date == b.Date
}

func same(a, b *int) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

type weightCandidate struct {
	store.Weight
	status Status
}

func (b *builder) matchWeights() []weightCandidate {
	existing := map[string]store.Weight{}
	for _, w := range b.state.Weights {
		existing[w.Date] = w
	}
	var out []weightCandidate
	for _, w := range b.BodyWeight {
		x := weightCandidate{store.Weight{Date: w.Date, WeightG: int(w.Kg), Source: cmp.Or(w.Source, "import")}, StatusNew}
		if old, known := existing[w.Date]; known {
			switch {
			case old.Deleted:
				x.status = StatusDeleted
			case old.WeightG == x.WeightG:
				x.status = StatusSame
			default:
				x.status = StatusChanged
			}
		}
		b.preview.Entries = append(b.preview.Entries, Entry{Key: w.Date, Kind: KindWeight, Date: w.Date, Status: x.status, WeightG: x.WeightG})
		out = append(out, x)
	}
	return out
}

// workout übersetzt ein Training und vergleicht es mit dem vorhandenen. Was in der Datei fehlt, bleibt dort, wie es ist.
func (b *builder) workout(w *Workout, old store.Workout, known bool) candidate {
	at := b.now.UnixMilli()
	c := candidate{status: StatusNew, Workout: store.Workout{
		ID: w.ID, DayName: w.ProgramDay, Date: w.Date, StartedAt: w.start, EndedAt: w.end, Note: w.Note, Source: w.Source, ChangedAt: at,
	}}
	if known {
		c.StartedAt, c.EndedAt = cmp.Or(w.start, old.StartedAt), cmp.Or(w.end, old.EndedAt)
	}
	day := b.day(w)
	c.DayID = day.ID
	if known {
		c.DayID = cmp.Or(old.DayID, day.ID)
	}
	same := known && c.DayName == old.DayName && c.Date == old.Date && c.Note == old.Note &&
		sameTime(c.StartedAt, old.StartedAt) && sameTime(c.EndedAt, old.EndedAt) && len(w.Exercises) == len(old.Exercises)

	oldExercises := map[string]store.WorkoutExercise{}
	for _, e := range old.Exercises {
		oldExercises[e.ID] = e
	}
	for i, e := range w.Exercises {
		x := b.use[fold(e.Name)]
		c.needs = append(c.needs, x.ID)
		before, ok := oldExercises[e.ID]
		delete(oldExercises, e.ID)
		out := store.WorkoutExercise{ID: e.ID, ChangedAt: at}
		switch {
		case e.Target != nil:
			out.Plan = toPlan(x.ID, *e.Target)
		case ok:
			out.Plan = before.Plan
			out.ExerciseID = x.ID
		default:
			out.Plan = b.guess(x.ID, day, e.Sets)
		}
		same = same && ok && out.Plan == before.Plan && old.Exercises[i].ID == e.ID && len(e.Sets) == len(before.Done)

		oldSets := map[string]store.WorkoutSet{}
		for _, s := range before.Done {
			oldSets[s.ID] = s
		}
		for j, s := range e.Sets {
			line := max(w.line, e.line, s.line)
			switch {
			case x.ID == "":
			case (x.Kind == training.KindTime) != (s.Seconds != nil):
				b.problem(line, "%s am %s, Satz %d: %s", e.Name, w.Date, j+1, map[bool]string{
					true: "Die Übung geht auf Zeit, es fehlen die Sekunden", false: "Die Übung zählt Wiederholungen, keine Sekunden",
				}[x.Kind == training.KindTime])
			case x.Kind == training.KindWeight && s.Kg == nil:
				b.problem(line, "%s am %s, Satz %d: Das Gewicht fehlt", e.Name, w.Date, j+1)
			}
			set := store.WorkoutSet{ID: s.ID, Value: s.value(), Warmup: s.Warmup, ChangedAt: at}
			if s.Kg != nil {
				set.WeightG = int(*s.Kg)
			}
			had, ok := oldSets[s.ID]
			delete(oldSets, s.ID)
			same = same && ok && before.Done[j].ID == s.ID && had.WeightG == set.WeightG && had.Value == set.Value && had.Warmup == set.Warmup
			out.Done = append(out.Done, set)
		}
		for _, s := range before.Done {
			if _, left := oldSets[s.ID]; left {
				s.Deleted, s.ChangedAt = true, at
				out.Done = append(out.Done, s)
			}
		}
		c.Exercises = append(c.Exercises, out)
	}
	for _, e := range old.Exercises {
		if _, left := oldExercises[e.ID]; left {
			e.Removed, e.ChangedAt, e.Done = true, at, nil
			c.Exercises = append(c.Exercises, e)
		}
	}
	switch {
	case known && old.Deleted:
		c.status = StatusDeleted
	case same:
		c.status = StatusSame
	case known:
		c.status = StatusChanged
	}
	return c
}

func sameTime(a, b *time.Time) bool { return (a == nil) == (b == nil) && (a == nil || a.Equal(*b)) }

// day findet die Einheit: über die ID, sonst über den Namen, zuerst im aktiven Programm.
func (b *builder) day(w *Workout) store.ProgramDay {
	id := cmp.Or(b.days[w.ProgramDayID], w.ProgramDayID)
	var byName store.ProgramDay
	programs := slices.Clone(b.state.Programs)
	slices.SortStableFunc(programs, func(x, y store.Program) int { return rank(x) - rank(y) })
	for _, p := range programs {
		for _, d := range p.Days {
			if id != "" && d.ID == id {
				return d
			}
			if byName.ID == "" && fold(d.Name) == fold(w.ProgramDay) {
				byName = d
			}
		}
	}
	for _, p := range b.Programs {
		for _, d := range p.Days {
			// Gibt es das Programm nach dem Import nicht, bleibt nur der Name der Einheit.
			if id != "" && d.ID == id || id == "" && byName.ID == "" && fold(d.Name) == fold(w.ProgramDay) {
				return store.ProgramDay{ID: d.ID, Name: d.Name}
			}
		}
	}
	return byName
}

func rank(p store.Program) int {
	if p.Active {
		return 0
	}
	return 1
}

// guess bestimmt eine fehlende Vorgabe: aus dem Plan, sonst aus dem, was trainiert wurde.
func (b *builder) guess(exerciseID string, day store.ProgramDay, sets []Set) store.Plan {
	for _, e := range day.Exercises {
		if e.ExerciseID == exerciseID {
			return e.Plan
		}
	}
	p := store.Plan{ExerciseID: exerciseID, RestS: training.TemplateRestS}
	for _, s := range sets {
		if s.Warmup {
			continue
		}
		v := min(max(s.value(), 1), 3600)
		if p.Sets == 0 {
			p.Min, p.Max = v, v
		}
		p.Sets, p.Min, p.Max = p.Sets+1, min(p.Min, v), max(p.Max, v)
	}
	p.Sets, p.Min, p.Max = min(max(p.Sets, 1), 20), max(p.Min, 1), max(p.Max, 1)
	return p
}

// Import hält alles Mögliche bereit. Select nimmt davon, was in der Vorschau gewählt wurde.
type Import struct {
	exercises []store.Exercise
	programs  []store.Program
	workouts  []candidate
	cardio    []cardioCandidate
	weights   []weightCandidate
	preview   Preview
}

// Select liefert die Änderungen. ok ist false, wenn der Stand nicht mehr der aus der Vorschau ist.
// entries nennt je Eintrag den Status aus der Vorschau.
func (x *Import) Select(programs bool, entries map[string]Status) (c *store.Changes, ok bool) {
	c = &store.Changes{}
	needed := map[string]bool{}
	left, stale := len(entries), false
	take := func(key string, status Status) bool {
		wanted, chosen := entries[key]
		if !chosen {
			return false
		}
		left--
		stale = stale || wanted != status
		return status != StatusSame
	}
	for _, w := range x.workouts {
		if !take(w.ID, w.status) {
			continue
		}
		for _, id := range w.needs {
			needed[id] = true
		}
		c.Workouts = append(c.Workouts, w.Workout)
	}
	for _, w := range x.cardio {
		if take(w.ID, w.status) {
			c.Cardio = append(c.Cardio, w.Cardio)
		}
	}
	for _, w := range x.weights {
		if take(w.Date, w.status) {
			c.Weights = append(c.Weights, w.Weight)
		}
	}
	if stale || left != 0 {
		return nil, false
	}
	if programs {
		c.Programs = x.programs
		for _, p := range x.programs {
			for _, d := range p.Days {
				for _, e := range d.Exercises {
					needed[e.ExerciseID] = true
				}
			}
		}
	}
	fromFile := map[string]bool{}
	for _, name := range x.preview.Exercises {
		fromFile[name] = true
	}
	for _, e := range x.exercises {
		if needed[e.ID] || programs && fromFile[e.Name] {
			c.Exercises = append(c.Exercises, e)
		}
	}
	return c, true
}
