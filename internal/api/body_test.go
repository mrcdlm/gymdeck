package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Erfundene Werte.
const run = `{"type":"run","date":"2026-01-05","time":"18:30","durationS":1800,"distanceM":5000,"avgHr":140,"maxHr":170,"note":"am Kanal"}`

type cardioList struct {
	Entries []cardioJSON
	More    bool
}

func (d *device) cardioList(query string) cardioList {
	d.t.Helper()
	b, _ := json.Marshal(d.do("GET", "/api/cardio"+query, "", 200))
	var out cardioList
	if err := json.Unmarshal(b, &out); err != nil {
		d.t.Fatal(err)
	}
	return out
}

func TestCardio(t *testing.T) {
	d := newApp(t).setup()
	path := "/api/cardio/" + uid(1)
	for range 2 { // zweimal senden ergibt einen Eintrag
		d.do("PUT", path, run, 204)
	}
	list := d.cardioList("")
	if len(list.Entries) != 1 || list.More {
		t.Fatalf("%+v", list)
	}
	e := list.Entries[0]
	if e.Time != "18:30" || *e.DurationS != 1800 || *e.AvgHR != 140 || e.Source != "manual" || e.PaceS != 360 || e.PerM != 1000 {
		t.Errorf("%+v", e)
	}
	d.do("PUT", path, `{"type":"bike","date":"2026-01-04","durationS":3600}`, 204)
	if e := d.cardioList("").Entries[0]; e.Time != "" || e.DistanceM != nil || e.AvgHR != nil || e.PaceS != 0 {
		t.Errorf("%+v", e)
	}

	// Fremde Einträge gibt es nicht.
	max := d.invite("Max")
	max.do("PUT", path, run, 404)
	max.do("DELETE", path, "", 404)
	if len(max.cardioList("").Entries) != 0 {
		t.Error("fremde Einheit sichtbar")
	}
	d.do("DELETE", path, "", 204)
	d.do("DELETE", path, "", 404)
	if len(d.cardioList("").Entries) != 0 {
		t.Error("nicht gelöscht")
	}
}

func TestCardioPages(t *testing.T) {
	d := newApp(t).setup()
	for i := range cardioPage + 1 {
		d.do("PUT", "/api/cardio/"+uid(i), strings.Replace(run, "2026-01-05", fmt.Sprintf("2026-01-%02d", i+1), 1), 204)
	}
	first, second := d.cardioList(""), d.cardioList(fmt.Sprintf("?offset=%d", cardioPage))
	if len(first.Entries) != cardioPage || !first.More || first.Entries[0].Date != "2026-01-21" || len(second.Entries) != 1 || second.More || second.Entries[0].Date != "2026-01-01" {
		t.Fatalf("%+v %+v", first, second)
	}
	d.do("GET", "/api/cardio?offset=-1", "", 400)
	d.do("GET", "/api/body-weight?offset=x", "", 400)
}

func TestBodyInput(t *testing.T) {
	a := newApp(t)
	d := a.setup()
	for _, bad := range []struct {
		old, new string
		want     int
	}{
		{`"run"`, `"fliegen"`, 422}, {`2026-01-05`, `2026-02-30`, 422}, {`2026-01-05`, `2126-01-05`, 422}, {`2026-01-05`, `0000-01-01`, 422}, {`2026-01-05`, `0026-01-05`, 422}, {`18:30`, `25:00`, 422}, {`1800`, `0`, 422}, {`1800`, `90000`, 422}, {`1800`, `1.5`, 400},
		{`5000`, `-1`, 422}, {`5000`, `2000000`, 422}, {`140`, `20`, 422}, {`140`, `171`, 422}, {`170`, `300`, 422}, {`am Kanal`, strings.Repeat("x", 2001), 422},
		{`"durationS":1800,"distanceM":5000,`, ``, 422}, {`"note"`, `"fremd"`, 400},
	} {
		d.do("PUT", "/api/cardio/"+uid(1), strings.Replace(run, bad.old, bad.new, 1), bad.want)
	}
	d.do("PUT", "/api/cardio/x", run, 422)
	d.do("PUT", "/api/body-weight/2026-01-05", `{"weightG":"80"}`, 400)
	for _, bad := range []string{`{"weightG":19999}`, `{"weightG":400001}`, `{}`} {
		d.do("PUT", "/api/body-weight/2026-01-05", bad, 422)
	}
	tomorrow := time.Now().AddDate(0, 0, 3).Format(time.DateOnly)
	for _, date := range []string{"x", "2026-02-30", "0026-01-05", tomorrow} {
		d.do("PUT", "/api/body-weight/"+date, `{"weightG":80000}`, 422)
	}
	d.do("PUT", "/api/cardio/"+uid(1), run, 204)
	d.do("PUT", "/api/body-weight/2026-01-05", `{"weightG":87654}`, 204)
	for _, secret := range []string{"Kanal", "87654", "1800"} {
		if strings.Contains(a.log.String(), secret) {
			t.Errorf("%q steht im Log", secret)
		}
	}
}

func TestBodyWeight(t *testing.T) {
	d := newApp(t).setup()
	weeks := func(d *device) string {
		b, _ := json.Marshal(d.do("GET", "/api/body-weight", "", 200))
		return string(b)
	}
	save := func(date string, g int) {
		t.Helper()
		d.do("PUT", "/api/body-weight/"+date, fmt.Sprintf(`{"weightG":%d}`, g), 204)
	}
	save("2026-01-05", 99000)
	save("2026-01-05", 81000) // der letzte Wert zählt
	save("2026-01-11", 80000)
	save("2026-01-12", 80000)
	want := `{"entries":[` +
		`{"changeG":-500,"days":[{"date":"2026-01-12","weightG":80000}],"meanG":80000,"monday":"2026-01-12"},` +
		`{"changeG":null,"days":[{"date":"2026-01-11","weightG":80000},{"date":"2026-01-05","weightG":81000}],"meanG":80500,"monday":"2026-01-05"}],"more":false,"trend":null}`
	if got := weeks(d); got != want {
		t.Fatalf("\n%s\n%s", got, want)
	}
	max := d.invite("Max")
	max.do("DELETE", "/api/body-weight/2026-01-05", "", 404)
	if got := weeks(max); got != `{"entries":[],"more":false,"trend":null}` {
		t.Error(got)
	}
	d.do("DELETE", "/api/body-weight/2026-01-12", "", 204)
	d.do("DELETE", "/api/body-weight/2026-01-12", "", 404)
	if got := weeks(d); strings.Contains(got, "2026-01-12") {
		t.Error(got)
	}
	if got := d.do("GET", "/api/body-weight?offset=5", "", 200); got["trend"] != nil {
		t.Error("ohne drei Wochen darf es keinen Trend geben")
	}
	save("2026-01-12", 79000) // nach dem Löschen wieder eintragen
	if got := weeks(d); !strings.Contains(got, "79000") {
		t.Error(got)
	}
}
