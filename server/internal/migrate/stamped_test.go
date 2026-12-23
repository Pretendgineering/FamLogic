package migrate

import (
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/store"
)

// A database written by the published 1.0.0-alpha.3 upgrades to this code: every later numbered migration
// runs in order, then the stamped ones, the family's data stays, and a recovery point is taken first.
func TestAnAlpha3DatabaseUpgradesToTheCurrentCode(t *testing.T) {
	all, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]Migration{}
	for _, m := range all {
		byName[m.Name] = m
	}
	var old []Migration
	for _, n := range alpha3 {
		m, ok := byName[n]
		if !ok {
			t.Fatalf("%s shipped in 1.0.0-alpha.3 but is gone: a published migration is never renamed or removed", n)
		}
		old = append(old, m)
	}
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	v, err := Up(db, old, filepath.Join(dir, "r0"), clock)
	if err != nil || v != 68 {
		t.Fatalf("building the alpha.3 database: version %d, err %v", v, err)
	}
	if _, err := db.Exec(`INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES ('acc_cedar', 'Jules', 'jules', 'x', '2026-12-22T12:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	// Today's migrations plus a stamped one, as new ones are written from now on.
	stampedOne := Migration{Version: 29990101000000, Name: "29990101000000_probe.sql", SQL: "CREATE TABLE probe (x INTEGER) STRICT"}
	full := append(append([]Migration{}, all...), stampedOne)
	recovery := filepath.Join(dir, "recovery")
	got, err := Up(db, full, recovery, clock)
	if err != nil || got != stampedOne.Version {
		t.Fatalf("upgrade: version %d, err %v", got, err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM accounts WHERE id = 'acc_cedar'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("the family's data survived the upgrade: %d %v", n, err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&n); err != nil || n != len(full) {
		t.Fatalf("every migration is recorded once: %d of %d, %v", n, len(full), err)
	}
	if m, _ := filepath.Glob(filepath.Join(recovery, "before-upgrade-from-0068-*.db")); len(m) != 1 {
		t.Fatalf("a recovery point was taken before the upgrade: %v", m)
	}
	if again, err := Up(db, full, recovery, clock); err != nil || again != got {
		t.Fatalf("running again changes nothing: %d %v", again, err)
	}
}

// Two stamped migrations that merge in the opposite order to their stamps both run, and a database that
// already ran the later one is not refused when the earlier one arrives in a later release.
func TestAnEarlierStampedMigrationThatArrivesLateStillRuns(t *testing.T) {
	dir := t.TempDir()
	db, _ := store.Open(filepath.Join(dir, "s.db"))
	defer db.Close()
	base := Migration{Version: 1, Name: "0001_a.sql", SQL: "CREATE TABLE a (x INTEGER) STRICT"}
	early := Migration{Version: 20261223050000, Name: "20261223050000_early.sql", SQL: "CREATE TABLE early (x INTEGER) STRICT"}
	later := Migration{Version: 20261223070000, Name: "20261223070000_later.sql", SQL: "CREATE TABLE later (x INTEGER) STRICT"}
	if _, err := Up(db, []Migration{base, later}, dir, clock); err != nil {
		t.Fatal(err)
	}
	if _, err := Up(db, []Migration{base, early, later}, dir, clock); err != nil {
		t.Fatalf("the earlier stamp was refused: %v", err)
	}
	for _, tbl := range []string{"a", "early", "later"} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name = ?`, tbl).Scan(&n); err != nil || n != 1 {
			t.Fatalf("table %s was not made: %d %v", tbl, n, err)
		}
	}
}

func TestADatabaseWithAStampedMigrationThisVersionLacksIsRefused(t *testing.T) {
	dir := t.TempDir()
	db, _ := store.Open(filepath.Join(dir, "n.db"))
	defer db.Close()
	base := Migration{Version: 1, Name: "0001_a.sql", SQL: "CREATE TABLE a (x INTEGER) STRICT"}
	newer := Migration{Version: 20261223070000, Name: "20261223070000_later.sql", SQL: "CREATE TABLE later (x INTEGER) STRICT"}
	if _, err := Up(db, []Migration{base, newer}, dir, clock); err != nil {
		t.Fatal(err)
	}
	if _, err := Up(db, []Migration{base}, dir, time.Now); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Fatalf("an older version must not start on a newer database: %v", err)
	}
}

func TestMigrationNamesAreFourDigitsOrFourteen(t *testing.T) {
	ok := fstest.MapFS{"m/0001_a.sql": {Data: []byte("")}, "m/29990101000000_b.sql": {Data: []byte("")}}
	if _, err := Load(ok, "m"); err != nil {
		t.Fatalf("both forms load: %v", err)
	}
	for _, name := range []string{"m/083_a.sql", "m/202612230600_a.sql", "m/12345_a.sql"} {
		if _, err := Load(fstest.MapFS{name: {Data: []byte("")}}, "m"); err == nil {
			t.Fatalf("%s should be refused", name)
		}
	}
	if _, err := Load(fstest.MapFS{"m/29990101000000_a.sql": {Data: []byte("")}, "m/29990101000000_b.sql": {Data: []byte("")}}, "m"); err == nil {
		t.Fatal("two migrations made in the same second are refused")
	}
}
