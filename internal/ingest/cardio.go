// Package ingest nimmt Daten an, die ein Gerät von selbst schickt. Das Format ist für alle Quellen gleich.
// Es rechnet nur. Gelesen und geschrieben wird in internal/store.
package ingest

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mrcdlm/gymdeck/internal/store"
	"github.com/mrcdlm/gymdeck/internal/training"
)

const maxEntries = 500

// Error ist ein Fehler in der Lieferung, mit einem Text zum Anzeigen.
type Error struct{ text string }

func (e Error) Error() string { return e.text }

func invalid(format string, args ...any) error { return Error{fmt.Sprintf(format, args...)} }

// entry ist eine Einheit in der Lieferung, siehe docs/datenquellen.md.
type entry struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Start       string `json:"start"`
	End         string `json:"end"`
	DurationMin number `json:"duration_min"`
	DistanceKm  number `json:"distance_km"`
	AvgHR       number `json:"avg_hr"`
	MaxHR       number `json:"max_hr"`
	Note        string `json:"note"`
}

// number nimmt auch Text wie „5,2 km“ an, denn so geben Kurzbefehle Zahlen weiter. Leer heißt: nicht bekannt.
type number struct {
	value float64
	unit  string
	known bool
}

var numberText = regexp.MustCompile(`^(\d+(?:[.,]\d+)?)\s*([^\d.,]*)$`)

func (n *number) UnmarshalJSON(b []byte) error {
	text := strings.TrimSpace(string(b))
	if text == "null" {
		return nil
	}
	if text[0] == '"' {
		if err := json.Unmarshal(b, &text); err != nil {
			return err
		}
		if text = strings.TrimFunc(text, unicode.IsSpace); text == "" {
			return nil
		}
		m := numberText.FindStringSubmatch(text)
		if m == nil {
			return invalid("%q ist keine Zahl", cut(text))
		}
		text, n.unit = strings.Replace(m[1], ",", ".", 1), strings.TrimSpace(m[2])
	}
	f, err := strconv.ParseFloat(text, 64)
	if err != nil || f < 0 {
		return invalid("%s ist keine gültige Zahl", cut(text))
	}
	n.value, n.known = f, f > 0
	return nil
}

func cut(s string) string {
	if utf8.RuneCountInString(s) > 40 {
		return string([]rune(s)[:40]) + "…"
	}
	return s
}

