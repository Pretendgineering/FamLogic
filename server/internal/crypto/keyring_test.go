package crypto

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/store"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

var ctx = context.Background()

func fixedNow() time.Time { return time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC) }

// testDB returns a migrated database file path and an open handle.
func testDB(t *testing.T) (string, *sql.DB) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "famlogic.db")
	db, err := testdb.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ms, err := migrate.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrate.Up(db, ms, filepath.Join(dir, "recovery"), fixedNow); err != nil {
		t.Fatal(err)
	}
	return path, db
}

func newRing(t *testing.T, db *sql.DB, master Key) *Keyring {
	t.Helper()
	r, err := NewKeyring(ctx, db, master, nil, fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func mustKey(t *testing.T) Key {
	t.Helper()
	k, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestSealOpenRoundTripAndBindings(t *testing.T) {
	_, db := testDB(t)
	r := newRing(t, db, mustKey(t))
	for _, g := range []string{"g_cedar", "g_lake"} {
		if err := r.EnsureGroup(ctx, g); err != nil {
			t.Fatal(err)
		}
	}
	msg := []byte("Cedar dentist, 9:30 Tuesday")
	sealed, err := r.Seal(ctx, "g_cedar", ClassPrivate, msg, []byte("ev_1"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("dentist")) {
		t.Fatal("plaintext visible in sealed bytes")
	}
	got, err := r.Open(ctx, "g_cedar", ClassPrivate, sealed, []byte("ev_1"))
	if err != nil || !bytes.Equal(got, msg) {
		t.Fatalf("round trip: %q %v", got, err)
	}
	// Each of these must fail: wrong group, class, record, damaged byte, short input.
	bad := append([]byte{}, sealed...)
	bad[len(bad)-1] ^= 1
	for name, f := range map[string]func() ([]byte, error){
		"other group":  func() ([]byte, error) { return r.Open(ctx, "g_lake", ClassPrivate, sealed, []byte("ev_1")) },
		"other class":  func() ([]byte, error) { return r.Open(ctx, "g_cedar", ClassSensitive, sealed, []byte("ev_1")) },
		"other record": func() ([]byte, error) { return r.Open(ctx, "g_cedar", ClassPrivate, sealed, []byte("ev_2")) },
		"tampered":     func() ([]byte, error) { return r.Open(ctx, "g_cedar", ClassPrivate, bad, []byte("ev_1")) },
		"short":        func() ([]byte, error) { return r.Open(ctx, "g_cedar", ClassPrivate, sealed[:10], []byte("ev_1")) },
		"unknown group": func() ([]byte, error) {
			return r.Open(ctx, "g_nobody", ClassPrivate, sealed, []byte("ev_1"))
		},
	} {
		if _, err := f(); !errors.Is(err, ErrCannotDecrypt) {
			t.Errorf("%s: got %v, want ErrCannotDecrypt", name, err)
		}
	}
	// Two seals of the same text differ (fresh nonce).
	again, _ := r.Seal(ctx, "g_cedar", ClassPrivate, msg, []byte("ev_1"))
	if bytes.Equal(again, sealed) {
		t.Fatal("same ciphertext twice")
	}
	if _, err := r.Seal(ctx, "g_nobody", ClassPrivate, msg, nil); err == nil {
		t.Fatal("sealed for a group with no keys")
	}
	if _, err := r.Seal(ctx, "g_cedar", "Bad Class", msg, nil); err == nil {
		t.Fatal("accepted a bad class")
	}
}

func TestCopiedDatabaseIsUnreadableWithoutTheMasterKey(t *testing.T) {
	path, db := testDB(t)
	master := mustKey(t)
	r := newRing(t, db, master)
	r.EnsureGroup(ctx, "g_cedar")
	secret := []byte("Lake family budget: 4120.55 savings")
	sealed, _ := r.Seal(ctx, "g_cedar", ClassSensitive, secret, []byte("b_1"))
	// Stand in for a record table: a sealed payload in a BLOB column.
	db.Exec(`CREATE TABLE probe (id TEXT PRIMARY KEY, payload BLOB NOT NULL) STRICT`)
	if _, err := db.Exec(`INSERT INTO probe (id, payload) VALUES ('b_1', ?)`, sealed); err != nil {
		t.Fatal(err)
	}
	db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	db.Close()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, secret) || bytes.Contains(raw, []byte("4120.55")) {
		t.Fatal("plaintext found in the database file")
	}
	if bytes.Contains(raw, master[:]) {
		t.Fatal("master key found in the database file")
	}
	// A copy opened with a different master key cannot get at anything.
	copyDB, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer copyDB.Close()
	if _, err := NewKeyring(ctx, copyDB, mustKey(t), nil, fixedNow); err == nil {
		t.Fatal("a wrong master key opened the keyring")
	}
	right, err := NewKeyring(ctx, copyDB, master, nil, fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	got, err := right.Open(ctx, "g_cedar", ClassSensitive, sealed, []byte("b_1"))
	if err != nil || !bytes.Equal(got, secret) {
		t.Fatalf("right key: %q %v", got, err)
	}
}

func TestKeysSurviveARestart(t *testing.T) {
	_, db := testDB(t)
	master := mustKey(t)
	r1 := newRing(t, db, master)
	r1.EnsureGroup(ctx, "g_lake")
	sealed, _ := r1.Seal(ctx, "g_lake", ClassPrivate, []byte("hello"), nil)
	r2 := newRing(t, db, master)
	got, err := r2.Open(ctx, "g_lake", ClassPrivate, sealed, nil)
	if err != nil || string(got) != "hello" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestRotatingADataKeyKeepsHistoryReadable(t *testing.T) {
	_, db := testDB(t)
	r := newRing(t, db, mustKey(t))
	r.EnsureGroup(ctx, "g_cedar")
	old, _ := r.Seal(ctx, "g_cedar", ClassPrivate, []byte("before"), nil)
	v, err := r.RotateDataKey(ctx, "g_cedar", ClassPrivate)
	if err != nil || v != 2 {
		t.Fatalf("version %d %v", v, err)
	}
	fresh, _ := r.Seal(ctx, "g_cedar", ClassPrivate, []byte("after"), nil)
	if old[1:5][3] != 1 || fresh[1:5][3] != 2 {
		t.Fatalf("versions %v %v", old[1:5], fresh[1:5])
	}
	for sealed, want := range map[string]string{string(old): "before", string(fresh): "after"} {
		got, err := r.Open(ctx, "g_cedar", ClassPrivate, []byte(sealed), nil)
		if err != nil || string(got) != want {
			t.Fatalf("%q %v", got, err)
		}
	}
	var n int
	db.QueryRow(`SELECT COUNT(*) FROM data_keys WHERE group_id='g_cedar' AND class='private'`).Scan(&n)
	if n != 2 {
		t.Fatalf("%d data keys", n)
	}
}

func TestRotatingTheMasterRewrapsWithoutTouchingRecords(t *testing.T) {
	_, db := testDB(t)
	keyDir := t.TempDir()
	old, err := CreateMaster(keyDir)
	if err != nil {
		t.Fatal(err)
	}
	r := newRing(t, db, old)
	r.EnsureGroup(ctx, "g_cedar")
	sealed, _ := r.Seal(ctx, "g_cedar", ClassSensitive, []byte("ledger"), nil)
	var before []byte
	db.QueryRow(`SELECT wrapped_key FROM data_keys WHERE group_id='g_cedar'`).Scan(&before)

	next := mustKey(t)
	if err := r.RotateMaster(ctx, keyDir, next); err != nil {
		t.Fatal(err)
	}
	if got, _ := LoadMaster(keyDir); got != next {
		t.Fatal("key mount does not hold the new master")
	}
	if p, _ := LoadPrevious(keyDir); p != nil {
		t.Fatal("previous key left behind after a clean rotation")
	}
	var after []byte
	db.QueryRow(`SELECT wrapped_key FROM data_keys WHERE group_id='g_cedar'`).Scan(&after)
	if !bytes.Equal(before, after) {
		t.Fatal("rotating the master changed a data key")
	}
	if _, err := NewKeyring(ctx, db, old, nil, fixedNow); err == nil {
		t.Fatal("the old master still opens the database")
	}
	r2 := newRing(t, db, next)
	got, err := r2.Open(ctx, "g_cedar", ClassSensitive, sealed, nil)
	if err != nil || string(got) != "ledger" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestInterruptedMasterRotationIsFinishedOnNextStart(t *testing.T) {
	_, db := testDB(t)
	keyDir := t.TempDir()
	old, _ := CreateMaster(keyDir)
	r := newRing(t, db, old)
	r.EnsureGroup(ctx, "g_lake")
	sealed, _ := r.Seal(ctx, "g_lake", ClassPrivate, []byte("note"), nil)

	// Simulate a crash after the key files changed but before the database did.
	next := mustKey(t)
	if err := keepPrevious(keyDir, old); err != nil {
		t.Fatal(err)
	}
	if err := replaceMaster(keyDir, next); err != nil {
		t.Fatal(err)
	}
	master, err := LoadMaster(keyDir)
	if err != nil || master != next {
		t.Fatal("setup")
	}
	if _, err := NewKeyring(ctx, db, master, nil, fixedNow); err == nil {
		t.Fatal("opened without the previous key")
	}
	prev, err := LoadPrevious(keyDir)
	if err != nil || prev == nil {
		t.Fatal("previous key missing")
	}
	r2, err := NewKeyring(ctx, db, master, prev, fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	if err := FinishRotation(keyDir); err != nil {
		t.Fatal(err)
	}
	got, err := r2.Open(ctx, "g_lake", ClassPrivate, sealed, nil)
	if err != nil || string(got) != "note" {
		t.Fatalf("%q %v", got, err)
	}
	// And now the new master alone is enough.
	if _, err := NewKeyring(ctx, db, next, nil, fixedNow); err != nil {
		t.Fatal(err)
	}
}

func TestSealOpenPrimitiveRejectsWrongKeyAndContext(t *testing.T) {
	k1, k2 := mustKey(t), mustKey(t)
	s, err := Seal(k1, []byte("x"), []byte("ctx"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Open(k2, s, []byte("ctx")); !errors.Is(err, ErrCannotDecrypt) {
		t.Fatal("wrong key opened")
	}
	if _, err := Open(k1, s, []byte("other")); !errors.Is(err, ErrCannotDecrypt) {
		t.Fatal("wrong context opened")
	}
}

func storeOpen(path string) (*sql.DB, error) { return store.Open(path) }
