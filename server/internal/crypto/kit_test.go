package crypto

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const goodPass = "cedar lake orchard 2026"

func TestKitRoundTripAndImportOnACleanHost(t *testing.T) {
	keyDir := t.TempDir()
	master, _ := CreateMaster(keyDir)
	backup, created, err := OpenBackupKey(keyDir)
	if err != nil || !created {
		t.Fatalf("backup key: %v %v", created, err)
	}
	kit, err := ExportKit(master, backup, goodPass, time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range [][]byte{master[:], backup[:], []byte(goodPass)} {
		if bytes.Contains(kit, secret) {
			t.Fatal("the kit file shows a secret")
		}
	}
	if bytes.Contains(kit, []byte(master.ID())) {
		t.Fatal("the kit file shows a key ID before it is opened")
	}
	opened, err := OpenKit(kit, goodPass)
	if err != nil {
		t.Fatal(err)
	}
	if !opened.Matches(master, backup) || opened.CreatedAt.Year() != 2026 {
		t.Fatalf("kit contents differ: %+v", opened)
	}
	// A clean host: an empty key mount, nothing else.
	fresh := t.TempDir()
	if _, err := ImportKit(kit, goodPass, fresh); err != nil {
		t.Fatal(err)
	}
	m2, err := LoadMaster(fresh)
	if err != nil || m2 != master {
		t.Fatal("master key not restored")
	}
	b2, created, err := OpenBackupKey(fresh)
	if err != nil || created || b2 != backup {
		t.Fatalf("backup key not restored: %v %v", created, err)
	}
	if st, _ := os.Stat(filepath.Join(fresh, MasterKeyFile)); st.Mode().Perm() != 0o600 {
		t.Fatal("restored key file is not private")
	}
}

func TestKitRefusals(t *testing.T) {
	m, b := mustKey(t), mustKey(t)
	if _, err := ExportKit(m, b, "short", time.Now()); err == nil {
		t.Fatal("accepted a short passphrase")
	}
	kit, _ := ExportKit(m, b, goodPass, time.Now())
	if _, err := OpenKit(kit, "cedar lake orchard 2027"); !errors.Is(err, ErrKitPassphrase) {
		t.Fatalf("wrong passphrase: %v", err)
	}
	damaged := bytes.Replace(kit, []byte(`"sealed": "`), []byte(`"sealed": "AA`), 1)
	if _, err := OpenKit(damaged, goodPass); !errors.Is(err, ErrKitPassphrase) {
		t.Fatalf("damaged: %v", err)
	}
	if _, err := OpenKit([]byte("not json"), goodPass); err == nil {
		t.Fatal("opened junk")
	}
	// A crafted kit may not ask for absurd work.
	greedy := bytes.Replace(kit, []byte(`"memory_kib": 65536`), []byte(`"memory_kib": 4000000000`), 1)
	if _, err := OpenKit(greedy, goodPass); err == nil || errors.Is(err, ErrKitPassphrase) {
		t.Fatalf("greedy kit: %v", err)
	}
	// Changing a setting without the passphrase breaks it too.
	slower := bytes.Replace(kit, []byte(`"time": 3`), []byte(`"time": 4`), 1)
	if _, err := OpenKit(slower, goodPass); !errors.Is(err, ErrKitPassphrase) {
		t.Fatalf("changed setting: %v", err)
	}
	// A kit never overwrites keys already on a mount.
	used := t.TempDir()
	CreateMaster(used)
	if _, err := ImportKit(kit, goodPass, used); err == nil {
		t.Fatal("import replaced an existing key")
	}
	if _, err := os.Stat(filepath.Join(used, BackupKeyFile)); err == nil {
		t.Fatal("import left half its work behind")
	}
}

func TestSealedBackupStream(t *testing.T) {
	key := mustKey(t)
	secret := bytes.Repeat([]byte("Lake family ledger row 4120.55\n"), 9000) // several chunks
	var buf bytes.Buffer
	w, err := NewSealedWriter(&buf, key)
	if err != nil {
		t.Fatal(err)
	}
	// Write in odd-sized pieces.
	for p := secret; len(p) > 0; {
		n := min(7919, len(p))
		if _, err := w.Write(p[:n]); err != nil {
			t.Fatal(err)
		}
		p = p[n:]
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	sealed := buf.Bytes()
	if bytes.Contains(sealed, []byte("4120.55")) || bytes.Contains(sealed, []byte("Lake family")) {
		t.Fatal("plaintext visible in the backup")
	}
	read := func(b []byte, k Key) ([]byte, error) {
		r, err := NewSealedReader(bytes.NewReader(b), k)
		if err != nil {
			return nil, err
		}
		return io.ReadAll(r)
	}
	got, err := read(sealed, key)
	if err != nil || !bytes.Equal(got, secret) {
		t.Fatalf("round trip failed: %v", err)
	}
	if _, err := read(sealed, mustKey(t)); err == nil {
		t.Fatal("a different key opened the backup")
	}
	flipped := append([]byte{}, sealed...)
	flipped[len(flipped)/2] ^= 1
	if _, err := read(flipped, key); err == nil {
		t.Fatal("a changed byte went unnoticed")
	}
	if _, err := read(sealed[:len(sealed)-30], key); err == nil {
		t.Fatal("a cut-short backup was accepted")
	}
	// Cutting exactly after a whole chunk must fail too: no last chunk.
	first := len(streamMagic) + 16 + saltSize + 4 + chunkSize + chunkenOverhead
	if _, err := read(sealed[:first], key); err == nil {
		t.Fatal("a backup cut at a chunk boundary was accepted")
	}
	if _, err := read(append(append([]byte{}, sealed...), 0), key); err == nil {
		t.Fatal("bytes after the end were accepted")
	}
	// Swapping two whole chunks must fail.
	c := 4 + chunkSize + chunkenOverhead
	h := len(streamMagic) + 16 + saltSize
	swapped := append([]byte{}, sealed...)
	copy(swapped[h:h+c], sealed[h+c:h+2*c])
	copy(swapped[h+c:h+2*c], sealed[h:h+c])
	if _, err := read(swapped, key); err == nil {
		t.Fatal("reordered chunks were accepted")
	}
	if _, err := read([]byte("PK\x03\x04 plain zip"), key); err == nil {
		t.Fatal("opened a non-backup")
	}
}

func TestEmptyBackupStream(t *testing.T) {
	key := mustKey(t)
	var buf bytes.Buffer
	w, _ := NewSealedWriter(&buf, key)
	w.Close()
	r, err := NewSealedReader(&buf, key)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := io.ReadAll(r); err != nil || len(b) != 0 {
		t.Fatalf("%q %v", b, err)
	}
}

func TestBackupKeyIsSeparateAndRecoverable(t *testing.T) {
	dir := t.TempDir()
	m, _ := CreateMaster(dir)
	b, _, _ := OpenBackupKey(dir)
	if m == b || m.ID() == b.ID() {
		t.Fatal("backup key equals master key")
	}
	again, created, err := OpenBackupKey(dir)
	if err != nil || created || again != b {
		t.Fatal("backup key changed on reload")
	}
	os.WriteFile(filepath.Join(dir, BackupKeyFile), []byte("junk"), 0o600)
	if _, _, err := OpenBackupKey(dir); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Fatalf("damaged backup key: %v", err)
	}
}

// The slice's exit check, end to end: a database copy and a backup are
// unreadable without keys, and the recovery kit alone brings them back on a
// clean host.
func TestExitCheckBackupRestoresFromTheKitOnACleanHost(t *testing.T) {
	path, db := testDB(t)
	keyDir := t.TempDir()
	master, _ := CreateMaster(keyDir)
	backupKey, _, _ := OpenBackupKey(keyDir)
	r := newRing(t, db, master)
	r.EnsureGroup(ctx, "g_cedar")
	sealedRow, _ := r.Seal(ctx, "g_cedar", ClassSensitive, []byte("Cedar budget 77.31"), []byte("b_1"))
	db.Exec(`CREATE TABLE probe (id TEXT PRIMARY KEY, payload BLOB NOT NULL) STRICT`)
	db.Exec(`INSERT INTO probe VALUES ('b_1', ?)`, sealedRow)

	snapshot := filepath.Join(t.TempDir(), "snapshot.db")
	if _, err := db.Exec(`VACUUM INTO ?`, snapshot); err != nil {
		t.Fatal(err)
	}
	plain, _ := os.ReadFile(snapshot)
	if bytes.Contains(plain, []byte("Cedar budget")) {
		t.Fatal("the database copy shows protected content")
	}
	var archive bytes.Buffer
	w, _ := NewSealedWriter(&archive, backupKey)
	w.Write(plain)
	w.Close()
	if bytes.Contains(archive.Bytes(), []byte("SQLite format 3")) {
		t.Fatal("the backup is recognisable as a database")
	}

	kit, err := ExportKit(master, backupKey, goodPass, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// Clean host: only the kit, its passphrase and the backup remain.
	fresh := t.TempDir()
	if _, err := ImportKit(kit, goodPass, fresh); err != nil {
		t.Fatal(err)
	}
	bk, _, _ := OpenBackupKey(fresh)
	rd, err := NewSealedReader(&archive, bk)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := io.ReadAll(rd)
	if err != nil || !bytes.Equal(restored, plain) {
		t.Fatalf("restore: %v", err)
	}
	restoredPath := filepath.Join(t.TempDir(), "restored.db")
	os.WriteFile(restoredPath, restored, 0o600)
	db2, err := storeOpen(restoredPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()
	m2, _ := LoadMaster(fresh)
	r2, err := NewKeyring(ctx, db2, m2, nil, fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	var payload []byte
	db2.QueryRow(`SELECT payload FROM probe WHERE id='b_1'`).Scan(&payload)
	got, err := r2.Open(ctx, "g_cedar", ClassSensitive, payload, []byte("b_1"))
	if err != nil || string(got) != "Cedar budget 77.31" {
		t.Fatalf("restored record: %q %v", got, err)
	}
	_ = path
}
