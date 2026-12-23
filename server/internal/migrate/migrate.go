// Package migrate runs SQL migrations forward only. The first 0001 to 0083 are numbered in a
// sequence and must be applied in order; every newer one is named for the UTC second it was made
// (YYYYMMDDHHMMSS_name.sql), so two people adding one at once never choose the same number, and one
// that merges later than a newer-stamped sibling is still applied (they are independent and additive).
// Before applying
// any migration to a database that already holds data it takes a recovery
// point, and a database newer than this binary knows makes the server refuse
// to start (spec 12.3 and 12.7).
package migrate

import (
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed sql/*.sql
var embedded embed.FS

// Migration is one numbered step.
type Migration struct {
	Version int
	Name    string
	SQL     string
}

// ErrNewerSchema means the database was written by a newer FamLogic.
var ErrNewerSchema = errors.New("the database is newer than this version of FamLogic")

// Embedded returns the migrations built into this binary, in order.
func Embedded() ([]Migration, error) { return Load(embedded, "sql") }

// stamped is true for a timestamp-named migration (14 digits), false for the older numbered ones.
func stamped(v int) bool { return v >= 10_000_000_000_000 }

// Load reads migrations named NNNN_name.sql (the older numbered ones) or YYYYMMDDHHMMSS_name.sql from dir in fsys.
func Load(fsys fs.FS, dir string) ([]Migration, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	var out []Migration
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".sql") {
			continue
		}
		num, _, ok := strings.Cut(strings.TrimSuffix(name, ".sql"), "_")
		v, err := strconv.Atoi(num)
		if !ok || err != nil || v < 1 || (len(num) != 4 && len(num) != 14) || (len(num) == 14 && !stamped(v)) {
			return nil, fmt.Errorf("migration file %q must be named NNNN_name.sql (older ones) or YYYYMMDDHHMMSS_name.sql", name)
		}
		b, err := fs.ReadFile(fsys, dir+"/"+name)
		if err != nil {
			return nil, err
		}
		out = append(out, Migration{Version: v, Name: name, SQL: string(b)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	for i := 1; i < len(out); i++ {
		if out[i].Version == out[i-1].Version {
			return nil, fmt.Errorf("two migrations share version %d", out[i].Version)
		}
	}
	return out, nil
}

// Version returns the schema version recorded in db (0 for a new database).
func Version(db *sql.DB) (int, error) {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version    INTEGER PRIMARY KEY,
		applied_at TEXT NOT NULL
	) STRICT`); err != nil {
		return 0, err
	}
	var v sql.NullInt64
	if err := db.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&v); err != nil {
		return 0, err
	}
	return int(v.Int64), nil
}

// Up applies every pending migration. recoveryDir is where the recovery point
// goes; it is only used when the database already has a schema and there is
// something to apply. It returns the schema version afterwards.
func Up(db *sql.DB, migrations []Migration, recoveryDir string, now func() time.Time) (int, error) {
	cur, err := Version(db)
	if err != nil {
		return 0, err
	}
	byVersion := map[int]bool{}
	for _, m := range migrations {
		byVersion[m.Version] = true
	}
	applied := map[int]bool{}
	curNumbered := 0
	rows, err := db.Query(`SELECT version FROM schema_migrations`)
	if err != nil {
		return cur, err
	}
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return cur, err
		}
		applied[v] = true
		if !stamped(v) && v > curNumbered {
			curNumbered = v
		}
	}
	rows.Close()
	for v := range applied {
		if !byVersion[v] {
			return cur, fmt.Errorf("%w: it has schema %d applied, which this version does not know. Start the newer version, or restore a recovery point made before the upgrade", ErrNewerSchema, v)
		}
	}
	var pending []Migration
	for _, m := range migrations {
		switch {
		case applied[m.Version]:
		case stamped(m.Version):
			// A stamped migration that was never applied runs whatever the database already holds: two
			// merged close together can reach a release in either order, and each stands alone.
			pending = append(pending, m)
		case m.Version > curNumbered:
			pending = append(pending, m)
		default:
			// A numbered migration below the database's highest that it never ran would be skipped
			// for good, so refuse to start rather than lose it.
			return cur, fmt.Errorf("migration %s was never applied to this database, which is already at schema %d: it was numbered out of order", m.Name, curNumbered)
		}
	}
	if len(pending) == 0 {
		return cur, nil
	}
	if cur > 0 {
		if err := recoveryPoint(db, recoveryDir, cur, now()); err != nil {
			return cur, fmt.Errorf("cannot take a recovery point before upgrading: %w", err)
		}
	}
	for _, m := range pending {
		if err := apply(db, m, now()); err != nil {
			return cur, fmt.Errorf("migration %s failed, nothing from it was kept: %w", m.Name, err)
		}
		cur = m.Version
	}
	return cur, nil
}

func apply(db *sql.DB, m Migration, now time.Time) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(m.SQL); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`, m.Version, now.UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	return tx.Commit()
}

// recoveryPoint copies the whole database with SQLite's own online copy.
func recoveryPoint(db *sql.DB, dir string, version int, now time.Time) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	name := fmt.Sprintf("before-upgrade-from-%04d-%s.db", version, now.UTC().Format("20060102T150405Z"))
	dest := filepath.Join(dir, name)
	if _, err := db.Exec(`VACUUM INTO ?`, dest); err != nil {
		return err
	}
	return nil
}
