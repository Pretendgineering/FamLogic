package away

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func TestAwayIsReadFromTheStoredAbsencesByDate(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES ('acc_a', 'a', 'a', 'x', '2026-12-20T00:00:00Z')`)
	mustExec(t, db, `INSERT INTO groups (id, name, created_at) VALUES ('grp_cedar', 'Cedar', '2026-12-20T00:00:00Z')`)
	mustExec(t, db, `INSERT INTO memberships (id, group_id, account_id, display_name, created_at) VALUES ('mem_a', 'grp_cedar', 'acc_a', 'A', '2026-12-20T00:00:00Z')`)
	mustExec(t, db, `INSERT INTO chore_absences (id, group_id, member_id, from_date, until_date, reason, created_by, created_at) VALUES ('ca1', 'grp_cedar', 'mem_a', '2026-12-24', '2026-12-26', 'trip', 'mem_a', '2026-12-20T00:00:00Z')`)
	s := &Service{DB: db}
	ctx := context.Background()
	d := func(day string) time.Time { x, _ := time.Parse("2006-01-02", day); return x }
	for day, want := range map[string]bool{"2026-12-23": false, "2026-12-24": true, "2026-12-26": true, "2026-12-27": false} {
		if got := s.At(ctx, "grp_cedar", "mem_a", d(day)); got != want {
			t.Errorf("%s away = %v, want %v", day, got, want)
		}
	}
	if s.At(ctx, "grp_other", "mem_a", d("2026-12-24")) {
		t.Fatal("another group's absence is not read")
	}
	if !Covers(s.Ranges(ctx, "grp_cedar", "mem_a"), "2026-12-25") || Covers(s.Ranges(ctx, "grp_cedar", "mem_a"), "2026-12-30") {
		t.Fatal("ranges cover their dates")
	}
	var none *Service
	if none.At(ctx, "g", "m", d("2026-12-24")) {
		t.Fatal("no service means nobody is away")
	}
}

func mustExec(t *testing.T, db *sql.DB, q string) {
	t.Helper()
	if _, err := db.Exec(q); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func TestSharedShowsOnlyThoseWhoChoseToShare(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES ('acc_a', 'a', 'a', 'x', '2026-12-20T00:00:00Z'), ('acc_b', 'b', 'b', 'x', '2026-12-20T00:00:00Z')`)
	mustExec(t, db, `INSERT INTO groups (id, name, created_at) VALUES ('grp_cedar', 'Cedar', '2026-12-20T00:00:00Z')`)
	mustExec(t, db, `INSERT INTO memberships (id, group_id, account_id, display_name, created_at) VALUES ('mem_a', 'grp_cedar', 'acc_a', 'A', '2026-12-20T00:00:00Z'), ('mem_b', 'grp_cedar', 'acc_b', 'B', '2026-12-20T00:00:00Z')`)
	mustExec(t, db, `INSERT INTO chore_absences (id, group_id, member_id, from_date, until_date, reason, created_by, created_at) VALUES ('c1', 'grp_cedar', 'mem_a', '2026-12-24', '2026-12-26', 'trip', 'mem_a', '2026-12-20T00:00:00Z'), ('c2', 'grp_cedar', 'mem_b', '2026-12-24', '2026-12-26', '', 'mem_b', '2026-12-20T00:00:00Z')`)
	s := &Service{DB: db}
	at, _ := time.Parse("2006-01-02", "2026-12-25")
	got := s.Shared(context.Background(), "grp_cedar", []string{"mem_a", "mem_b"}, at, func(_ context.Context, _, m string) bool { return m == "mem_a" })
	if len(got) != 1 || got["mem_a"] != "2026-12-26" {
		t.Fatalf("only the person who shares appears, with the last day: %v", got)
	}
	if got := s.Shared(context.Background(), "grp_cedar", []string{"mem_a"}, at, nil); len(got) != 0 {
		t.Fatalf("no choice function shows nobody: %v", got)
	}
	early, _ := time.Parse("2006-01-02", "2026-12-23")
	if got := s.Shared(context.Background(), "grp_cedar", []string{"mem_a"}, early, func(context.Context, string, string) bool { return true }); len(got) != 0 {
		t.Fatalf("not away yet: %v", got)
	}
}
