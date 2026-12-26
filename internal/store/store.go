// Package store kapselt die SQLite-Datenbank: Öffnen, Migrationen, Backups.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	_ "modernc.org/sqlite"
)

const dbName = "gymdeck.db"

//go:embed migrations/*.sql
var embedded embed.FS

type Store struct {
	db  *sql.DB
	dir string
}

type migration struct {
	version int
	name    string
	sql     string
}

// Open öffnet die Datenbank im Datenverzeichnis und wendet offene Migrationen an.
func Open(ctx context.Context, dir string) (*Store, error) {
	sub, err := fs.Sub(embedded, "migrations")
	if err != nil {
		return nil, err
	}
	return open(ctx, dir, sub)
}

// OpenExisting öffnet eine vorhandene Datenbank, ohne sie zu verändern.
// Gedacht für Unterbefehle, die neben dem laufenden Server arbeiten.
func OpenExisting(ctx context.Context, dir string) (*Store, error) {
	path := filepath.Join(dir, dbName)
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("keine Datenbank gefunden: %w", err)
	}
	return connect(ctx, dir, path)
}

func connect(ctx context.Context, dir, path string) (*Store, error) {
	q := url.Values{}
	for _, p := range []string{"busy_timeout(10000)", "journal_mode(WAL)", "synchronous(FULL)", "foreign_keys(1)"} {
		q.Add("_pragma", p)
	}
	q.Set("_txlock", "immediate")
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: path, RawQuery: q.Encode()}).String())
	if err != nil {
		return nil, err
	}
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("Datenbank öffnen: %w", err)
	}
	return &Store{db: db, dir: dir}, nil
}

func open(ctx context.Context, dir string, migrations fs.FS) (*Store, error) {
	list, err := readMigrations(migrations)
	if err != nil {
		return nil, err
	}
	s, err := connect(ctx, dir, filepath.Join(dir, dbName))
	if err != nil {
		return nil, err
	}
	if err := s.migrate(ctx, list); err != nil {
		_ = s.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

// Check prüft, ob die Datenbank antwortet.
func (s *Store) Check(ctx context.Context) error {
	var n int
	return s.db.QueryRowContext(ctx, `SELECT count(*) FROM schema_migration`).Scan(&n)
}

var migrationName = regexp.MustCompile(`^(\d{4})_[a-z0-9_]+\.sql$`)

func readMigrations(f fs.FS) ([]migration, error) {
	entries, err := fs.ReadDir(f, ".") // nach Namen sortiert
	if err != nil {
		return nil, err
	}
	var list []migration
	for _, e := range entries {
		m := migrationName.FindStringSubmatch(e.Name())
		if m == nil {
			return nil, fmt.Errorf("Migration %q: Name muss 0001_name.sql entsprechen", e.Name())
		}
		v, _ := strconv.Atoi(m[1])
		if v != len(list)+1 {
			return nil, fmt.Errorf("Migration %q: Nummer %d erwartet", e.Name(), len(list)+1)
		}
		b, err := fs.ReadFile(f, e.Name())
		if err != nil {
			return nil, err
		}
		list = append(list, migration{v, e.Name(), string(b)})
	}
	return list, nil
}

// ErrNewerSchema: Die Datenbank stammt von einer neueren gymdeck-Version.
var ErrNewerSchema = errors.New("die Datenbank stammt von einer neueren gymdeck-Version")

func (s *Store) migrate(ctx context.Context, list []migration) error {
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migration (
		version    INTEGER PRIMARY KEY,
		name       TEXT NOT NULL,
		applied_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
	) STRICT`); err != nil {
		return err
	}
	var current int
	if err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(version), 0) FROM schema_migration`).Scan(&current); err != nil {
		return err
	}
	if current > len(list) {
		return fmt.Errorf("%w (Stand %d, dieses Programm kennt %d)", ErrNewerSchema, current, len(list))
	}
	if current == len(list) {
		return nil
	}
	if current > 0 {
		if _, err := s.Backup(ctx, KindMigration); err != nil {
			return fmt.Errorf("Backup vor der Migration: %w", err)
		}
	}
	for _, m := range list[current:] {
		if err := s.apply(ctx, m); err != nil {
			return fmt.Errorf("Migration %s: %w", m.name, err)
		}
	}
	return nil
}

func (s *Store) apply(ctx context.Context, m migration) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, m.sql); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migration (version, name) VALUES (?, ?)`, m.version, m.name); err != nil {
		return err
	}
	return tx.Commit()
}
