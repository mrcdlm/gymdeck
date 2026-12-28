package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/mrcdlm/gymdeck/internal/auth"
	"github.com/mrcdlm/gymdeck/internal/store"
)

const password = "erfunden-und-lang"

type app struct {
	t    *testing.T
	h    http.Handler
	auth *auth.Service
	log  bytes.Buffer
	maps string // Ordner mit Kartendaten
}

// device ist ein Browser mit eigenem Cookie.
type device struct {
	*app
	cookie *http.Cookie
	known  *http.Cookie // Kennzeichen des Geräts
}

func newApp(t *testing.T) *app {
	t.Helper()
	db, err := store.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	a := &app{t: t, maps: t.TempDir()}
	if a.auth, err = auth.New(t.Context(), db, auth.Options{SecretKey: bytes.Repeat([]byte{7}, 32)}); err != nil {
		t.Fatal(err)
	}
	a.h = New(Options{Version: "1.2.3", DB: db, Store: db, Auth: a.auth, Frontend: files, MapDir: a.maps, Log: slog.New(slog.NewTextHandler(&a.log, nil)),
		TrustedProxies: []netip.Prefix{netip.MustParsePrefix("192.0.2.1/32")}})
	return a
}

func (d *device) do(method, path, body string, want int) map[string]any {
	d.t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if d.cookie != nil {
		r.AddCookie(d.cookie)
	}
	if d.known != nil {
		r.AddCookie(d.known)
	}
	w := httptest.NewRecorder()
	d.h.ServeHTTP(w, r)
	if w.Code != want {
		d.t.Fatalf("%s %s: %d %s, erwartet %d", method, path, w.Code, w.Body, want)
	}
	if cc := w.Header().Get("Cache-Control"); cc != "no-store" {
		d.t.Fatalf("%s %s: Cache-Control %q", method, path, cc)
	}
	for _, c := range w.Result().Cookies() {
		if !strings.HasPrefix(c.Name, "__Host-gymdeck") || !c.Secure || !c.HttpOnly || c.Path != "/" || c.Domain != "" || c.SameSite != http.SameSiteLaxMode {
			d.t.Fatalf("Cookie unsicher: %v", c)
		}
		if c.Name == deviceCookie {
			d.known = c
			continue
		}
		d.cookie = c
		if c.MaxAge < 0 {
			d.cookie = nil
		}
	}
	var out map[string]any
	if b, _ := io.ReadAll(w.Body); len(b) > 0 && b[0] == '{' {
		if err := json.Unmarshal(b, &out); err != nil {
			d.t.Fatal(err)
		}
	}
	return out
}

func (a *app) setup() *device {
	a.t.Helper()
	d := &device{app: a}
	d.do("POST", "/api/setup", `{"code":"`+a.auth.SetupCode()+`","name":"Erika","password":"`+password+`"}`, 200)
	return d
}

