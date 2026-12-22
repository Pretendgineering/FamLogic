package backup

import (
	"context"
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
	took, err := RunOnce(ctx, db, key, dir, 2, start)
	if err != nil || !took {
		t.Fatalf("first run: took=%v err=%v", took, err)
	}
	if took, _ := RunOnce(ctx, db, key, dir, 2, start.Add(time.Hour)); took {
		t.Fatal("a second backup was taken within a day")
	}
	// Age the file on disk the way a day passing would, then run on later days.
	for i := 1; i <= 3; i++ {
		files, _ := List(dir)
		old := time.Now().Add(-time.Duration(i) * 25 * time.Hour)
		os.Chtimes(files[len(files)-1], old, old)
		took, err := RunOnce(ctx, db, key, dir, 2, start.Add(time.Duration(i)*25*time.Hour))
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
		p, err := CreateInDir(ctx, db, key, dir, now)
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
