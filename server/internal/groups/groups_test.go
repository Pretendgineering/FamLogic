package groups

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

var now = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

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

func account(t *testing.T, db *sql.DB, name string) string {
	t.Helper()
	id := "acc_" + name
	if _, err := db.Exec(`INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES (?, ?, ?, 'x', ?)`, id, name, name, now.Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	return id
}

// ADM-01: two members race to demote each other when they are the only two
// group admins. Exactly one demotion may succeed, the other is refused, and
// the group keeps an admin.
func TestRacingLastGroupAdminDemotions(t *testing.T) {
	for round := 0; round < 10; round++ {
		db, ctx := testDB(t), context.Background()
		g, _ := CreateGroup(ctx, db, "Cedar", now)
		a, _ := AddMembership(ctx, db, g.ID, account(t, db, "jules"), "Jules", true, now)
		b, _ := AddMembership(ctx, db, g.ID, account(t, db, "robin"), "Robin", true, now)

		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i, id := range []string{a.ID, b.ID} {
			wg.Add(1)
			go func(i int, id string) {
				defer wg.Done()
				errs[i] = SetGroupAdmin(ctx, db, id, false)
			}(i, id)
		}
		wg.Wait()
		ok, refused := 0, 0
		for _, e := range errs {
			switch e {
			case nil:
				ok++
			case ErrLastGroupAdmin:
				refused++
			default:
				t.Fatalf("unexpected error %v", e)
			}
		}
		var admins int
		db.QueryRow(`SELECT COUNT(*) FROM memberships WHERE is_group_admin = 1`).Scan(&admins)
		if ok != 1 || refused != 1 || admins != 1 {
			t.Fatalf("round %d: %d succeeded, %d refused, %d admins left", round, ok, refused, admins)
		}
	}
}

func TestRefusedDemotionChangesNothing(t *testing.T) {
	db, ctx := testDB(t), context.Background()
	g, _ := CreateGroup(ctx, db, "Lake", now)
	m, _ := AddMembership(ctx, db, g.ID, account(t, db, "sam"), "Sam", true, now)
	if err := SetGroupAdmin(ctx, db, m.ID, false); err != ErrLastGroupAdmin {
		t.Fatalf("got %v", err)
	}
	if err := RemoveMembership(ctx, db, m.ID, now); err != ErrLastGroupAdmin {
		t.Fatalf("got %v", err)
	}
	var admin int
	var removed sql.NullString
	db.QueryRow(`SELECT is_group_admin, removed_at FROM memberships WHERE id = ?`, m.ID).Scan(&admin, &removed)
	if admin != 1 || removed.Valid {
		t.Fatalf("a refused change was kept: admin=%d removed=%v", admin, removed)
	}
}

func TestAnotherAdminMakesDemotionFine(t *testing.T) {
	db, ctx := testDB(t), context.Background()
	g, _ := CreateGroup(ctx, db, "Cedar", now)
	a, _ := AddMembership(ctx, db, g.ID, account(t, db, "jules"), "Jules", true, now)
	AddMembership(ctx, db, g.ID, account(t, db, "robin"), "Robin", true, now)
	if err := SetGroupAdmin(ctx, db, a.ID, false); err != nil {
		t.Fatal(err)
	}
}

func TestFloorsAreIndependentPerGroup(t *testing.T) {
	db, ctx := testDB(t), context.Background()
	cedar, _ := CreateGroup(ctx, db, "Cedar", now)
	lake, _ := CreateGroup(ctx, db, "Lake", now)
	jules := account(t, db, "jules")
	c, _ := AddMembership(ctx, db, cedar.ID, jules, "Jules", true, now)
	l, _ := AddMembership(ctx, db, lake.ID, jules, "Jules", true, now)
	if c.ID == l.ID {
		t.Fatal("membership IDs must differ between groups")
	}
	// Jules is also an admin of Lake, but that does not satisfy Cedar's floor.
	if err := SetGroupAdmin(ctx, db, c.ID, false); err != ErrLastGroupAdmin {
		t.Fatalf("got %v", err)
	}
}

func TestRacingServerAdminRemovals(t *testing.T) {
	for round := 0; round < 10; round++ {
		db, ctx := testDB(t), context.Background()
		ids := []string{account(t, db, "jules"), account(t, db, "robin")}
		for _, id := range ids {
			AddServerAdmin(ctx, db, id, now)
		}
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i, id := range ids {
			wg.Add(1)
			go func(i int, id string) {
				defer wg.Done()
				errs[i] = RemoveServerAdmin(ctx, db, id, now)
			}(i, id)
		}
		wg.Wait()
		var left int
		db.QueryRow(`SELECT COUNT(*) FROM server_admins WHERE removed_at IS NULL`).Scan(&left)
		if left != 1 {
			t.Fatalf("round %d: %d server admins left (%v)", round, left, fmt.Sprint(errs))
		}
	}
}
