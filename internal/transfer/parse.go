package transfer

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mrcdlm/gymdeck/internal/training"
)

// maxProblems begrenzt die Liste, damit eine völlig falsche Datei nicht Tausende Zeilen liefert.
const maxProblems = 50

// Parsed ist eine gelesene Datei. Mit Problemen wird nichts übernommen.
type Parsed struct {
	File
	Problems []Problem
	Notes    []string // Hinweise, die nichts verhindern
}

func (p *Parsed) problem(line int, format string, args ...any) {
	if len(p.Problems) < maxProblems {
		p.Problems = append(p.Problems, Problem{line, fmt.Sprintf(format, args...)})
	}
}

// Parse liest JSON oder CSV und prüft alles, was ohne die Daten des Benutzers prüfbar ist.
func Parse(data []byte, now time.Time) *Parsed {
	p := &Parsed{}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	switch trimmed := bytes.TrimSpace(data); {
	case len(trimmed) == 0:
		p.problem(0, "Die Datei ist leer")
	case !utf8.Valid(data):
		p.problem(0, "Die Datei ist nicht in UTF-8 gespeichert")
	case trimmed[0] == '{':
		p.json(data)
	default:
		p.csv(data)
	}
	if len(p.Problems) == 0 {
		p.check(now)
	}
	return p
}

// Bereiche, die erst mit eigenen Tabellen übernommen werden können.
var later = map[string]string{"cardio": "Ausdauer", "body_weight": "Körpergewicht"}

// json liest die Einträge einzeln. So hat jeder Fehler eine Zeile, und einer verdeckt nicht die anderen.
func (p *Parsed) json(data []byte) {
	line := func(offset int64) int { return 1 + bytes.Count(data[:min(int(offset), len(data))], []byte("\n")) }
	dec := json.NewDecoder(bytes.NewReader(data))
	broken := func(err error) {
		if errors.Is(err, errReported) {
			return
		}
		at := dec.InputOffset()
		var syntax *json.SyntaxError
		if errors.As(err, &syntax) {
			at = max(at, syntax.Offset)
		}
		p.problem(line(at), "Hier ist die Datei kein gültiges JSON")
	}
	if _, err := dec.Token(); err != nil {
		broken(err)
		return
	}
	seen := map[string]bool{}
	for dec.More() {
		token, err := dec.Token()
		if err != nil {
			broken(err)
			return
		}
		key, _ := token.(string)
		at := line(dec.InputOffset())
		if seen[key] {
			p.problem(at, "%q kommt doppelt vor", key)
			return
		}
		seen[key] = true

		switch key {
		case "exercises":
			err = list(p, dec, line, key, &p.Exercises, func(e *Exercise, line int) { e.line = line })
		case "programs":
			err = list(p, dec, line, key, &p.Programs, func(e *Program, line int) { e.line = line })
		case "workouts":
			err = list(p, dec, line, key, &p.Workouts, func(e *Workout, line int) { e.line = line })
		default:
			var raw json.RawMessage
			if err = dec.Decode(&raw); err != nil {
				break
			}
			switch key {
			case "format":
				_ = json.Unmarshal(raw, &p.Format)
			case "version":
				_ = json.Unmarshal(raw, &p.Version)
			case "exported_at":
			default:
				p.skipped(key, raw)
			}
		}
		if err != nil {
			broken(err)
			return
		}
	}
	if _, err := dec.Token(); err != nil {
		broken(err)
		return
	}
	if _, err := dec.Token(); err != io.EOF {
		p.problem(line(dec.InputOffset()), "Hinter dem Ende der Datei steht noch etwas")
		return
	}
	switch {
	case p.Format != formatName:
		p.problem(0, `Das ist keine Datei für gymdeck, am Anfang fehlt "format": "gymdeck"`)
	case p.Version != formatVersion:
		p.problem(0, "Diese Fassung des Formats kennt gymdeck nicht, erwartet wird Version %d", formatVersion)
	}
}

func (p *Parsed) skipped(key string, raw json.RawMessage) {
	var entries []json.RawMessage
	if json.Unmarshal(raw, &entries) == nil && len(entries) == 0 {
		return
	}
	if name, ok := later[key]; ok {
		p.Notes = append(p.Notes, fmt.Sprintf("%s (%d) kann gymdeck noch nicht übernehmen. Importiere die Datei später noch einmal, dabei entsteht nichts doppelt.", name, len(entries)))
	} else {
		p.Notes = append(p.Notes, fmt.Sprintf("Unbekannter Bereich %q wird nicht übernommen.", cut(key)))
	}
}

