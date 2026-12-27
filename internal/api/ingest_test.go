package api

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

// Erfundene Werte.
const delivery = `{"type":"Laufen","start":"2026-01-05T18:30:00+01:00","end":"2026-01-05T19:00:00+01:00","distance_km":"5,2 km","avg_hr":"141,4"}`

// send liefert Daten an wie ein Kurzbefehl: ohne Cookie und ohne Angaben eines Browsers.
func (a *app) send(path, token, body string, want int) string {
	a.t.Helper()
	r := httptest.NewRequest("POST", path, strings.NewReader(body))
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, r)
	if w.Code != want {
		a.t.Fatalf("%s: %d statt %d: %s", path, w.Code, want, w.Body)
	}
	return strings.TrimSpace(w.Body.String())
}

func (d *device) tokenList() (out []tokenJSON) {
	d.t.Helper()
	r := httptest.NewRequest("GET", "/api/tokens", nil)
	r.AddCookie(d.cookie)
	w := httptest.NewRecorder()
	d.h.ServeHTTP(w, r)
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		d.t.Fatal(err)
	}
	return out
}

func TestIngest(t *testing.T) {
	d := newApp(t).setup()
	const path = "/api/ingest/cardio"
	token := d.do("POST", "/api/tokens", `{"name":" iPhone "}`, 200)["token"].(string)
	if x := d.tokenList(); len(x) != 1 || x[0].Name != "iPhone" || x[0].LastUsedAt != nil {
		t.Fatalf("%+v", x)
	}

	if got := d.send(path, token, delivery, 200); got != `{"created":1,"updated":0,"unchanged":0,"ignored":0}` {
		t.Fatal(got)
	}
	if got := d.send(path, token, "["+delivery+","+delivery+"]", 200); got != `{"created":0,"updated":0,"unchanged":2,"ignored":0}` {
		t.Fatal(got)
	}
	list := d.cardioList("").Entries
	if len(list) != 1 || list[0].Source != "apple_health" || list[0].Time != "18:30" || *list[0].DistanceM != 5200 || *list[0].AvgHR != 141 {
		t.Fatalf("%+v", list)
	}
	if d.tokenList()[0].LastUsedAt == nil {
		t.Error("zuletzt empfangen fehlt")
	}

	// Was man in gymdeck löscht, kommt nicht wieder.
	d.do("DELETE", "/api/cardio/"+list[0].ID, "", 204)
	if got := d.send(path, token, delivery, 200); !strings.Contains(got, `"ignored":1`) || len(d.cardioList("").Entries) != 0 {
		t.Fatal(got)
	}
	if got := d.send(path, token, "[]", 200); !strings.Contains(got, `"created":0`) { // Verbindungstest
		t.Fatal(got)
	}
	if got := d.send(path, token, `{"type":"run"}`, 422); !strings.Contains(got, "Einheit 1") {
		t.Fatal(got)
	}
	d.send(path, token, strings.Repeat(" ", maxBody+1), 413)
}

// Ein Schlüssel darf nur anliefern, und nur für den eigenen Benutzer.
func TestTokenRights(t *testing.T) {
	d := newApp(t).setup()
	const path = "/api/ingest/cardio"
	token := d.do("POST", "/api/tokens", `{"name":"iPhone"}`, 200)["token"].(string)
	id := d.tokenList()[0].ID
	max := d.invite("Max")
	if len(max.tokenList()) != 0 {
		t.Error("fremder Schlüssel sichtbar")
	}
	max.do("DELETE", "/api/tokens/"+id, "", 404)
	d.send(path, token, delivery, 200)
	if len(max.cardioList("").Entries) != 0 || len(d.cardioList("").Entries) != 1 {
		t.Error("falscher Benutzer")
	}

	for _, wrong := range []string{"", "gymdeck_", token + "x", strings.ToLower(token)} {
		d.send(path, wrong, delivery, 401)
	}
	d.do("POST", path, delivery, 401) // Eine Sitzung genügt hier nicht.
	for _, other := range []string{"/api/tokens", "/api/invites", "/api/logout", "/api/import"} {
		d.send(other, token, "{}", 401)
	}

	d.do("POST", "/api/tokens", `{"name":""}`, 422)
	d.do("POST", "/api/tokens", `{"name":"`+strings.Repeat("x", 41)+`"}`, 422)
	for range 9 {
		d.do("POST", "/api/tokens", `{"name":"mehr"}`, 200)
	}
	d.do("POST", "/api/tokens", `{"name":"zu viel"}`, 409)
	d.do("DELETE", "/api/tokens/"+id, "", 204)
	d.send(path, token, delivery, 401)
}
