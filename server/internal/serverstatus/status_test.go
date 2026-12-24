package serverstatus

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/backup"
	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/datadir"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func fixture(t *testing.T) (*Service, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "data")
	l, err := datadir.Prepare(root)
	if err != nil {
		t.Fatal(err)
	}
	db, err := testdb.Open(filepath.Join(l.DB, "famlogic.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, filepath.Join(l.DB, "recovery"), time.Now); err != nil {
		t.Fatal(err)
	}
	key, _ := crypto.NewKey()
	return &Service{DB: db, Layout: l, Backup: key, Keep: 14, Version: "test", Started: time.Now().Add(-time.Hour)}, root
}

func has(ps []string, sub string) bool {
	for _, p := range ps {
		if strings.Contains(p, sub) {
			return true
		}
	}
	return false
}

func TestFreshServerTellsWhatIsMissing(t *testing.T) {
	s, _ := fixture(t)
	st, err := s.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.SchemaVersion == 0 || st.UptimeSeconds < 3500 || st.DatabaseBytes == 0 || st.DiskTotalBytes == 0 {
		t.Fatalf("facts missing: %+v", st)
	}
	if !has(st.Problems, "no backup yet") || !has(st.Problems, "recovery kit has not been saved") {
		t.Fatalf("problems: %v", st.Problems)
	}
}

func TestBackupCheckAndRestoreHold(t *testing.T) {
	ctx := context.Background()
	s, _ := fixture(t)
	if ok, note, _ := s.VerifyNewest(ctx); ok || note == "" {
		t.Fatal("checked a backup that does not exist")
	}
	p, err := backup.CreateInDir(ctx, s.DB, s.Backup, s.Layout.Backups, time.Now(), backup.Sources{})
	if err != nil {
		t.Fatal(err)
	}
	if ok, note, err := s.VerifyNewest(ctx); err != nil || !ok {
		t.Fatalf("good backup: %v %q %v", ok, note, err)
	}
	st, _ := s.Status(ctx)
	if st.BackupCount != 1 || st.NewestBackupAt == nil || st.LastVerifiedAt == nil || !st.LastVerifiedOK || has(st.Problems, "opened and checked") {
		t.Fatalf("after a good check: %+v", st)
	}
	// Damage it: the check must fail and say so.
	b, _ := os.ReadFile(p)
	b[len(b)/2] ^= 0xff
	os.WriteFile(p, b, 0o600)
	if ok, _, _ := s.VerifyNewest(ctx); ok {
		t.Fatal("a damaged backup passed")
	}
	st, _ = s.Status(ctx)
	if st.LastVerifiedOK || !has(st.Problems, "last backup check failed") {
		t.Fatalf("damage not reported: %+v", st.Problems)
	}
	// A wrong key is a failure too, not a crash.
	other, _ := crypto.NewKey()
	s.Backup = other
	if ok, _, _ := s.VerifyNewest(ctx); ok {
		t.Fatal("passed with the wrong key")
	}
	// The hold shows and releases.
	s.DB.Exec(`INSERT INTO instance_state (key, value, changed_at) VALUES ('outbound_hold','restored','2026-12-22T00:00:00Z')`)
	if st, _ = s.Status(ctx); !st.OutboundHeld || !has(st.Problems, "on hold") {
		t.Fatalf("hold: %+v", st)
	}
	if err := s.ReleaseOutbound(ctx, "acc1"); err != nil {
		t.Fatal(err)
	}
	if st, _ = s.Status(ctx); st.OutboundHeld {
		t.Fatal("still held")
	}
}

func TestMonthlyCheckRunsWhenDueOnly(t *testing.T) {
	ctx := context.Background()
	s, _ := fixture(t)
	now := time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	// No backup yet: nothing to do and no error.
	if err := s.verifyIfDue(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := backup.CreateInDir(ctx, s.DB, s.Backup, s.Layout.Backups, now, backup.Sources{}); err != nil {
		t.Fatal(err)
	}
	// Never checked: it runs and records the time.
	if err := s.verifyIfDue(ctx); err != nil {
		t.Fatal(err)
	}
	st, _ := s.Status(ctx)
	if st.LastVerifiedAt == nil || !st.LastVerifiedOK || !st.LastVerifiedAt.Equal(now) {
		t.Fatalf("first check: %+v", st)
	}
	// Twenty days later it is not due, so the record does not move.
	later := now.Add(20 * 24 * time.Hour)
	s.Now = func() time.Time { return later }
	if err := s.verifyIfDue(ctx); err != nil {
		t.Fatal(err)
	}
	if st, _ = s.Status(ctx); !st.LastVerifiedAt.Equal(now) {
		t.Fatalf("ran when not due: %v", st.LastVerifiedAt)
	}
	// Thirty-one days later it is due and runs again.
	later = now.Add(31 * 24 * time.Hour)
	if err := s.verifyIfDue(ctx); err != nil {
		t.Fatal(err)
	}
	if st, _ = s.Status(ctx); !st.LastVerifiedAt.Equal(later) {
		t.Fatalf("did not run when due: %v", st.LastVerifiedAt)
	}
	// A check that is long overdue shows in the problems list.
	s.Now = func() time.Time { return later.Add(45 * 24 * time.Hour) }
	if st, _ = s.Status(ctx); !has(st.Problems, "for 45 days") {
		t.Fatalf("stale check not reported: %v", st.Problems)
	}
	// A damaged backup is reported as an error from the loop.
	s.Now = func() time.Time { return later.Add(90 * 24 * time.Hour) }
	files, _ := backup.List(s.Layout.Backups)
	b, _ := os.ReadFile(files[len(files)-1])
	b[len(b)/2] ^= 0xff
	os.WriteFile(files[len(files)-1], b, 0o600)
	if err := s.verifyIfDue(ctx); err == nil {
		t.Fatal("damaged backup raised no error")
	}
}

func TestStatusCountsAppVersionsWithoutNamingAnyone(t *testing.T) {
	s, _ := fixture(t)
	ctx := context.Background()
	for i, d := range []struct{ app, ver string }{{"android", "1.0.0-alpha.9"}, {"android", "1.0.0-alpha.9"}, {"web", "1.0.0-alpha.9"}, {"android", "1.0.0-alpha.5"}} {
		id := string(rune('a' + i))
		s.DB.ExecContext(ctx, `INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES (?, ?, ?, 'x', '2026-12-24T00:00:00Z')`, id, "u"+id, "u"+id)
		s.DB.ExecContext(ctx, `INSERT INTO devices (id, account_id, name, kind, created_at, app, app_version) VALUES (?, ?, 'Phone', 'phone', '2026-12-24T00:00:00Z', ?, ?)`, id, id, d.app, d.ver)
	}
	s.DB.ExecContext(ctx, `INSERT INTO devices (id, account_id, name, kind, created_at, revoked_at, app, app_version) VALUES ('r', 'a', 'Old', 'phone', '2026-12-24T00:00:00Z', '2026-12-24T01:00:00Z', 'android', '0.1')`)
	st, err := s.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, a := range st.Apps {
		got[a.App+" "+a.Version] = a.Devices
	}
	if len(got) != 3 || got["android 1.0.0-alpha.9"] != 2 || got["web 1.0.0-alpha.9"] != 1 || got["android 1.0.0-alpha.5"] != 1 {
		t.Fatalf("counts: %v", got)
	}
}