// errReported: Das Problem steht schon in der Liste.
var errReported = errors.New("schon gemeldet")

func list[T any](p *Parsed, dec *json.Decoder, line func(int64) int, key string, out *[]T, place func(*T, int)) error {
	token, err := dec.Token()
	if err != nil {
		return err
	}
	if token == nil { // null ist wie leer
		return nil
	}
	if token != json.Delim('[') {
		p.problem(line(dec.InputOffset()), "%q muss eine Liste sein", key)
		return errReported
	}
	for dec.More() {
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return err
		}
		at := line(dec.InputOffset() - int64(len(raw)))
		var v T
		strict := json.NewDecoder(bytes.NewReader(raw))
		strict.DisallowUnknownFields()
		if err := strict.Decode(&v); err != nil {
			p.problem(at, "%s", explain(err))
			continue
		}
		place(&v, at)
		*out = append(*out, v)
	}
	_, err = dec.Token()
	return err
}

var unknownField = regexp.MustCompile(`unknown field "([^"]*)"`)

func explain(err error) string {
	var wrong *json.UnmarshalTypeError
	if m := unknownField.FindStringSubmatch(err.Error()); m != nil {
		return fmt.Sprintf("Unbekannte Angabe %q", cut(m[1]))
	}
	if errors.As(err, &wrong) && wrong.Field != "" {
		return fmt.Sprintf("Die Angabe %q hat die falsche Form", cut(wrong.Field))
	}
	return "Der Eintrag hat die falsche Form"
}

var csvColumns = []string{"date", "program_day", "exercise", "set", "kg", "reps", "seconds", "warmup", "note"}

func (p *Parsed) csv(data []byte) {
	head, _, _ := bytes.Cut(data, []byte("\n"))
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	if bytes.Count(head, []byte(";")) > bytes.Count(head, []byte(",")) {
		r.Comma = ';'
	}
	header, err := r.Read()
	if err != nil {
		p.problem(1, "Das ist weder JSON noch CSV")
		return
	}
	column := map[string]int{}
	for i, name := range header {
		name = strings.ToLower(strings.TrimSpace(name))
		if _, twice := column[name]; twice {
			p.problem(1, "Die Spalte %q kommt doppelt vor", cut(name))
		}
		column[name] = i
	}
	has := func(name string) bool { _, ok := column[name]; return ok }
	if !has("exercise") && has("date") && (has("kg") || has("duration_min")) {
		p.problem(1, "Ausdauer und Körpergewicht kann gymdeck noch nicht übernehmen")
		return
	}
	for _, name := range []string{"date", "exercise"} {
		if !has(name) {
			p.problem(1, "Die Spalte %q fehlt", name)
		}
	}
	if !has("reps") && !has("seconds") {
		p.problem(1, `Eine Spalte "reps" oder "seconds" fehlt`)
	}
	for name := range column {
		if !slices.Contains(csvColumns, name) {
			p.problem(1, "Unbekannte Spalte %q", cut(name))
		}
	}
	if len(p.Problems) > 0 {
		return
	}

	workouts, exercises := map[string]int{}, map[string]int{}
	for {
		record, err := r.Read()
		if err == io.EOF {
			return
		}
		var broken *csv.ParseError
		if errors.As(err, &broken) {
			p.problem(broken.Line, "Hier stimmen die Anführungszeichen nicht")
			return
		}
		if err != nil {
			p.problem(0, "Die Datei lässt sich nicht lesen")
			return
		}
		line, _ := r.FieldPos(0)
		if len(record) != len(header) {
			p.problem(line, "%d Spalten statt %d", len(record), len(header))
			continue
		}
		get := func(name string) string {
			if i, ok := column[name]; ok {
				return unescape(strings.TrimSpace(record[i]))
			}
			return ""
		}
		if strings.Join(record, "") == "" {
			continue
		}

		date, day, name := get("date"), get("program_day"), get("exercise")
		if t, err := time.Parse("2.1.2006", date); err == nil {
			date = t.Format(time.DateOnly)
		}
		set := Set{line: line}
		if kg := get("kg"); kg != "" {
			set.Kg = new(Kg)
			if f, err := strconv.ParseFloat(strings.Replace(kg, ",", ".", 1), 64); err != nil || set.Kg.set(f) != nil {
				p.problem(line, "%q ist kein Gewicht", cut(kg))
			}
		}
		set.Reps, set.Seconds = p.count(line, get("reps")), p.count(line, get("seconds"))
		switch v := strings.ToLower(get("warmup")); v {
		case "", "0", "false", "nein", "falsch":
		case "1", "true", "ja", "wahr", "x":
			set.Warmup = true
		default:
			p.problem(line, "%q in der Spalte warmup ist weder ja noch nein", cut(v))
		}

		key := date + "\x00" + fold(day)
		i, ok := workouts[key]
		if !ok {
			i = len(p.Workouts)
			workouts[key] = i
			p.Workouts = append(p.Workouts, Workout{Date: date, ProgramDay: day, line: line})
		}
		w := &p.Workouts[i]
		if note := get("note"); note != "" && !slices.Contains(strings.Split(w.Note, "\n"), note) {
			w.Note = strings.TrimPrefix(w.Note+"\n"+note, "\n")
		}
		key += "\x00" + fold(name)
		j, ok := exercises[key]
		if !ok {
			j = len(w.Exercises)
			exercises[key] = j
			w.Exercises = append(w.Exercises, WorkoutExercise{Name: name, line: line})
		}
		w.Exercises[j].Sets = append(w.Exercises[j].Sets, set)
	}
}

