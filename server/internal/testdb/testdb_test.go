package testdb

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/migrate"
)

func TestACopyIsFullyMigratedAndIndependent(t *testing.T) {
	a, err := Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := Open(filepath.Join(t.TempDir(), "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	ms, _ := migrate.Embedded()
	want := ms[len(ms)-1].Version
	if v, err := migrate.Version(a); err != nil || v != want {
		t.Fatalf("schema %d, want %d: %v", v, want, err)
	}
	if _, err := migrate.Up(a, ms, t.TempDir(), time.Now); err != nil {
		t.Fatalf("nothing is left to apply: %v", err)
	}
	if _, err := a.Exec(`INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES ('x', 'x', 'x', 'x', 'x')`); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := b.QueryRow(`SELECT COUNT(*) FROM accounts`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("the other copy is untouched: %d %v", n, err)
	}
}
