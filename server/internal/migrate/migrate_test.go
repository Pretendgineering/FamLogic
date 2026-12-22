package migrate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/store"
)

var clock = func() time.Time { return time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC) }

func TestEmbeddedMigrationsLoadInOrder(t *testing.T) {
	ms, err := Embedded()
	if err != nil || len(ms) == 0 || ms[0].Version != 1 {
		t.Fatalf("migrations %v, err %v", ms, err)
	}
}

func TestCleanStartThenRestart(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "f.db"))
	if err != nil {
		t.Fatal(err)
	}
	ms, _ := Embedded()
	v, err := Up(db, ms, filepath.Join(dir, "recovery"), clock)
	if err != nil || v != ms[len(ms)-1].Version {
		t.Fatalf("first run: version %d, err %v", v, err)
	}
	db.Close()

	db, _ = store.Open(filepath.Join(dir, "f.db"))
	defer db.Close()
	if v2, err := Up(db, ms, filepath.Join(dir, "recovery"), clock); err != nil || v2 != v {
		t.Fatalf("restart: version %d, err %v", v2, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "recovery")); err == nil {
		t.Fatal("a restart with nothing to apply took a recovery point")
	}
}

func TestDowngradeIsRefused(t *testing.T) {
	dir := t.TempDir()
	db, _ := store.Open(filepath.Join(dir, "f.db"))
	defer db.Close()
	ms, _ := Embedded()
	if _, err := Up(db, ms, dir, clock); err != nil {
		t.Fatal(err)
	}
	db.Exec(`INSERT INTO schema_migrations (version, applied_at) VALUES (9999, 'x')`)
	_, err := Up(db, ms, dir, clock)
	if err == nil || !strings.Contains(err.Error(), "newer") {
		t.Fatalf("expected a refusal, got %v", err)
	}
}

func TestUpgradeTakesARecoveryPointAndFailureKeepsNothing(t *testing.T) {
	dir := t.TempDir()
	db, _ := store.Open(filepath.Join(dir, "f.db"))
	defer db.Close()
	v1 := fstest.MapFS{"m/0001_a.sql": {Data: []byte(`CREATE TABLE a (x TEXT) STRICT; INSERT INTO a VALUES ('kept');`)}}
	m1, _ := Load(v1, "m")
	if _, err := Up(db, m1, filepath.Join(dir, "rp"), clock); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "rp")); err == nil {
		t.Fatal("a brand new database should not need a recovery point")
	}

	v2 := fstest.MapFS{
		"m/0001_a.sql": v1["m/0001_a.sql"],
		"m/0002_b.sql": {Data: []byte(`CREATE TABLE b (y TEXT) STRICT; THIS IS NOT SQL;`)},
	}
	m2, _ := Load(v2, "m")
	if _, err := Up(db, m2, filepath.Join(dir, "rp"), clock); err == nil {
		t.Fatal("expected the bad migration to fail")
	}
	files, _ := os.ReadDir(filepath.Join(dir, "rp"))
	if len(files) != 1 || !strings.Contains(files[0].Name(), "from-0001") {
		t.Fatalf("recovery point missing: %v", files)
	}
	if _, err := db.Exec(`SELECT * FROM b`); err == nil {
		t.Fatal("table from the failed migration was kept")
	}
	if v, _ := Version(db); v != 1 {
		t.Fatalf("version %d, want 1", v)
	}
	// The recovery point holds the data as it was.
	rp, _ := store.Open(filepath.Join(dir, "rp", files[0].Name()))
	defer rp.Close()
	var got string
	if err := rp.QueryRow(`SELECT x FROM a`).Scan(&got); err != nil || got != "kept" {
		t.Fatalf("recovery point content %q, err %v", got, err)
	}
}

func TestBadFileNameIsRejected(t *testing.T) {
	_, err := Load(fstest.MapFS{"m/oops.sql": {Data: []byte("")}}, "m")
	if err == nil {
		t.Fatal("expected an error")
	}
}

func TestAnOutOfOrderMigrationFailsLoudly(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "o.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := func() time.Time { return time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC) }
	ms := []Migration{{Version: 1, Name: "0001_a.sql", SQL: "CREATE TABLE a (x INTEGER) STRICT"}, {Version: 3, Name: "0003_c.sql", SQL: "CREATE TABLE c (x INTEGER) STRICT"}}
	if _, err := Up(db, ms, dir, now); err != nil {
		t.Fatal(err)
	}
	late := []Migration{ms[0], {Version: 2, Name: "0002_b.sql", SQL: "CREATE TABLE b (x INTEGER) STRICT"}, ms[1]}
	if _, err := Up(db, late, dir, now); err == nil {
		t.Fatal("a migration numbered below the database's highest was accepted")
	}
}
