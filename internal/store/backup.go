package store

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Kind unterscheidet Backups nach Anlass. Jede Art hat ihre eigene Aufbewahrung.
type Kind string

const (
	KindDaily     Kind = "taeglich"
	KindMigration Kind = "migration"
	KindManual    Kind = "manuell" // auch vor automatischen Updates
)

var keep = map[Kind]int{KindDaily: 14, KindMigration: 5, KindManual: 10}

const stamp = "20060102-150405"

func (s *Store) backupDir() string { return filepath.Join(s.dir, "backups") }

// Backup legt eine geprüfte Kopie der Datenbank an und räumt alte Kopien derselben Art auf.
func (s *Store) Backup(ctx context.Context, kind Kind) (string, error) {
	return s.backupAt(ctx, kind, time.Now())
}

func (s *Store) backupAt(ctx context.Context, kind Kind, now time.Time) (string, error) {
	dir := s.backupDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	final := filepath.Join(dir, fmt.Sprintf("gymdeck-%s-%s.db", now.Format(stamp), kind))
	if _, err := os.Stat(final); err == nil {
		return "", fmt.Errorf("Backup %s gibt es schon", filepath.Base(final))
	}
	// Erst unter anderem Namen schreiben: Eine .db-Datei im Ordner ist immer vollständig und geprüft.
	tmp, err := os.CreateTemp(dir, "unfertig-*.tmp")
	if err != nil {
		return "", err
	}
	_ = tmp.Close()
	defer func() { _ = os.Remove(tmp.Name()) }()

	// VACUUM INTO schreibt auch in eine vorhandene, leere Datei.
	if _, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, tmp.Name()); err != nil {
		return "", fmt.Errorf("Kopie schreiben: %w", err)
	}
	if err := verify(ctx, tmp.Name()); err != nil {
		return "", err
	}
	if err := syncFile(tmp.Name()); err != nil {
		return "", err
	}
	if err := os.Rename(tmp.Name(), final); err != nil {
		return "", err
	}
	if err := syncFile(dir); err != nil {
		return "", err
	}
	return final, s.prune(kind)
}

func syncFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return f.Sync()
}

func verify(ctx context.Context, path string) error {
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro"}).String())
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	var result string
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&result); err != nil {
		return fmt.Errorf("Kopie prüfen: %w", err)
	}
	if result != "ok" {
		return fmt.Errorf("Kopie ist beschädigt: %s", result)
	}
	return nil
}

// list gibt die Backups einer Art zurück, das älteste zuerst.
func (s *Store) list(kind Kind) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(s.backupDir(), "gymdeck-*-"+string(kind)+".db"))
	slices.Sort(files)
	return files, err
}

func (s *Store) prune(kind Kind) error {
	files, err := s.list(kind)
	if err != nil {
		return err
	}
	for len(files) > keep[kind] {
		if err := os.Remove(files[0]); err != nil {
			return err
		}
		files = files[1:]
	}
	return nil
}

// Stats beschreibt die Datenbank für die Verwaltung.
type Stats struct {
	Size       int64     // Bytes, mit WAL-Datei
	LastBackup time.Time // leer, wenn es noch keines gibt
	Backups    int
}

func (s *Store) Stats() (Stats, error) {
	var out Stats
	for _, suffix := range []string{"", "-wal"} {
		info, err := os.Stat(filepath.Join(s.dir, dbName+suffix))
		if err == nil {
			out.Size += info.Size()
		} else if !os.IsNotExist(err) {
			return out, err
		}
	}
	files, err := filepath.Glob(filepath.Join(s.backupDir(), "gymdeck-*.db"))
	if err != nil {
		return out, err
	}
	out.Backups = len(files)
	for _, f := range files {
		name := strings.TrimPrefix(filepath.Base(f), "gymdeck-")
		if t, err := time.ParseInLocation(stamp, name[:min(len(name), len(stamp))], time.Local); err == nil && t.After(out.LastBackup) {
			out.LastBackup = t
		}
	}
	return out, nil
}

// DailyDue meldet, ob das tägliche Backup für heute noch fehlt.
// Fällig ist es ab 02:30 Uhr, ein verpasster Lauf wird tagsüber nachgeholt.
func (s *Store) DailyDue(now time.Time) (bool, error) {
	if now.Hour()*60+now.Minute() < 2*60+30 {
		return false, nil
	}
	files, err := s.list(KindDaily)
	if err != nil || len(files) == 0 {
		return err == nil, err
	}
	last := filepath.Base(files[len(files)-1])
	return !strings.HasPrefix(last, "gymdeck-"+now.Format("20060102")), nil
}
