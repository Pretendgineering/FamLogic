package backup

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/store"
)

func TestRunOnceTakesAtMostOneADayAndKeepsTheNewest(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	key, err := crypto.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "backups")
	start := time.Now().UTC().Truncate(time.Second)
	took, err := RunOnce(ctx, db, key, dir, 2, start, Sources{})
	if err != nil || !took {
		t.Fatalf("first run: took=%v err=%v", took, err)
	}
	if took, _ := RunOnce(ctx, db, key, dir, 2, start.Add(time.Hour), Sources{}); took {
		t.Fatal("a second backup was taken within a day")
	}
	// Age the file on disk the way a day passing would, then run on later days.
	for i := 1; i <= 3; i++ {
		files, _ := List(dir)
		old := time.Now().Add(-time.Duration(i) * 25 * time.Hour)
		os.Chtimes(files[len(files)-1], old, old)
		took, err := RunOnce(ctx, db, key, dir, 2, start.Add(time.Duration(i)*25*time.Hour), Sources{})
		if err != nil || !took {
			t.Fatalf("day %d: took=%v err=%v", i, took, err)
		}
	}
	files, _ := List(dir)
	if len(files) != 2 {
		t.Fatalf("kept %d archives, want 2", len(files))
	}
}

func TestPruneLeavesOtherFilesAlone(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"famlogic-20260101T000000Z.flbk", "famlogic-20260102T000000Z.flbk", "notes.txt"} {
		os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o600)
	}
	if n, err := Prune(dir, 1); err != nil || n != 1 {
		t.Fatalf("pruned %d, %v", n, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.txt")); err != nil {
		t.Fatal("an unrelated file was removed")
	}
}

func TestTwoBackupsInTheSameSecondBothSurviveInOrder(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	key, _ := crypto.NewKey()
	dir := t.TempDir()
	now := time.Now().UTC()
	var made []string
	for i := 0; i < 3; i++ { // the very same instant, three times
		p, err := CreateInDir(ctx, db, key, dir, now, Sources{})
		if err != nil {
			t.Fatalf("backup %d: %v", i, err)
		}
		made = append(made, p)
	}
	files, _ := List(dir)
	if len(files) != 3 {
		t.Fatalf("%d files, want 3", len(files))
	}
	for i := range made {
		if files[i] != made[i] {
			t.Fatalf("name order is not creation order: %v vs %v", files, made)
		}
	}
	if n, _ := Prune(dir, 1); n != 2 {
		t.Fatalf("pruned %d", n)
	}
	if left, _ := List(dir); len(left) != 1 || left[0] != made[2] {
		t.Fatalf("prune kept the wrong one: %v", left)
	}
}

func TestArchiveCarriesTheVaultAndBlobsAndRestoresThem(t *testing.T) {
	ctx := context.Background()
	db, _ := fresh(t)
	key, _ := crypto.NewKey()
	root := t.TempDir()
	vault, blobs := filepath.Join(root, "vault"), filepath.Join(root, "blobs")
	os.MkdirAll(filepath.Join(vault, "Cedar household", "_Review"), 0o700)
	os.MkdirAll(blobs, 0o700)
	os.WriteFile(filepath.Join(vault, "Cedar household", "Groceries.md"), []byte("- milk\n"), 0o600)
	os.WriteFile(filepath.Join(vault, "Cedar household", "_Review", "kept.md"), []byte("an edit that was not applied"), 0o600)
	os.WriteFile(filepath.Join(blobs, "photo.bin"), []byte{1, 2, 3}, 0o600)
	os.Symlink("/etc/passwd", filepath.Join(vault, "link"))
	var buf bytes.Buffer
	if err := Create(ctx, db, key, &buf, Sources{Vault: vault, Blobs: blobs}); err != nil {
		t.Fatal(err)
	}
	if err := Verify(ctx, bytes.NewReader(buf.Bytes()), key); err != nil {
		t.Fatalf("verify: %v", err)
	}
	// Restore onto a fresh host whose folders exist and are empty.
	host := t.TempDir()
	nv, nb := filepath.Join(host, "vault"), filepath.Join(host, "blobs")
	os.MkdirAll(nv, 0o700)
	os.MkdirAll(nb, 0o700)
	if err := Restore(ctx, bytes.NewReader(buf.Bytes()), key, filepath.Join(host, "db", "famlogic.db"), Sources{Vault: nv, Blobs: nb}, time.Now()); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		filepath.Join(nv, "Cedar household", "Groceries.md"):       "- milk\n",
		filepath.Join(nv, "Cedar household", "_Review", "kept.md"): "an edit that was not applied",
		filepath.Join(nb, "photo.bin"):                             "\x01\x02\x03",
	} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Fatalf("%s: %q %v", path, got, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(nv, "link")); err == nil {
		t.Fatal("a symbolic link went into the archive")
	}
	// A vault that already holds notes is never overwritten.
	host2 := t.TempDir()
	os.MkdirAll(filepath.Join(host2, "vault"), 0o700)
	os.WriteFile(filepath.Join(host2, "vault", "mine.md"), []byte("x"), 0o600)
	if err := Restore(ctx, bytes.NewReader(buf.Bytes()), key, filepath.Join(host2, "db", "famlogic.db"), Sources{Vault: filepath.Join(host2, "vault")}, time.Now()); err != ErrExists {
		t.Fatalf("restored over notes: %v", err)
	}
	if _, err := os.Stat(filepath.Join(host2, "db", "famlogic.db")); err == nil {
		t.Fatal("database was installed after a refused restore")
	}
}

func TestOldBareDatabaseArchiveStillRestores(t *testing.T) {
	ctx := context.Background()
	db, _ := fresh(t)
	key, _ := crypto.NewKey()
	snap := filepath.Join(t.TempDir(), "s.db")
	if _, err := db.Exec(`VACUUM INTO ?`, snap); err != nil {
		t.Fatal(err)
	}
	f, _ := os.Open(snap)
	var buf bytes.Buffer
	sw, _ := crypto.NewSealedWriter(&buf, key)
	io.Copy(sw, f)
	sw.Close()
	host := t.TempDir()
	if err := Restore(ctx, bytes.NewReader(buf.Bytes()), key, filepath.Join(host, "db", "famlogic.db"), Sources{Vault: filepath.Join(host, "vault")}, time.Now()); err != nil {
		t.Fatalf("old archive: %v", err)
	}
	if err := Verify(ctx, bytes.NewReader(buf.Bytes()), key); err != nil {
		t.Fatalf("verify old archive: %v", err)
	}
}

func TestArchiveWithAnEscapingEntryIsRefused(t *testing.T) {
	key, _ := crypto.NewKey()
	var buf bytes.Buffer
	sw, _ := crypto.NewSealedWriter(&buf, key)
	tw := tar.NewWriter(sw)
	for _, name := range []string{"db/famlogic.db", "vault/../../escape.md"} {
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: 1, Typeflag: tar.TypeReg})
		tw.Write([]byte("x"))
	}
	tw.Close()
	sw.Close()
	host := t.TempDir()
	err := Restore(context.Background(), bytes.NewReader(buf.Bytes()), key, filepath.Join(host, "db", "famlogic.db"), Sources{Vault: filepath.Join(host, "vault")}, time.Now())
	if err == nil {
		t.Fatal("an archive with an escaping path restored")
	}
	if _, statErr := os.Stat(filepath.Join(filepath.Dir(host), "escape.md")); statErr == nil {
		t.Fatal("a file was written outside the folder")
	}
}
