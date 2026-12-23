package journal

import (
	"context"
	"database/sql"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

// Synthetic group IDs, as in contracts/fixtures.
const (
	cedar = "grp_cedar_test"
	lake  = "grp_lake_test"
)

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "f.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	return db
}

func appendOne(t *testing.T, db *sql.DB, group, kind string) int64 {
	t.Helper()
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	seq, err := Append(ctx, tx, group, kind, "t_1", time.Now())
	if err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return seq
}

func TestSequencesAreIndependentPerGroup(t *testing.T) {
	db := testDB(t)
	for i := int64(1); i <= 3; i++ {
		if got := appendOne(t, db, cedar, "task.created"); got != i {
			t.Fatalf("cedar seq %d, want %d", got, i)
		}
	}
	if got := appendOne(t, db, lake, "task.created"); got != 1 {
		t.Fatalf("lake seq %d, want 1: groups share a sequence", got)
	}
	ctx := context.Background()
	if h, _ := Head(ctx, db, cedar); h != 3 {
		t.Fatalf("cedar head %d", h)
	}
	if h, _ := Head(ctx, db, "grp_empty"); h != 0 {
		t.Fatalf("empty head %d", h)
	}
	lakeEntries, _ := After(ctx, db, lake, 0, 10)
	if len(lakeEntries) != 1 || lakeEntries[0].Group != lake {
		t.Fatalf("lake entries %+v", lakeEntries)
	}
}

func TestAfterReturnsOnlyNewerEntriesInOrder(t *testing.T) {
	db := testDB(t)
	for i := 0; i < 5; i++ {
		appendOne(t, db, cedar, "task.created")
	}
	got, err := After(context.Background(), db, cedar, 2, 10)
	if err != nil || len(got) != 3 || got[0].Seq != 3 || got[2].Seq != 5 {
		t.Fatalf("entries %+v, err %v", got, err)
	}
	if page, _ := After(context.Background(), db, cedar, 0, 2); len(page) != 2 {
		t.Fatalf("limit ignored: %d", len(page))
	}
}

func TestRollbackLeavesNoGap(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	appendOne(t, db, cedar, "task.created")
	tx, _ := db.BeginTx(ctx, nil)
	if _, err := Append(ctx, tx, cedar, "task.created", "t_2", time.Now()); err != nil {
		t.Fatal(err)
	}
	tx.Rollback()
	if got := appendOne(t, db, cedar, "task.created"); got != 2 {
		t.Fatalf("seq %d after a rollback, want 2", got)
	}
}

func TestConcurrentAppendsAreGapFree(t *testing.T) {
	db := testDB(t)
	const workers, each = 8, 10
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		group := cedar
		if w%2 == 1 {
			group = lake
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < each; i++ {
				appendOne(t, db, group, "task.created")
			}
		}()
	}
	wg.Wait()
	ctx := context.Background()
	for _, g := range []string{cedar, lake} {
		entries, err := After(ctx, db, g, 0, 1000)
		if err != nil || len(entries) != workers/2*each {
			t.Fatalf("%s: %d entries, err %v", g, len(entries), err)
		}
		for i, e := range entries {
			if e.Seq != int64(i+1) {
				t.Fatalf("%s: gap at position %d: seq %d", g, i, e.Seq)
			}
		}
	}
}

func TestAppendNeedsGroupAndKind(t *testing.T) {
	db := testDB(t)
	tx, _ := db.Begin()
	defer tx.Rollback()
	if _, err := Append(context.Background(), tx, "", "x", "r", time.Now()); err == nil {
		t.Fatal("expected an error")
	}
}