func TestAccountFlow(t *testing.T) {
	a := newApp(t)
	guest := &device{app: a}
	if s := guest.do("GET", "/api/status", "", 200); s["setup"] != true || s["user"] != nil {
		t.Fatal(s)
	}
	guest.do("POST", "/api/setup", `{"code":"falsch","name":"Erika","password":"`+password+`"}`, 403)

	admin := a.setup()
	if s := admin.do("GET", "/api/status", "", 200); s["setup"] != false || s["user"].(map[string]any)["name"] != "Erika" {
		t.Fatal(s)
	}
	guest.do("POST", "/api/setup", `{"code":"`+a.auth.SetupCode()+`","name":"Eve","password":"`+password+`"}`, 409)

	// Einladung: Token steht hinter der Raute, der Eingeladene ist kein Admin.
	path := admin.do("POST", "/api/invites", "", 200)["path"].(string)
	token, found := strings.CutPrefix(path, "/einladung#")
	if !found {
		t.Fatal(path)
	}
	guest.do("POST", "/api/invite/accept", `{"token":"`+token+`","name":"Max","password":"kurz"}`, 422)
	guest.do("POST", "/api/invite/accept", `{"token":"`+token+`","name":"Max","password":"`+password+`"}`, 200)
	guest.do("GET", "/api/users", "", 404)
	for _, path := range []string{"/api/invites", "/api/users/x/delete", "/api/users/x/reset", "/api/users/x/admin", "/api/admin/backup"} {
		guest.do("POST", path, "{}", 404)
	}
	guest.do("GET", "/api/admin/system", "", 404)

	// Fremde Sitzungen sind unsichtbar.
	x, err := a.auth.Users(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := a.auth.Sessions(t.Context(), x[0].ID)
	if err != nil || len(sessions) != 1 {
		t.Fatal(sessions, err)
	}
	guest.do("DELETE", "/api/sessions/"+sessions[0].ID, "", 404)
	admin.do("GET", "/api/sessions", "", 200)

	old := *guest
	guest.do("POST", "/api/logout", "", 200)
	if guest.cookie != nil {
		t.Fatal("Cookie muss weg sein")
	}
	old.do("GET", "/api/sessions", "", 401) // auch das alte Token gilt nicht mehr

	for _, secret := range []string{password, token, admin.cookie.Value} {
		if strings.Contains(a.log.String(), secret) {
			t.Fatalf("Geheimnis im Log:\n%s", a.log.String())
		}
	}
}

func TestLoginReplacesSession(t *testing.T) {
	a := newApp(t)
	d := a.setup()
	before := *d
	d.do("POST", "/api/login", `{"name":"Erika","password":"`+password+`"}`, 200)
	if d.cookie.Value == before.cookie.Value {
		t.Fatal("Token muss neu sein")
	}
	before.do("GET", "/api/sessions", "", 401)
	d.do("GET", "/api/sessions", "", 200)
}

func TestEveryAccountEndpointNeedsLogin(t *testing.T) {
	a := newApp(t)
	a.setup()
	for _, e := range []string{
		"POST /api/logout", "GET /api/sessions", "DELETE /api/sessions", "DELETE /api/sessions/x", "POST /api/account/password",
		"POST /api/account/totp", "POST /api/account/totp/confirm", "POST /api/account/totp/disable", "POST /api/account/oidc", "POST /api/account/oidc/unlink",
		"GET /api/users", "POST /api/users/x/delete", "POST /api/users/x/reset", "POST /api/users/x/admin", "POST /api/invites",
		"GET /api/admin/system", "POST /api/admin/backup",
		"GET /api/training", "PUT /api/exercises/x", "DELETE /api/exercises/x", "POST /api/programs/template", "PUT /api/programs/x",
		"DELETE /api/programs/x", "POST /api/programs/x/activate", "GET /api/workouts", "PUT /api/workouts/x",
		"GET /api/calendar", "GET /api/progress", "GET /api/progress/exercises/x",
		"GET /api/cardio", "PUT /api/cardio/x", "DELETE /api/cardio/x", "GET /api/body-weight", "PUT /api/body-weight/x", "DELETE /api/body-weight/x",
	} {
		method, path, _ := strings.Cut(e, " ")
		(&device{app: a}).do(method, path, "{}", 401)
	}
}

func TestLoginAnswers(t *testing.T) {
	a := newApp(t)
	a.setup()
	d := &device{app: a}
	wrong := d.do("POST", "/api/login", `{"name":"Erika","password":"falsch-aber-lang"}`, 403)
	unknown := d.do("POST", "/api/login", `{"name":"Niemand","password":"falsch-aber-lang"}`, 403)
	if wrong["error"] != unknown["error"] {
		t.Fatal("Antworten verraten, ob es das Konto gibt")
	}
	d.do("POST", "/api/login", `{"name":"Erika"`, 400)
	d.do("POST", "/api/login", `{"unbekannt":1}`, 400)
	d.do("POST", "/api/login", `{} {}`, 400)
	d.do("POST", "/api/login", `{"name":"`+strings.Repeat("x", maxBody)+`"}`, 413)
	for range 20 {
		r := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"name":"Erika","password":"falsch-aber-lang"}`))
		w := httptest.NewRecorder()
		a.h.ServeHTTP(w, r)
		if w.Code == 429 {
			if w.Header().Get("Retry-After") == "" {
				t.Fatal("Retry-After fehlt")
			}
			return
		}
	}
	t.Fatal("keine Bremse nach vielen Fehlversuchen")
}

func TestKnownDeviceSurvivesLogout(t *testing.T) {
	a := newApp(t)
	d := a.setup()
	d.do("POST", "/api/logout", "", 200)
	if d.cookie != nil || d.known == nil {
		t.Fatal("nach dem Abmelden darf nur das Kennzeichen bleiben")
	}
	d.do("GET", "/api/sessions", "", 401) // allein gibt es keinen Zugang

	login := func(password, remote string, known *http.Cookie) int {
		r := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"name":"Erika","password":"`+password+`"}`))
		r.RemoteAddr = remote
		if known != nil {
			r.AddCookie(known)
		}
		w := httptest.NewRecorder()
		a.h.ServeHTTP(w, r)
		return w.Code
	}
	for i := range 10 {
		login("falsch-aber-lang", fmt.Sprintf("198.51.100.%d:1", i+1), nil)
	}
	if code := login(password, "203.0.113.9:1", nil); code != 429 {
		t.Fatalf("fremdes Gerät: %d", code)
	}
	if code := login(password, "203.0.113.9:1", d.known); code != 200 {
		t.Fatalf("bekanntes Gerät: %d", code)
	}
	if strings.Contains(a.log.String(), d.known.Value) {
		t.Fatal("Kennzeichen steht im Log")
	}
}

func TestCrossSiteIsRefused(t *testing.T) {
	a := newApp(t)
	d := a.setup()
	r := httptest.NewRequest("POST", "/api/logout", nil)
	r.AddCookie(d.cookie)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
	d.do("GET", "/api/sessions", "", 200)
}

func TestSystem(t *testing.T) {
	a := newApp(t)
	d := a.setup()
	before := d.do("GET", "/api/admin/system", "", 200)
	if before["version"] != "1.2.3" || before["lastBackup"] != nil || before["databaseBytes"].(float64) <= 0 || before["yourIp"] != "192.0.2.1" ||
		before["untrustedProxy"] != false {
		t.Fatal(before)
	}
	for remote, want := range map[string]bool{"192.0.2.1:1": false, "203.0.113.9:1": true} {
		r := httptest.NewRequest("GET", "/api/admin/system", nil)
		r.RemoteAddr = remote
		r.Header.Set("X-Forwarded-For", "198.51.100.7")
		r.AddCookie(d.cookie)
		w := httptest.NewRecorder()
		a.h.ServeHTTP(w, r)
		if got := strings.Contains(w.Body.String(), `"untrustedProxy":true`); got != want {
			t.Errorf("%s: untrustedProxy = %v", remote, got)
		}
	}
	d.do("POST", "/api/admin/backup", "", 204)
	if after := d.do("GET", "/api/admin/system", "", 200); after["lastBackup"] == nil || after["backups"].(float64) != 1 {
		t.Fatal(after)
	}
}
