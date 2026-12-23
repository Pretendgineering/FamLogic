package policy

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

type fx struct {
	p               *Service
	g               *groups.Service
	jules, robin    string
	group, robinMem string
	julesMem, lake  string
}

func newFx(t *testing.T) *fx {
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
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	for _, id := range []string{"acc_jules", "acc_robin"} {
		if _, err := db.Exec(`INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES (?, ?, ?, 'x', ?)`, id, id, id, now.Format(time.RFC3339Nano)); err != nil {
			t.Fatal(err)
		}
	}
	f := &fx{g: groups.NewService(db, func() time.Time { return now }), jules: "acc_jules", robin: "acc_robin"}
	f.p = NewService(db, mustLoad(t), func() time.Time { return now })
	ctx := context.Background()
	cedar, err := f.g.Create(ctx, f.jules, "Cedar", "Jules")
	if err != nil {
		t.Fatal(err)
	}
	f.group, f.julesMem = cedar.GroupID, cedar.MembershipID
	inv, _ := f.g.Invite(ctx, f.jules, f.group)
	r, err := f.g.Accept(ctx, f.robin, inv.Token, "Robin")
	if err != nil {
		t.Fatal(err)
	}
	f.robinMem = r.MembershipID
	lake, err := f.g.Create(ctx, f.robin, "Lake", "Robin")
	if err != nil {
		t.Fatal(err)
	}
	f.lake = lake.GroupID
	return f
}

func mustLoad(t *testing.T) *Catalog {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func (f *fx) can(t *testing.T, acc, group, area, action string) bool {
	t.Helper()
	d, err := f.p.Check(context.Background(), acc, group, area, action)
	if err != nil {
		t.Fatal(err)
	}
	return d.Allowed
}

func TestJoinersStartNarrowAndPresetChangesApply(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	if f.can(t, f.robin, f.group, "chores", "view") {
		t.Fatal("a new joiner starts on Friend, which sees only the calendar")
	}
	if !f.can(t, f.robin, f.group, "calendar", "view") {
		t.Fatal("Friend views the calendar")
	}
	if err := f.p.SetPreset(ctx, f.robin, f.group, f.robinMem, "adult"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a member choosing their own preset: %v", err)
	}
	if err := f.p.SetPreset(ctx, f.jules, f.group, f.robinMem, "younger_child"); err != nil {
		t.Fatal(err)
	}
	if !f.can(t, f.robin, f.group, "chores", "complete") {
		t.Fatal("Younger Child completes chores")
	}
	if err := f.p.SetPreset(ctx, f.jules, f.group, f.robinMem, "wizard"); !errors.Is(err, ErrUnknownPreset) {
		t.Fatalf("unknown preset: %v", err)
	}
}

func TestOverrideForOneMemberOnly(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	f.p.SetPreset(ctx, f.jules, f.group, f.robinMem, "younger_child")
	if f.can(t, f.robin, f.group, "board", "create_shared") {
		t.Fatal("Younger Child cannot post by default")
	}
	if err := f.p.SetOverride(ctx, f.jules, f.group, f.robinMem, "board", "create_shared", Allow); err != nil {
		t.Fatal(err)
	}
	if !f.can(t, f.robin, f.group, "board", "create_shared") {
		t.Fatal("override allows posting")
	}
	if f.can(t, f.robin, f.group, "board", "edit_shared") || f.can(t, f.robin, f.group, "calendar", "manage_area") {
		t.Fatal("the override must not widen anything else")
	}
	// A different group is unaffected: Robin founded Lake and is its admin there.
	if f.can(t, f.jules, f.lake, "calendar", "view") {
		t.Fatal("Jules is not a member of Lake")
	}
	if err := f.p.SetOverride(ctx, f.jules, f.group, f.robinMem, "board", "create_shared", Inherit); err != nil {
		t.Fatal(err)
	}
	if f.can(t, f.robin, f.group, "board", "create_shared") {
		t.Fatal("back to inheriting")
	}
}

func TestOverrideRules(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	if err := f.p.SetOverride(ctx, f.robin, f.group, f.robinMem, "board", "create_shared", Allow); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("self-granting: %v", err)
	}
	// Robin is admin of Lake only: that gives no authority in Cedar.
	if err := f.p.SetOverride(ctx, f.robin, f.group, f.julesMem, "board", "view", Deny); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("authority does not cross groups: %v", err)
	}
	if err := f.p.SetOverride(ctx, f.jules, f.group, f.robinMem, "steward", "delete_shared", Allow); !errors.Is(err, ErrUnknownGrant) {
		t.Fatalf("unknown grant: %v", err)
	}
	if err := f.p.SetOverride(ctx, f.jules, f.group, f.robinMem, "board", "view", "maybe"); !errors.Is(err, ErrBadState) {
		t.Fatalf("bad state: %v", err)
	}
	if err := f.p.SetOverride(ctx, f.jules, f.group, f.julesMem, "board", "view", Deny); err != nil {
		t.Fatal(err)
	}
	if !f.can(t, f.jules, f.group, "board", "view") {
		t.Fatal("a Deny never strips a Group Admin (03I)")
	}
	if err := f.p.SetOverride(ctx, f.jules, f.lake, f.robinMem, "board", "view", Deny); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("Jules in Lake: %v", err)
	}
}

func TestEffectivePreviewAndVisibility(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	f.p.SetPreset(ctx, f.jules, f.group, f.robinMem, "older_child")
	f.p.SetOverride(ctx, f.jules, f.group, f.robinMem, "calendar", "view", Deny)
	es, err := f.p.Effective(ctx, f.robin, f.group, f.robinMem)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range es {
		if e.Area == "calendar" && e.Action == "view" {
			found = true
			if e.Allowed || e.Source != SourceOverride {
				t.Fatalf("the preview must name the blocking rule: %+v", e)
			}
		}
	}
	if !found {
		t.Fatal("calendar/view missing from the preview")
	}
	if _, err := f.p.Effective(ctx, f.robin, f.group, f.julesMem); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a member previewing someone else: %v", err)
	}
	if _, err := f.p.Effective(ctx, f.jules, f.group, f.robinMem); err != nil {
		t.Fatalf("an admin previewing a member: %v", err)
	}
}

func TestSuspendedMemberHoldsNothing(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	f.p.SetPreset(ctx, f.jules, f.group, f.robinMem, "adult")
	if err := f.g.Suspend(ctx, f.jules, f.group, f.robinMem, "", nil, true); err != nil {
		t.Fatal(err)
	}
	if f.can(t, f.robin, f.group, "calendar", "view") {
		t.Fatal("suspended members hold nothing")
	}
	if !f.can(t, f.robin, f.lake, "calendar", "view") {
		t.Fatal("Lake is unaffected")
	}
}