// Parse liest eine Einheit oder eine Liste davon. Was kürzer als eine Minute ist, war ein Versehen und wird nur gezählt.
func Parse(data []byte, source string, now time.Time) (list []store.Cardio, short int, err error) {
	if data = bytes.TrimSpace(data); len(data) > 0 && data[0] != '[' {
		data = append(append([]byte{'['}, data...), ']')
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var entries []entry
	if err := dec.Decode(&entries); err != nil {
		return nil, 0, explain(err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, 0, invalid("Das ist kein gültiges JSON")
	}
	if len(entries) > maxEntries {
		return nil, 0, invalid("Höchstens %d Einheiten auf einmal", maxEntries)
	}
	for i, e := range entries {
		c, err := e.cardio(source, now)
		if err != nil {
			return nil, 0, invalid("Einheit %d: %s", i+1, err)
		}
		if *c.DurationS < 60 {
			short++
			continue
		}
		list = append(list, c)
	}
	return list, short, nil
}

func explain(err error) error {
	var own Error
	var wrong *json.UnmarshalTypeError
	if errors.As(err, &own) {
		return own
	}
	if errors.As(err, &wrong) && wrong.Field != "" {
		return invalid("Die Angabe %q hat die falsche Form", cut(wrong.Field))
	}
	if _, field, ok := strings.Cut(err.Error(), "unknown field "); ok {
		return invalid("Unbekannte Angabe %s", cut(field))
	}
	return invalid("Das ist kein gültiges JSON")
}

func moment(what, text string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05-0700"} {
		if t, err := time.Parse(layout, strings.TrimSpace(text)); err == nil {
			return t.UTC().Truncate(time.Second), nil
		}
	}
	return time.Time{}, invalid("%s %q ist kein Zeitpunkt wie 2026-01-05T18:30:00+01:00", what, cut(text))
}

var toMeters = map[string]float64{"": 1000, "km": 1000, "m": 1, "mi": 1609.344}

func (e entry) cardio(source string, now time.Time) (c store.Cardio, err error) {
	start, err := moment("start", e.Start)
	if err != nil {
		return c, err
	}
	if start.After(now.Add(time.Hour)) {
		return c, invalid("Der Beginn liegt in der Zukunft")
	}
	if start.In(training.Berlin).Format(time.DateOnly) < training.FirstDay || !training.Storable(start) {
		return c, invalid("Der Beginn liegt zu weit zurück")
	}
	seconds := int(math.Round(min(e.DurationMin.value, 1e6) * 60))
	if !e.DurationMin.known {
		end, err := moment("end", e.End)
		if err != nil {
			return c, err
		}
		seconds = int(end.Sub(start) / time.Second)
	}
	if seconds < 0 || seconds > 24*60*60 {
		return c, invalid("Die Dauer muss zwischen 0 und 24 Stunden liegen")
	}
	c = store.Cardio{Date: start.In(training.Berlin).Format(time.DateOnly), StartedAt: &start, DurationS: &seconds, Note: strings.TrimSpace(e.Note), Source: source, CreatedAt: now}

	name := strings.TrimSpace(e.Type)
	if name == "" {
		return c, invalid("Die Art fehlt")
	}
	known := false
	if c.Type, known = training.CardioTypeOf(name); !known {
		c.Type, c.Note = training.CardioOther, cmp.Or(c.Note, name)
	}
	for _, text := range []string{name, c.Note, e.ID} {
		if utf8.RuneCountInString(text) > 200 || strings.ContainsFunc(text, unicode.IsControl) {
			return c, invalid("Ein Text ist zu lang oder enthält ungültige Zeichen")
		}
	}
	id := cmp.Or(strings.TrimSpace(e.ID), start.Format(time.RFC3339)+"/"+string(c.Type))
	c.SourceID = &id

	if e.DistanceKm.known {
		factor, ok := toMeters[strings.ToLower(e.DistanceKm.unit)]
		meters := math.Round(e.DistanceKm.value * factor)
		if !ok || meters > 1_000_000 {
			return c, invalid("Die Strecke ist zu groß oder hat eine unbekannte Einheit")
		}
		if m := int(meters); m > 0 {
			c.DistanceM = &m
		}
	}
	if c.AvgHR, err = pulse(e.AvgHR); err != nil {
		return c, err
	}
	if c.MaxHR, err = pulse(e.MaxHR); err != nil {
		return c, err
	}
	if c.AvgHR != nil && c.MaxHR != nil && *c.AvgHR > *c.MaxHR {
		return c, invalid("Der Durchschnittspuls liegt über dem Höchstpuls")
	}
	return c, nil
}

func pulse(n number) (*int, error) {
	if !n.known {
		return nil, nil
	}
	if n.value < 30 || n.value > 250 {
		return nil, invalid("Der Puls muss zwischen 30 und 250 liegen")
	}
	v := int(math.Round(n.value))
	return &v, nil
}

// Result zählt, was aus einer Lieferung geworden ist.
type Result struct {
	Created   int `json:"created"`
	Updated   int `json:"updated"`   // fehlende Angaben ergänzt
	Unchanged int `json:"unchanged"` // schon vollständig da
	Ignored   int `json:"ignored"`   // in gymdeck gelöscht oder kürzer als eine Minute
}

// Merge vergleicht eine Lieferung mit dem Stand und liefert, was zu speichern ist. Vorhandene Angaben bleiben immer stehen,
// ergänzt wird nur, was fehlt. So bleibt Eingetragenes erhalten, und Werte dürfen später nachkommen.
func Merge(known, list []store.Cardio, newID func() string) (changes []store.Cardio, r Result) {
	at := map[string]int{} // ID → Stelle in changes
	for _, c := range list {
		i := find(known, c)
		if i < 0 {
			c.ID = newID()
			at[c.ID] = len(changes)
			known, changes = append(known, c), append(changes, c)
			r.Created++
			continue
		}
		old := &known[i]
		if old.Deleted {
			r.Ignored++
			continue
		}
		if !fill(old, c) {
			r.Unchanged++
			continue
		}
		if j, ok := at[old.ID]; ok { // steht schon in dieser Lieferung
			changes[j] = *old
			r.Unchanged++
			continue
		}
		at[old.ID] = len(changes)
		changes = append(changes, *old)
		r.Updated++
	}
	return changes, r
}

// find sucht dieselbe Einheit: zuerst über die Kennung, dann über die Überschneidung, zuletzt am selben Tag ohne Uhrzeit.
func find(known []store.Cardio, c store.Cardio) int {
	for i, k := range known {
		if k.Source == c.Source && k.SourceID != nil && *k.SourceID == *c.SourceID {
			return i
		}
	}
	for i, k := range known {
		if k.StartedAt != nil && k.DurationS != nil && k.Type.Similar(c.Type) && training.Overlap(*k.StartedAt, *k.DurationS, *c.StartedAt, *c.DurationS) {
			return i
		}
	}
	for i, k := range known {
		if k.StartedAt == nil && !k.Deleted && k.Date == c.Date && k.Type.Similar(c.Type) && near(k.DurationS, c.DurationS) && near(k.DistanceM, c.DistanceM) {
			return i
		}
	}
	return -1
}

// near: Von Hand rundet man gern, bis zu einem Viertel Abweichung gilt als gleich. Unbekanntes widerspricht nicht.
func near(a, b *int) bool {
	return a == nil || b == nil || 4*max(*a-*b, *b-*a) <= max(*a, *b)
}

func fill(old *store.Cardio, c store.Cardio) bool {
	changed := false
	if old.StartedAt == nil {
		old.StartedAt, changed = c.StartedAt, true
	}
	set := func(o **int, n *int) {
		if *o == nil && n != nil {
			*o, changed = n, true
		}
	}
	set(&old.DurationS, c.DurationS)
	set(&old.DistanceM, c.DistanceM)
	if old.MaxHR == nil || c.AvgHR == nil || *c.AvgHR <= *old.MaxHR {
		set(&old.AvgHR, c.AvgHR)
	}
	if old.AvgHR == nil || c.MaxHR == nil || *old.AvgHR <= *c.MaxHR {
		set(&old.MaxHR, c.MaxHR)
	}
	return changed
}
