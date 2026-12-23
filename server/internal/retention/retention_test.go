package retention

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func open(t *testing.T) *sql.DB {
	t.Helper()
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "r.db"))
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

func ago(now time.Time, days int) string {
	return now.AddDate(0, 0, -days).UTC().Format(time.RFC3339Nano)
}

func TestDefaultsAndBounds(t *testing.T) {
	db := open(t)
	s := &Service{DB: db}
	ctx := context.Background()
	got, _ := s.Settings(ctx)
	if got[DeletedRecords] != 30 || got[Versions] != 90 || got[Audit] != 365 {
		t.Fatalf("defaults: %v", got)
	}
	for _, bad := range []struct {
		c string
		d int
	}{{"nonsense", 5}, {Versions, 0}, {Versions, 5000}} {
		if err := s.Set(ctx, "acc_jules", bad.c, bad.d); err != ErrBadInput {
			t.Fatalf("%v: %v", bad, err)
		}
	}
	if err := s.Set(ctx, "acc_jules", Versions, 10); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Settings(ctx); got[Versions] != 10 {
		t.Fatalf("set: %v", got)
	}
}

func TestPurgeAppliesEachPeriod(t *testing.T) {
	db := open(t)
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	s := &Service{DB: db, Now: func() time.Time { return now }}
	ctx := context.Background()
	mustExec := func(q string, a ...any) {
		t.Helper()
		if _, err := db.Exec(q, a...); err != nil {
			t.Fatal(err)
		}
	}
	db.Exec(`PRAGMA foreign_keys = OFF`)
	mustExec(`INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES ('a','a','a','x',?)`, ago(now, 1))
	rec := func(id string, deleted any, rev int) {
		mustExec(`INSERT INTO records (id, group_id, family, schema, owner_id, created_by, created_at, updated_at, revision, class, audience, payload, deleted_at, deleted_by)
			VALUES (?, 'g', 'chores', 1, 'm', 'm', ?, ?, ?, 'shared-ordinary', '{}', x'00', ?, NULL)`, id, ago(now, 200), ago(now, 200), rev, deleted)
	}
	rec("old_deleted", ago(now, 31), 1)
	rec("new_deleted", ago(now, 5), 1)
	rec("live", nil, 3)
	for _, v := range []struct {
		id  string
		rev int
		age int
	}{{"live", 1, 100}, {"live", 2, 95}, {"live", 3, 100}, {"new_deleted", 1, 1}} {
		mustExec(`INSERT INTO record_revisions (record_id, revision, payload, changed_by, changed_at) VALUES (?, ?, x'00', 'm', ?)`, v.id, v.rev, ago(now, v.age))
	}
	mustExec(`INSERT INTO record_conflicts (id, record_id, field, base_revision, kept, rejected, rejected_by, created_at) VALUES ('open','live','f',1,x'00',x'00','m',?)`, ago(now, 300))
	mustExec(`INSERT INTO private_access_audit (id, actor_account_id, subject_account_id, group_id, record_id, reason, device_id, at) VALUES ('old','a','b','g','r','why','d',?), ('new','a','b','g','r','why','d',?)`, ago(now, 400), ago(now, 10))

	res, err := s.Purge(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Records != 1 || res.Versions != 2 || res.Audit != 1 {
		t.Fatalf("purged: %+v", res)
	}
	count := func(q string) (n int) { db.QueryRow(q).Scan(&n); return }
	if count(`SELECT COUNT(*) FROM records`) != 2 {
		t.Fatal("only the old deleted record goes")
	}
	// The current revision of a live record stays even when it is old.
	if count(`SELECT COUNT(*) FROM record_revisions WHERE record_id='live' AND revision=3`) != 1 {
		t.Fatal("the current version must stay")
	}
	if count(`SELECT COUNT(*) FROM record_conflicts WHERE id='open'`) != 1 {
		t.Fatal("an unresolved conflict is never purged")
	}
	if count(`SELECT COUNT(*) FROM private_access_audit`) != 1 {
		t.Fatal("recent audit stays")
	}
}