func (p *Parsed) count(line int, text string) *int {
	if text == "" {
		return nil
	}
	n, err := strconv.Atoi(text)
	if err != nil {
		p.problem(line, "%q ist keine ganze Zahl", cut(text))
	}
	return &n
}

// check prüft dieselben Grenzen wie die Eingabe in der App.
func (p *Parsed) check(now time.Time) {
	ids := map[string]bool{}
	id := func(line int, id string) {
		if id == "" {
			return
		}
		if !uuid.MatchString(id) {
			p.problem(line, "Ungültige ID %q", cut(id))
		} else if ids[id] {
			p.problem(line, "Die ID %s kommt doppelt vor", id)
		}
		ids[id] = true
	}
	text := func(line int, what string, s *string, shortest, longest int) {
		if shortest > 0 {
			*s = strings.TrimSpace(*s)
		}
		switch n := utf8.RuneCountInString(*s); {
		case n < shortest:
			p.problem(line, "%s fehlt", what)
		case n > longest:
			p.problem(line, "%s ist zu lang, erlaubt sind %d Zeichen", what, longest)
		case strings.ContainsFunc(*s, func(r rune) bool { return unicode.IsControl(r) && r != '\n' }):
			p.problem(line, "%s enthält ungültige Zeichen", what)
		}
	}
	number := func(line int, what string, n, low, high int) {
		if n < low || n > high {
			p.problem(line, "%s muss zwischen %d und %d liegen", what, low, high)
		}
	}
	target := func(line int, t *Target) {
		number(line, "Zahl der Sätze", t.Sets, 1, 20)
		number(line, "Untergrenze", t.Min, 1, 3600)
		number(line, "Obergrenze", t.Max, max(1, t.Min), 3600)
		number(line, "Supersatz", t.Superset, 0, 50)
		if t.RestS != nil {
			number(line, "Pause", *t.RestS, 0, 3600)
		}
		text(line, "Notiz", &t.Note, 0, 500)
	}

	names := map[string]bool{}
	for i := range p.Exercises {
		e := &p.Exercises[i]
		id(e.line, e.ID)
		text(e.line, "Name der Übung", &e.Name, 1, 80)
		if names[fold(e.Name)] {
			p.problem(e.line, "Die Übung %q kommt doppelt vor", e.Name)
		}
		names[fold(e.Name)] = true
		if !training.Kind(e.Kind).Valid() {
			p.problem(e.line, "Unbekannte Satzart %q", cut(e.Kind))
		}
		number(e.line, "Gewichtsstufe in kg", int(e.StepKg+999)/1000, 0, 100)
		for _, m := range e.Muscles {
			if !slices.Contains(training.Muscles, m) {
				p.problem(e.line, "Unbekannte Muskelgruppe %q", cut(m))
			}
		}
	}
	for i := range p.Programs {
		x := &p.Programs[i]
		id(x.line, x.ID)
		text(x.line, "Name des Programms", &x.Name, 1, 80)
		if !training.Schedule(x.Schedule).Valid() {
			p.problem(x.line, "Unbekannte Reihenfolge %q", cut(x.Schedule))
		}
		number(x.line, "Zahl der Einheiten", len(x.Days), 0, 30)
		for j := range x.Days {
			d := &x.Days[j]
			id(x.line, d.ID)
			text(x.line, "Name der Einheit", &d.Name, 1, 80)
			number(x.line, "Wochentag", d.Weekday, 0, 7)
			number(x.line, "Zahl der Übungen je Einheit", len(d.Exercises), 0, 50)
			for k := range d.Exercises {
				e := &d.Exercises[k]
				id(x.line, e.ID)
				text(x.line, "Name der Übung", &e.Name, 1, 80)
				target(x.line, &e.Target)
			}
		}
	}
	tomorrow := now.In(training.Berlin).AddDate(0, 0, 1).Format(time.DateOnly)
	for i := range p.Workouts {
		w := &p.Workouts[i]
		id(w.line, w.ID)
		if _, err := time.Parse(time.DateOnly, w.Date); err != nil {
			p.problem(w.line, "%q ist kein Datum wie 2026-01-05", cut(w.Date))
			continue
		}
		// Der eigene Export muss immer wieder einlesbar sein, auch wenn eine Uhr falsch ging.
		if w.Date > tomorrow && w.ID == "" {
			p.problem(w.line, "Das Datum %s liegt in der Zukunft", w.Date)
		}
		if w.ProgramDay = strings.TrimSpace(w.ProgramDay); w.ProgramDay == "" {
			w.ProgramDay = "Training"
		}
		text(w.line, "Name der Einheit", &w.ProgramDay, 1, 80)
		text(w.line, "Notiz", &w.Note, 0, 2000)
		if w.ProgramDayID != "" && !uuid.MatchString(w.ProgramDayID) {
			p.problem(w.line, "Ungültige ID %q", cut(w.ProgramDayID))
		}
		if w.Source != "" && w.Source != "manual" && w.Source != "import" {
			p.problem(w.line, "Unbekannte Herkunft %q", cut(w.Source))
		}
		p.times(w)
		number(w.line, "Zahl der Übungen", len(w.Exercises), 0, 100)
		for j := range w.Exercises {
			e := &w.Exercises[j]
			line := max(w.line, e.line)
			id(line, e.ID)
			text(line, "Name der Übung", &e.Name, 1, 80)
			if e.Target != nil {
				target(line, e.Target)
			}
			number(line, "Zahl der Sätze", len(e.Sets), 0, 100)
			for k, s := range e.Sets {
				line, where := max(line, s.line), fmt.Sprintf("%s, Satz %d: ", e.Name, k+1)
				id(line, s.ID)
				if s.Kg != nil && (*s.Kg < 0 || *s.Kg > 2_000_000) {
					p.problem(line, "%sGewicht muss zwischen 0 und 2000 kg liegen", where)
				}
				switch {
				case s.Reps == nil && s.Seconds == nil:
					p.problem(line, "%sWiederholungen oder Sekunden fehlen", where)
				case s.Reps != nil && s.Seconds != nil:
					p.problem(line, "%sentweder Wiederholungen oder Sekunden, nicht beides", where)
				default:
					number(line, where+"Wiederholungen oder Sekunden", s.value(), 0, 100_000)
				}
			}
		}
	}
}

