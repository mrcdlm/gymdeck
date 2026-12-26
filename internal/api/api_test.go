package api

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/mrcdlm/gymdeck/internal/store"
)

type fakeDB struct{ err error }

func (f fakeDB) Check(context.Context) error                        { return f.err }
func (f fakeDB) Stats() (store.Stats, error)                        { return store.Stats{}, f.err }
func (f fakeDB) Backup(context.Context, store.Kind) (string, error) { return "", f.err }

var files = fstest.MapFS{
	"index.html":           {Data: []byte("<!doctype html>start")},
	"assets/app-abc.js":    {Data: []byte("js")},
	"manifest.webmanifest": {Data: []byte("{}")},
}

func handler(db Database, log io.Writer) http.Handler {
	return New(Options{
		DB: db, Frontend: files,
		TrustedProxies: []netip.Prefix{netip.MustParsePrefix("192.0.2.1/32")},
		Log:            slog.New(slog.NewTextHandler(log, nil)),
	})
}

func get(h http.Handler, method, target string, header map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, nil)
	for k, v := range header {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestHealthz(t *testing.T) {
	if w := get(handler(fakeDB{}, io.Discard), "GET", "/healthz", nil); w.Code != 200 || w.Body.String() != "ok\n" {
		t.Fatalf("%d %q", w.Code, w.Body)
	}
	w := get(handler(fakeDB{errors.New("geheimes Detail")}, io.Discard), "GET", "/healthz", nil)
	if w.Code != 503 || strings.Contains(w.Body.String(), "geheim") {
		t.Fatalf("%d %q", w.Code, w.Body)
	}
}

func TestFrontend(t *testing.T) {
	h := handler(fakeDB{}, io.Discard)
	for _, c := range []struct {
		path, body, cache string
		code              int
	}{
		{"/", "start", "no-cache", 200},
		{"/training", "start", "no-cache", 200},
		{"/assets/app-abc.js", "js", "immutable", 200},
		{"/manifest.webmanifest", "{}", "no-cache", 200},
		{"/assets/alt-xyz.js", "", "", 404},
		{"/assets/", "", "", 404},
		{"/.env", "", "", 404},
		{"/api/unbekannt", "Nicht gefunden", "no-store", 404},
	} {
		w := get(h, "GET", c.path, nil)
		if w.Code != c.code || !strings.Contains(w.Body.String(), c.body) || !strings.Contains(w.Header().Get("Cache-Control"), c.cache) {
			t.Errorf("%s: %d %q %q", c.path, w.Code, w.Body, w.Header().Get("Cache-Control"))
		}
		if !strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'none'") {
			t.Errorf("%s: CSP fehlt", c.path)
		}
	}
}

func TestFrontendIsReadOnly(t *testing.T) {
	if w := get(handler(fakeDB{}, io.Discard), "POST", "/", nil); w.Code != 405 {
		t.Fatalf("%d", w.Code)
	}
}

func TestCrossOriginWriteIsRejected(t *testing.T) {
	h := handler(fakeDB{}, io.Discard)
	if w := get(h, "POST", "/api/x", map[string]string{"Sec-Fetch-Site": "cross-site"}); w.Code != 403 {
		t.Errorf("fremde Seite: %d", w.Code)
	}
	if w := get(h, "POST", "/api/x", map[string]string{"Sec-Fetch-Site": "same-origin"}); w.Code != 404 {
		t.Errorf("eigene Seite: %d", w.Code)
	}
}

func TestClientIP(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}
	for _, c := range []struct{ name, remote, xff, want string }{
		{"direkt", "203.0.113.5:1000", "", "203.0.113.5"},
		{"Header von Fremden zählt nicht", "203.0.113.5:1000", "198.51.100.1", "203.0.113.5"},
		{"über Proxy", "192.0.2.1:1000", "198.51.100.1", "198.51.100.1"},
		{"gefälschter Eintrag links", "192.0.2.1:1000", "10.9.9.9, 198.51.100.1", "198.51.100.1"},
		{"zwei Proxys", "192.0.2.1:1000", "198.51.100.1, 192.0.2.2", "198.51.100.1"},
		{"Unsinn im Header", "192.0.2.1:1000", "quatsch", "192.0.2.1"},
		{"IPv4 in IPv6", "[::ffff:192.0.2.1]:1000", "2001:db8::1", "2001:db8::1"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := clientIP(r, trusted).String(); got != c.want {
			t.Errorf("%s: %s, erwartet %s", c.name, got, c.want)
		}
	}
}

func TestLogHasNoQuery(t *testing.T) {
	var buf bytes.Buffer
	get(handler(fakeDB{}, &buf), "GET", "/auth/callback?code=geheim", nil)
	if s := buf.String(); !strings.Contains(s, "/auth/callback") || strings.Contains(s, "geheim") {
		t.Fatalf("Log: %s", s)
	}
}

func TestPanicIsHandled(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	h := recoverPanics(log, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("Detail") }))
	if w := get(h, "GET", "/", nil); w.Code != 500 || strings.Contains(w.Body.String(), "Detail") {
		t.Fatalf("%d %q", w.Code, w.Body)
	}
}
