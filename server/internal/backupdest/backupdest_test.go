package backupdest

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

type fx struct {
	s    *Service
	keys string
	now  time.Time
}

func newFx(t *testing.T) *fx {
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
	f := &fx{keys: filepath.Join(t.TempDir(), "keys"), now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)}
	f.s = &Service{DB: db, Layout: l, KeyDir: f.keys, Key: key, Now: func() time.Time { return f.now }}
	return f
}

func (f *fx) backup(t *testing.T, at time.Time) {
	t.Helper()
	if _, err := backup.CreateInDir(context.Background(), f.s.DB, f.s.Key, f.s.Layout.Backups, at, backup.Sources{}); err != nil {
		t.Fatal(err)
	}
}

func TestRefusesFoldersNextToTheDataOrKeys(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	for _, p := range []string{"relative/dir", f.s.Layout.Backups, f.s.Layout.Root, filepath.Dir(f.s.Layout.Root), filepath.Join(f.keys, "x")} {
		if _, err := f.s.Create(ctx, "a", Input{Name: "bad", Path: p, Enabled: true}); err == nil {
			t.Fatalf("accepted %q", p)
		}
	}
	if _, err := f.s.Create(ctx, "a", Input{Name: "", Path: t.TempDir()}); err == nil {
		t.Fatal("accepted no name")
	}
	if _, err := f.s.Create(ctx, "a", Input{Name: "s3", Kind: "s3", Path: t.TempDir()}); err == nil {
		t.Fatal("accepted a kind that is not built")
	}
}

func TestCopyVerifyAndKeepTheNewest(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	dir := t.TempDir()
	d, err := f.s.Create(ctx, "acc", Input{Name: "USB disk", Path: dir, Keep: 2, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	// No local backup yet: waiting, not a failure.
	got, err := f.s.Run(ctx, d.ID)
	if err != nil || got.LastState != StateWaiting || got.Problem(f.now) == "" {
		t.Fatalf("waiting: %+v %v", got, err)
	}
	for i := 0; i < 3; i++ {
		at := f.now.Add(time.Duration(i) * time.Hour)
		f.backup(t, at)
		f.now = at.Add(time.Minute)
		got, err = f.s.Run(ctx, d.ID)
		if err != nil || got.LastState != StateOK || got.LastTransferOK == nil || !*got.LastTransferOK || got.LastVerifyOK == nil || !*got.LastVerifyOK || got.LastGoodAt == nil || got.Problem(f.now) != "" {
			t.Fatalf("run %d: %+v %v", i, got, err)
		}
	}
	files, _ := backup.List(dir)
	if len(files) != 2 {
		t.Fatalf("kept %d, want 2", len(files))
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Fatalf("stray files left: %v", entries)
	}
	// An unrelated file in the destination is never touched.
	os.WriteFile(filepath.Join(dir, "family-photos.zip"), []byte("x"), 0o600)
	f.s.Run(ctx, d.ID)
	if _, err := os.Stat(filepath.Join(dir, "family-photos.zip")); err != nil {
		t.Fatal("an unrelated file was removed")
	}
}

func TestMissingDriveIsUnavailableAndNotCreated(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	f.backup(t, f.now)
	gone := filepath.Join(t.TempDir(), "usb-not-plugged-in")
	d, _ := f.s.Create(ctx, "acc", Input{Name: "USB", Path: gone, Enabled: true})
	got, err := f.s.Run(ctx, d.ID)
	if err != nil || got.LastState != StateUnavailable || got.LastTransferOK != nil {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := os.Stat(gone); err == nil {
		t.Fatal("the missing folder was created")
	}
	if !strings.Contains(got.Problem(f.now), "connected") {
		t.Fatalf("problem: %q", got.Problem(f.now))
	}
}

func TestACopyThatCannotBeOpenedIsNotAGoodBackup(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	f.backup(t, f.now)
	// Seal the destination's copy under another key by changing the service
	// key after the local backup was made.
	other, _ := crypto.NewKey()
	f.s.Key = other
	d, _ := f.s.Create(ctx, "acc", Input{Name: "NAS", Path: t.TempDir(), Enabled: true})
	got, err := f.s.Run(ctx, d.ID)
	if err != nil || got.LastState != StateVerifyFailed || got.LastTransferOK == nil || !*got.LastTransferOK || got.LastVerifyOK == nil || *got.LastVerifyOK || got.LastGoodAt != nil {
		t.Fatalf("%+v %v", got, err)
	}
	if left, _ := backup.List(got.Path); len(left) != 0 {
		t.Fatal("the unusable copy was kept")
	}
}

func TestRunDueHonoursTheSchedule(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	f.backup(t, f.now)
	d, _ := f.s.Create(ctx, "acc", Input{Name: "NAS", Path: t.TempDir(), EveryHours: 6, Enabled: true})
	off, _ := f.s.Create(ctx, "acc", Input{Name: "Off", Path: t.TempDir(), Enabled: false})
	if err := f.s.RunDue(ctx); err != nil {
		t.Fatal(err)
	}
	a, _ := f.s.get(ctx, d.ID)
	first := *a.LastAttemptAt
	f.now = f.now.Add(5 * time.Hour)
	f.s.RunDue(ctx)
	if b, _ := f.s.get(ctx, d.ID); !b.LastAttemptAt.Equal(first) {
		t.Fatal("ran before its turn")
	}
	f.now = f.now.Add(2 * time.Hour)
	f.s.RunDue(ctx)
	if b, _ := f.s.get(ctx, d.ID); b.LastAttemptAt.Equal(first) {
		t.Fatal("did not run when due")
	}
	if o, _ := f.s.get(ctx, off.ID); o.LastAttemptAt != nil {
		t.Fatal("a turned-off destination ran")
	}
}

func TestDeleteForgetsButNeverRemovesCopies(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	f.backup(t, f.now)
	dir := t.TempDir()
	d, _ := f.s.Create(ctx, "acc", Input{Name: "NAS", Path: dir, Enabled: true})
	f.s.Run(ctx, d.ID)
	if err := f.s.Delete(ctx, d.ID); err != nil {
		t.Fatal(err)
	}
	if files, _ := backup.List(dir); len(files) != 1 {
		t.Fatal("deleting the destination removed its backups")
	}
	if err := f.s.Delete(ctx, d.ID); err != ErrNotFound {
		t.Fatalf("second delete: %v", err)
	}
}