func (s Set) value() int {
	if s.Seconds != nil {
		return *s.Seconds
	}
	return *s.Reps
}

func (p *Parsed) times(w *Workout) {
	moment := func(text string) *time.Time {
		if text == "" {
			return nil
		}
		t, err := time.Parse(time.RFC3339, text)
		if err != nil {
			t, err = time.ParseInLocation("2006-01-02 15:04", w.Date+" "+text, training.Berlin)
		}
		if err != nil {
			p.problem(w.line, "%q ist keine Uhrzeit wie 18:30", cut(text))
			return nil
		}
		t = t.UTC().Truncate(time.Second)
		return &t
	}
	w.start, w.end = moment(w.Start), moment(w.End)
	if d := w.DurationMin; d != nil {
		switch {
		case *d < 0 || *d > 24*60:
			p.problem(w.line, "Die Dauer muss zwischen 0 und 1440 Minuten liegen")
		case w.End != "":
			p.problem(w.line, "Entweder end oder duration_min, nicht beides")
		case w.start == nil:
			// Ohne Beginn lässt sich die Dauer nicht einordnen.
			p.Notes = append(p.Notes, fmt.Sprintf("Training vom %s: Die Dauer entfällt, weil der Beginn fehlt.", w.Date))
		default:
			end := w.start.Add(time.Duration(*d * float64(time.Minute))).Truncate(time.Second)
			w.end = &end
		}
	}
	if w.start != nil && w.end != nil && w.end.Before(*w.start) {
		p.problem(w.line, "Das Ende liegt vor dem Beginn")
	}
}

var uuid = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// fold vergleicht Namen wie die Datenbank (NOCASE): Nur A–Z gilt als gleich mit a–z.
func fold(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, s)
}

// cut kürzt Text aus der Datei für Fehlermeldungen.
func cut(s string) string {
	if r := []rune(s); len(r) > 40 {
		return string(r[:40]) + "…"
	}
	return s
}
