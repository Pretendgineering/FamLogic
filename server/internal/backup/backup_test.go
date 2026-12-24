package backup

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/store"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func fresh(t *testing.T) (*sql.DB, string) {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "famlogic.db")
	db, err := testdb.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	return db, p
}

func TestBackupAndCleanRestore(t *testing.T) {
	ctx := context.Background()
	db, _ := fresh(t)
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	if _, err := db.Exec(`INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES ('acc_jules','jules','jules','x',?)`, now.Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	key, _ := crypto.NewKey()
	var buf bytes.Buffer
	if err := Create(ctx, db, key, &buf, Sources{}); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(buf.Bytes(), []byte("acc_jules")) {
		t.Fatal("the archive must be sealed")
	}
	dest := filepath.Join(t.TempDir(), "db", "famlogic.db")
	if err := Restore(ctx, bytes.NewReader(buf.Bytes()), key, dest, Sources{}, now); err != nil {
		t.Fatal(err)
	}
	r, err := store.Open(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var u string
	if err := r.QueryRow(`SELECT username FROM accounts WHERE id='acc_jules'`).Scan(&u); err != nil || u != "jules" {
		t.Fatalf("restored data: %q %v", u, err)
	}
	if held, _ := OutboundHeld(ctx, r); !held {
		t.Fatal("outbound channels stay held after a restore")
	}
	if err := ReleaseOutbound(ctx, r); err != nil {
		t.Fatal(err)
	}
	if held, _ := OutboundHeld(ctx, r); held {
		t.Fatal("release")
	}
	// Never over an existing database.
	if err := Restore(ctx, bytes.NewReader(buf.Bytes()), key, dest, Sources{}, now); err != ErrExists {
		t.Fatalf("overwrite: %v", err)
	}
}

func TestRestoreRefusesWrongKeyAndDamage(t *testing.T) {
	ctx := context.Background()
	db, _ := fresh(t)
	key, _ := crypto.NewKey()
	other, _ := crypto.NewKey()
	var buf bytes.Buffer
	if err := Create(ctx, db, key, &buf, Sources{}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	d1 := filepath.Join(t.TempDir(), "a.db")
	if err := Restore(ctx, bytes.NewReader(buf.Bytes()), other, d1, Sources{}, now); err == nil {
		t.Fatal("wrong key restored")
	}
	damaged := append([]byte(nil), buf.Bytes()...)
	damaged[len(damaged)-5] ^= 0xff
	d2 := filepath.Join(t.TempDir(), "b.db")
	if err := Restore(ctx, bytes.NewReader(damaged), key, d2, Sources{}, now); err == nil {
		t.Fatal("damaged archive restored")
	}
	truncated := buf.Bytes()[:len(buf.Bytes())-40]
	d3 := filepath.Join(t.TempDir(), "c.db")
	if err := Restore(ctx, bytes.NewReader(truncated), key, d3, Sources{}, now); err == nil {
		t.Fatal("truncated archive restored")
	}
	for _, p := range []string{d1, d2, d3} {
		if _, err := os.Stat(p); err == nil {
			t.Fatalf("a failed restore left %s behind", p)
		}
	}
}

func TestCreateInDir(t *testing.T) {
	db, _ := fresh(t)
	key, _ := crypto.NewKey()
	p, err := CreateInDir(context.Background(), db, key, filepath.Join(t.TempDir(), "backups"), time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC), Sources{})
	if err != nil || filepath.Base(p) != "famlogic-20261220T120000.000Z.flbk" {
		t.Fatalf("%q %v", p, err)
	}
}

// A new install makes its first backup at start while the monthly check first looks at the folder. The
// check must never meet the archive half written: it reads as "cannot read this backup: wrong key".
func TestAHalfWrittenBackupIsNeverListedAndAFinishedOneChecks(t *testing.T) {
	db, _ := fresh(t)
	key, _ := crypto.NewKey()
	dir := filepath.Join(t.TempDir(), "backups")
	seen := -1
	duringWrite = func(d string) {
		files, _ := List(d)
		seen = len(files)
	}
	defer func() { duringWrite = nil }()
	p, err := CreateInDir(context.Background(), db, key, dir, time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC), Sources{})
	if err != nil {
		t.Fatal(err)
	}
	if seen != 0 {
		t.Fatalf("%d backups were listed while one was still being written", seen)
	}
	files, _ := List(dir)
	if len(files) != 1 || files[0] != p {
		t.Fatalf("after: %v", files)
	}
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := Verify(context.Background(), f, key); err != nil {
		t.Fatalf("a finished backup made with this key must verify: %v", err)
	}
	// What a stopped server left behind is cleared once it is old, and only then.
	old := filepath.Join(dir, unfinishedPrefix+"famlogic-old.flbk")
	fresh := filepath.Join(dir, unfinishedPrefix+"famlogic-new.flbk")
	for _, n := range []string{old, fresh} {
		if err := os.WriteFile(n, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	os.Chtimes(old, time.Now().Add(-3*time.Hour), time.Now().Add(-3*time.Hour))
	sweepUnfinished(dir, time.Now())
	if _, err := os.Stat(old); err == nil {
		t.Error("an old unfinished file was kept")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Error("a recent unfinished file was removed")
	}
}
