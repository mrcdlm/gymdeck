package auth

import (
	"sync"
	"time"
)

// limit: Nach free Fehlversuchen verdoppelt sich die Wartezeit ab 2 Sekunden bis max.
type limit struct {
	free int
	max  time.Duration
}

var (
	limitIP = limit{10, 15 * time.Minute}
	// Kurzes Maximum: Fremde dürfen ein Konto bremsen, aber nie aussperren.
	limitAccount = limit{5, time.Minute}
)

const (
	throttleForget = time.Hour
	throttleMax    = 10_000
)

type throttleKey struct {
	name  string
	limit limit
}

type attempts struct {
	failed      int
	last, until time.Time
}

// throttle zählt Fehlversuche im Speicher. Ein Neustart setzt sie zurück.
type throttle struct {
	mu      sync.Mutex
	entries map[string]attempts
}

func newThrottle() *throttle { return &throttle{entries: map[string]attempts{}} }

// begin zählt den Versuch vorab als gescheitert, damit viele gleichzeitige Anfragen die Grenze nicht umgehen.
// Ist noch eine Wartezeit offen, wird sie zurückgegeben und nichts gezählt.
func (t *throttle) begin(now time.Time, keys ...throttleKey) time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()
	var wait time.Duration
	for _, k := range keys {
		wait = max(wait, t.entries[k.name].until.Sub(now))
	}
	if wait > 0 {
		return wait
	}
	for _, k := range keys {
		e, known := t.entries[k.name]
		if now.Sub(e.last) > throttleForget {
			e = attempts{}
		}
		if !known {
			t.makeRoom(now)
		}
		e.failed++
		e.last = now
		e.until = now.Add(k.limit.delay(e.failed))
		t.entries[k.name] = e
	}
	return 0
}

func (l limit) delay(failed int) time.Duration {
	n := failed - l.free
	switch {
	case n <= 0:
		return 0
	case n > 20:
		return l.max
	}
	return min(l.max, time.Second<<n)
}

// undo nimmt einen Versuch zurück, der kein Fehlversuch war.
func (t *throttle) undo(keys ...throttleKey) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, k := range keys {
		if e, ok := t.entries[k.name]; ok {
			e.failed = max(0, e.failed-1)
			e.until = time.Time{}
			t.entries[k.name] = e
		}
	}
}

func (t *throttle) reset(k throttleKey) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.entries, k.name)
}

// makeRoom begrenzt den Speicher: erst Vergessenes, notfalls beliebige Einträge entfernen.
func (t *throttle) makeRoom(now time.Time) {
	if len(t.entries) < throttleMax {
		return
	}
	for name, e := range t.entries {
		if now.Sub(e.last) > throttleForget {
			delete(t.entries, name)
		}
	}
	for name := range t.entries {
		if len(t.entries) < throttleMax {
			return
		}
		delete(t.entries, name)
	}
}
