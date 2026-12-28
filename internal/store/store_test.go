package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"
)

func file(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }

func TestOpenEmbedded(t *testing.T) {
	dir := t.TempDir()
	for range 2 { // zweites Öffnen darf nichts erneut anwenden
		s, err := Open(t.Context(), dir)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Check(t.Context()); err != nil {
			t.Fatal(err)
		}
		var mode string
		if err := s.db.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil || mode != "wal" {
			t.Fatalf("journal_mode = %q, %v", mode, err)
		}
		_ = s.Close()
	}
}

func TestMigrationCreatesBackupAndKeepsData(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	one := fstest.MapFS{"0001_a.sql": file(`CREATE TABLE a (x TEXT);`)}
	s, err := open(ctx, dir, one)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO a VALUES ('erfunden')`); err != nil {
		t.Fatal(err)
	}
	if b, _ := s.list(KindMigration); len(b) != 0 {
		t.Fatal("neue Datenbank braucht kein Backup")
	}
	_ = s.Close()

	two := fstest.MapFS{"0001_a.sql": one["0001_a.sql"], "0002_b.sql": file(`ALTER TABLE a ADD COLUMN y TEXT;`)}
	if s, err = open(ctx, dir, two); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var x string
	if err := s.db.QueryRow(`SELECT x FROM a WHERE y IS NULL`).Scan(&x); err != nil || x != "erfunden" {
		t.Fatalf("Daten verloren: %q, %v", x, err)
	}
	if b, _ := s.list(KindMigration); len(b) != 1 {
		t.Fatalf("ein Backup vor der Migration erwartet, bekommen %v", b)
	}
}

func TestCardioTypesFromNotes(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	before := fstest.MapFS{}
	for _, name := range []string{"0001_grundlage", "0002_login", "0003_oidc", "0004_training", "0005_cardio_body_weight", "0006_api_token", "0007_exercise_settings", "0008_cardio_route"} {
		b, err := embedded.ReadFile("migrations/" + name + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		before[name+".sql"] = file(string(b))
	}
	s, err := open(ctx, dir, before)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`PRAGMA foreign_keys = OFF;
		INSERT INTO cardio (id, user_id, type, local_date, duration_s, note, created_at) VALUES
			('a', 'u', 'other', '2030-01-01', 60, 'Crosstrainer', ''), ('b', 'u', 'other', '2030-01-01', 60, ' gehen ', ''),
			('c', 'u', 'other', '2030-01-01', 60, 'Gehen mit Hund', ''), ('d', 'u', 'run', '2030-01-01', 60, 'Wandern', ''), ('e', 'u', 'other', '2030-01-01', 60, '', '')`); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	if s, err = Open(ctx, dir); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var got string
	if err := s.db.QueryRow(`SELECT group_concat(id || ':' || type || ':' || note, '|') FROM (SELECT * FROM cardio ORDER BY id)`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if want := "a:elliptical:|b:walk:|c:other:Gehen mit Hund|d:run:Wandern|e:other:"; got != want {
		t.Errorf("%s, erwartet %s", got, want)
	}
}

func TestFailedMigrationRollsBack(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	good := fstest.MapFS{"0001_a.sql": file(`CREATE TABLE a (x TEXT);`)}
	s, err := open(ctx, dir, good)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()

	bad := fstest.MapFS{"0001_a.sql": good["0001_a.sql"], "0002_b.sql": file(`CREATE TABLE b (x TEXT); KAPUTT;`)}
	if _, err := open(ctx, dir, bad); err == nil {
		t.Fatal("Fehler erwartet")
	}
	if s, err = open(ctx, dir, good); err != nil {
		t.Fatalf("alter Stand muss weiter funktionieren: %v", err)
	}
	defer s.Close()
	var n int
	_ = s.db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE name = 'b'`).Scan(&n)
	if n != 0 {
		t.Fatal("halbe Migration ist stehen geblieben")
	}
}

func TestNewerSchemaIsRefused(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	two := fstest.MapFS{"0001_a.sql": file(`CREATE TABLE a (x TEXT);`), "0002_b.sql": file(`CREATE TABLE b (x TEXT);`)}
	s, err := open(ctx, dir, two)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	if _, err := open(ctx, dir, fstest.MapFS{"0001_a.sql": two["0001_a.sql"]}); !errors.Is(err, ErrNewerSchema) {
		t.Fatalf("ErrNewerSchema erwartet, bekommen %v", err)
	}
}

func TestMigrationNames(t *testing.T) {
	for _, f := range []fstest.MapFS{
		{"1_a.sql": file("")},
		{"0001_a.sql": file(""), "0003_c.sql": file("")},
		{"0001_a.sql": file(""), "0001_b.sql": file("")},
	} {
		if _, err := readMigrations(f); err == nil {
			t.Errorf("Fehler erwartet für %v", f)
		}
	}
}

func TestBackupIsUsableAndPruned(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	s, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.db.Exec(`INSERT INTO app_setting (key, value) VALUES ('test', 'erfunden')`); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2030, 1, 1, 3, 0, 0, 0, time.UTC)
	var last string
	for i := range keep[KindDaily] + 3 {
		if last, err = s.backupAt(ctx, KindDaily, start.AddDate(0, 0, i)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Backup(ctx, KindManual); err != nil {
		t.Fatal(err)
	}
	if b, _ := s.list(KindDaily); len(b) != keep[KindDaily] || b[len(b)-1] != last {
		t.Fatalf("falsche Aufbewahrung: %d Dateien", len(b))
	}
	if b, _ := s.list(KindManual); len(b) != 1 {
		t.Fatal("andere Arten dürfen nicht mit aufgeräumt werden")
	}
	if rest, _ := filepath.Glob(filepath.Join(s.backupDir(), "*.tmp")); len(rest) != 0 {
		t.Fatalf("Reste: %v", rest)
	}

	// Rückspielen: Die Kopie muss als Datenbank funktionieren.
	restored := t.TempDir()
	b, err := os.ReadFile(last)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(restored, dbName), b, 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := Open(ctx, restored)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var v string
	if err := r.db.QueryRow(`SELECT value FROM app_setting WHERE key = 'test'`).Scan(&v); err != nil || v != "erfunden" {
		t.Fatalf("Inhalt fehlt: %q, %v", v, err)
	}
}

func TestDailyDue(t *testing.T) {
	s, err := Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	at := func(day, h, m int) time.Time { return time.Date(2030, 1, day, h, m, 0, 0, time.UTC) }
	check := func(now time.Time, want bool) {
		t.Helper()
		if got, err := s.DailyDue(now); err != nil || got != want {
			t.Errorf("%s: fällig = %v, %v; erwartet %v", now, got, err, want)
		}
	}
	check(at(1, 2, 29), false)
	check(at(1, 2, 30), true)
	if _, err := s.backupAt(context.Background(), KindDaily, at(1, 2, 31)); err != nil {
		t.Fatal(err)
	}
	check(at(1, 23, 0), false)
	check(at(2, 1, 0), false)
	check(at(2, 14, 0), true)
}

func TestOpenExisting(t *testing.T) {
	dir := t.TempDir()
	if _, err := OpenExisting(t.Context(), dir); err == nil {
		t.Fatal("ohne Datenbank Fehler erwartet")
	}
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Fatal("OpenExisting darf nichts anlegen")
	}
}
