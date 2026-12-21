package notify

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/store"
)

type fx struct {
	s     *Service
	g     *groups.Service
	p     *policy.Service
	now   *time.Time
	group string
	robin string // membership id
}

func newFx(t *testing.T) (*fx, context.Context) {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "n.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	for _, id := range []string{"acc_jules", "acc_robin"} {
		if _, err := db.Exec(`INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES (?, ?, ?, 'x', ?)`, id, id, id, now.Format(time.RFC3339Nano)); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []struct{ id, acc string }{{"dev_phone", "acc_robin"}, {"dev_tablet", "acc_robin"}} {
		if _, err := db.Exec(`INSERT INTO devices (id, account_id, name, kind, created_at) VALUES (?, ?, ?, 'web', ?)`, d.id, d.acc, d.id, now.Format(time.RFC3339Nano)); err != nil {
			t.Fatal(err)
		}
	}
	cat, _ := policy.Load()
	f := &fx{now: &now, g: groups.NewService(db, clock), p: policy.NewService(db, cat, clock)}
	ctx := context.Background()
	cedar, err := f.g.Create(ctx, "acc_jules", "Cedar", "Jules")
	if err != nil {
		t.Fatal(err)
	}
	f.group = cedar.GroupID
	inv, _ := f.g.Invite(ctx, "acc_jules", f.group)
	m, err := f.g.Accept(ctx, "acc_robin", inv.Token, "Robin")
	if err != nil {
		t.Fatal(err)
	}
	f.robin = m.MembershipID
	if err := f.p.SetPreset(ctx, "acc_jules", f.group, m.MembershipID, "adult"); err != nil {
		t.Fatal(err)
	}
	f.s = &Service{DB: db, Now: clock, Allow: func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := f.p.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}}
	return f, ctx
}

func notice(f *fx) Notice {
	return Notice{GroupID: f.group, AccountID: "acc_robin", Category: "chores", RecordRef: "rec_1", Priority: Normal}
}

func TestOneRowPerDeviceAndConfirmOnce(t *testing.T) {
	f, ctx := newFx(t)
	n, err := f.s.Enqueue(ctx, notice(f))
	if err != nil || n != 2 {
		t.Fatalf("enqueue: %d %v", n, err)
	}
	items, err := f.s.Next(ctx, "dev_phone", 10)
	if err != nil || len(items) != 1 || items[0].RecordRef != "rec_1" || items[0].GroupID != f.group {
		t.Fatalf("next: %+v %v", items, err)
	}
	if c, _ := f.s.Confirm(ctx, "dev_phone", []string{items[0].ID}); c != 1 {
		t.Fatalf("confirm: %d", c)
	}
	if c, _ := f.s.Confirm(ctx, "dev_phone", []string{items[0].ID}); c != 0 {
		t.Fatal("a row settles once")
	}
	if again, _ := f.s.Next(ctx, "dev_phone", 10); len(again) != 0 {
		t.Fatalf("delivered rows do not come back: %+v", again)
	}
	// The tablet still has its own row, and cannot confirm the phone's.
	tab, _ := f.s.Next(ctx, "dev_tablet", 10)
	if len(tab) != 1 {
		t.Fatalf("tablet: %+v", tab)
	}
	if c, _ := f.s.Confirm(ctx, "dev_phone", []string{tab[0].ID}); c != 0 {
		t.Fatal("a device cannot confirm another device's row")
	}
}

func TestRevokedDeviceReceivesNothing(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.s.Enqueue(ctx, notice(f)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.DB.Exec(`UPDATE devices SET revoked_at = ? WHERE id = 'dev_phone'`, stamp(*f.now)); err != nil {
		t.Fatal(err)
	}
	if items, _ := f.s.Next(ctx, "dev_phone", 10); len(items) != 0 {
		t.Fatalf("revoked device got %+v", items)
	}
	// Queued after revocation: no row for it at all.
	n, _ := f.s.Enqueue(ctx, notice(f))
	if n != 1 {
		t.Fatalf("only the live device gets a row: %d", n)
	}
	var state string
	f.s.DB.QueryRow(`SELECT state FROM outbox WHERE device_id = 'dev_phone' ORDER BY created_at LIMIT 1`).Scan(&state)
	if state != "suppressed" {
		t.Fatalf("revoked device's row: %s", state)
	}
}

func TestRecheckAtSendTime(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.s.Enqueue(ctx, notice(f)); err != nil {
		t.Fatal(err)
	}
	// Suspended after queueing: nothing is delivered.
	if _, err := f.s.DB.Exec(`UPDATE memberships SET suspended_at = ? WHERE id = ?`, stamp(*f.now), f.robin); err != nil {
		t.Fatal(err)
	}
	if items, _ := f.s.Next(ctx, "dev_phone", 10); len(items) != 0 {
		t.Fatalf("suspended member got %+v", items)
	}
	// Removed member is not even queued for.
	if _, err := f.s.DB.Exec(`UPDATE memberships SET suspended_at = NULL, removed_at = ? WHERE id = ?`, stamp(*f.now), f.robin); err != nil {
		t.Fatal(err)
	}
	if n, _ := f.s.Enqueue(ctx, notice(f)); n != 0 {
		t.Fatalf("removed member queued: %d", n)
	}
}

func TestPermissionTakenAwayAfterQueueing(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.s.Enqueue(ctx, notice(f)); err != nil {
		t.Fatal(err)
	}
	f.s.Allow = func(context.Context, string, string, string, string) (bool, error) { return false, nil }
	if items, _ := f.s.Next(ctx, "dev_tablet", 10); len(items) != 0 {
		t.Fatalf("no longer allowed: %+v", items)
	}
	var reason string
	f.s.DB.QueryRow(`SELECT reason FROM outbox WHERE device_id = 'dev_tablet'`).Scan(&reason)
	if reason == "" {
		t.Fatal("the reason is kept")
	}
}

func TestExpiryAndBadInput(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.s.Enqueue(ctx, notice(f)); err != nil {
		t.Fatal(err)
	}
	*f.now = f.now.Add(49 * time.Hour)
	if items, _ := f.s.Next(ctx, "dev_phone", 10); len(items) != 0 {
		t.Fatalf("expired: %+v", items)
	}
	bad := notice(f)
	bad.Priority = "shout"
	if _, err := f.s.Enqueue(ctx, bad); err != ErrBadInput {
		t.Fatalf("bad priority: %v", err)
	}
	if _, err := f.s.Enqueue(ctx, Notice{}); err != ErrBadInput {
		t.Fatalf("empty: %v", err)
	}
}
