package records

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

type fx struct {
	s                   *Service
	g                   *groups.Service
	p                   *policy.Service
	now                 *time.Time
	jules, robin, casey Actor
	julesMem, robinMem  string
	group               string
}

func newFx(t *testing.T) (*fx, context.Context) {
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
	clock := func() time.Time { return now }
	master, _ := crypto.NewKey()
	kr, err := crypto.NewKeyring(context.Background(), db, master, nil, clock)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"acc_jules", "acc_robin", "acc_casey"} {
		if _, err := db.Exec(`INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES (?, ?, ?, 'x', ?)`, id, id, id, now.Format(time.RFC3339Nano)); err != nil {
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
	f.group, f.julesMem = cedar.GroupID, cedar.MembershipID
	for _, who := range []struct{ acc, name, preset string }{{"acc_robin", "Robin", "adult"}, {"acc_casey", "Casey", "younger_child"}} {
		inv, _ := f.g.Invite(ctx, "acc_jules", f.group)
		m, err := f.g.Accept(ctx, who.acc, inv.Token, who.name)
		if err != nil {
			t.Fatal(err)
		}
		if who.acc == "acc_robin" {
			f.robinMem = m.MembershipID
		}
		if err := f.p.SetPreset(ctx, "acc_jules", f.group, m.MembershipID, who.preset); err != nil {
			t.Fatal(err)
		}
	}
	f.jules, f.robin, f.casey = Actor{"acc_jules", f.group}, Actor{"acc_robin", f.group}, Actor{"acc_casey", f.group}
	f.s = &Service{DB: db, Seal: kr, Now: clock, Allow: func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := f.p.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}}
	return f, ctx
}

func everyone() policy.Audience { return policy.Audience{Kind: policy.AudienceEveryone} }

func TestCreateAndRead(t *testing.T) {
	f, ctx := newFx(t)
	res, err := f.s.Create(ctx, f.jules, CreateInput{Family: "chores", Class: ClassShared, Audience: everyone(), Payload: map[string]any{"title": "Trash"}, ChangeID: "c1"})
	if err != nil || res.Record.Revision != 1 || res.Record.OwnerID != f.julesMem {
		t.Fatalf("create: %+v %v", res, err)
	}
	got, err := f.s.Get(ctx, f.robin, res.Record.ID)
	if err != nil || got.Payload["title"] != "Trash" {
		t.Fatalf("a member in the audience reads it: %+v %v", got, err)
	}
	// Casey (Younger Child) cannot create shared chores.
	if _, err := f.s.Create(ctx, f.casey, CreateInput{Family: "chores", Class: ClassShared, Audience: everyone(), ChangeID: "c2"}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("Younger Child creating shared: %v", err)
	}
	// Empty selection needs a deliberate choice (AUD-02).
	var re *policy.ResolutionError
	if _, err := f.s.Create(ctx, f.jules, CreateInput{Family: "chores", Class: ClassShared, Audience: policy.Audience{Kind: policy.AudienceSelected}, ChangeID: "c3"}); !errors.As(err, &re) {
		t.Fatalf("empty audience: %v", err)
	}
}

func TestPrivateRecordsAreSealedAndOwnerOnly(t *testing.T) {
	f, ctx := newFx(t)
	res, err := f.s.Create(ctx, f.robin, CreateInput{Family: "calendar", Class: ClassPrivate, Payload: map[string]any{"title": "Surprise party plan"}, ChangeID: "p1"})
	if err != nil {
		t.Fatal(err)
	}
	var raw []byte
	if err := f.s.DB.QueryRow(`SELECT payload FROM records WHERE id = ?`, res.Record.ID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if contains(raw, "Surprise") {
		t.Fatal("a private payload must be sealed at rest")
	}
	if _, err := f.s.Get(ctx, f.jules, res.Record.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("even a Group Admin cannot read someone's private record: %v", err)
	}
	if got, err := f.s.Get(ctx, f.robin, res.Record.ID); err != nil || got.Payload["title"] != "Surprise party plan" {
		t.Fatalf("owner reads it: %+v %v", got, err)
	}
	// A shared-ordinary payload stays readable.
	sh, _ := f.s.Create(ctx, f.jules, CreateInput{Family: "chores", Class: ClassShared, Audience: everyone(), Payload: map[string]any{"title": "Dishes"}, ChangeID: "p2"})
	f.s.DB.QueryRow(`SELECT payload FROM records WHERE id = ?`, sh.Record.ID).Scan(&raw)
	if !contains(raw, "Dishes") {
		t.Fatal("shared-ordinary payloads stay readable")
	}
}

func contains(b []byte, s string) bool { return len(b) >= len(s) && indexOf(string(b), s) >= 0 }
func indexOf(h, n string) int {
	for i := 0; i+len(n) <= len(h); i++ {
		if h[i:i+len(n)] == n {
			return i
		}
	}
	return -1
}

// DATA-01.
func TestStaleSaveMergesCompatibleAndPreservesConflicts(t *testing.T) {
	f, ctx := newFx(t)
	res, _ := f.s.Create(ctx, f.jules, CreateInput{Family: "chores", Class: ClassShared, Audience: everyone(), Payload: map[string]any{"title": "Trash", "note": "", "points": 1.0}, ChangeID: "d1"})
	id := res.Record.ID
	// Jules sets the note; Robin, still on revision 1, changes points.
	if _, err := f.s.Update(ctx, f.jules, id, 1, map[string]any{"note": "Tuesday"}, "d2"); err != nil {
		t.Fatal(err)
	}
	// Robin needs edit_shared: grant it.
	f.p.SetOverride(ctx, "acc_jules", f.group, f.robinMem, "chores", "edit_shared", policy.Allow)
	r2, err := f.s.Update(ctx, f.robin, id, 1, map[string]any{"points": 5.0}, "d3")
	if err != nil || !r2.Merged || len(r2.Conflicts) != 0 || r2.Record.Payload["note"] != "Tuesday" || r2.Record.Payload["points"] != 5.0 {
		t.Fatalf("compatible edits merge: %+v %v", r2, err)
	}
	// Now both change the same field from the same base.
	cur := r2.Record.Revision
	if _, err := f.s.Update(ctx, f.jules, id, cur, map[string]any{"title": "Take out trash"}, "d4"); err != nil {
		t.Fatal(err)
	}
	r3, err := f.s.Update(ctx, f.robin, id, cur, map[string]any{"title": "Bins", "points": 9.0}, "d5")
	if err != nil || len(r3.Conflicts) != 1 || r3.Conflicts[0].Field != "title" {
		t.Fatalf("conflict preserved: %+v %v", r3, err)
	}
	if r3.Record.Payload["title"] != "Take out trash" || r3.Record.Payload["points"] != 9.0 {
		t.Fatalf("the newer title stays, the other field merges: %v", r3.Record.Payload)
	}
	open, err := f.s.Conflicts(ctx, f.jules, id)
	if err != nil || len(open) != 1 || open[0].Rejected != "Bins" || open[0].Kept != "Take out trash" {
		t.Fatalf("authorized review: %+v %v", open, err)
	}
	if _, err := f.s.Conflicts(ctx, f.casey, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a member who is not the owner or an admin cannot review: %v", err)
	}
	if err := f.s.ResolveConflict(ctx, f.jules, open[0].ID, true); err != nil {
		t.Fatal(err)
	}
	got, _ := f.s.Get(ctx, f.jules, id)
	if got.Payload["title"] != "Bins" {
		t.Fatalf("resolving with the preserved value: %v", got.Payload)
	}
	if left, _ := f.s.Conflicts(ctx, f.jules, id); len(left) != 0 {
		t.Fatal("conflict should be resolved")
	}
}

func TestForgedOwnershipIsRejected(t *testing.T) {
	f, ctx := newFx(t)
	res, _ := f.s.Create(ctx, f.jules, CreateInput{Family: "chores", Class: ClassShared, Audience: everyone(), Payload: map[string]any{"title": "x"}, ChangeID: "o1"})
	for _, k := range []string{"owner_id", "created_by", "class", "group_id", "revision"} {
		if _, err := f.s.Update(ctx, f.jules, res.Record.ID, 1, map[string]any{k: "m_robin"}, "o-"+k); !errors.Is(err, ErrReserved) {
			t.Errorf("%s: %v", k, err)
		}
	}
	if _, err := f.s.Create(ctx, f.jules, CreateInput{Family: "chores", Class: ClassShared, Audience: everyone(), Payload: map[string]any{"owner_id": "x"}, ChangeID: "o2"}); !errors.Is(err, ErrReserved) {
		t.Fatalf("create with a forged owner: %v", err)
	}
	got, _ := f.s.Get(ctx, f.jules, res.Record.ID)
	if got.OwnerID != f.julesMem || got.Revision != 1 {
		t.Fatalf("last valid state kept: %+v", got)
	}
}

// DATA-02: replay after an interruption makes one canonical change.
func TestReplayedChangeAppliesOnce(t *testing.T) {
	f, ctx := newFx(t)
	in := CreateInput{Family: "chores", Class: ClassShared, Audience: everyone(), Payload: map[string]any{"title": "Trash"}, ChangeID: "r1"}
	a, _ := f.s.Create(ctx, f.jules, in)
	b, err := f.s.Create(ctx, f.jules, in)
	if err != nil || !b.Replayed || b.Record.ID != a.Record.ID {
		t.Fatalf("replayed create: %+v %v", b, err)
	}
	u1, _ := f.s.Update(ctx, f.jules, a.Record.ID, 1, map[string]any{"title": "Dishes"}, "r2")
	u2, err := f.s.Update(ctx, f.jules, a.Record.ID, 1, map[string]any{"title": "Dishes"}, "r2")
	if err != nil || !u2.Replayed || u2.Record.Revision != u1.Record.Revision {
		t.Fatalf("replayed update: %+v %v", u2, err)
	}
	var n int
	f.s.DB.QueryRow(`SELECT COUNT(*) FROM records`).Scan(&n)
	var revs int
	f.s.DB.QueryRow(`SELECT COUNT(*) FROM record_revisions`).Scan(&revs)
	if n != 1 || revs != 2 {
		t.Fatalf("one record with two revisions, got %d and %d", n, revs)
	}
}

func TestRacingSavesTakeTurns(t *testing.T) {
	f, ctx := newFx(t)
	f.p.SetOverride(ctx, "acc_jules", f.group, f.robinMem, "chores", "edit_shared", policy.Allow)
	res, _ := f.s.Create(ctx, f.jules, CreateInput{Family: "chores", Class: ClassShared, Audience: everyone(), Payload: map[string]any{"a": 0.0, "b": 0.0}, ChangeID: "x0"})
	var wg sync.WaitGroup
	for i, who := range []Actor{f.jules, f.robin} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			key := []string{"a", "b"}[i]
			if _, err := f.s.Update(ctx, who, res.Record.ID, 1, map[string]any{key: 1.0}, "x-"+key); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	got, _ := f.s.Get(ctx, f.jules, res.Record.ID)
	if got.Payload["a"] != 1.0 || got.Payload["b"] != 1.0 || got.Revision != 3 {
		t.Fatalf("both edits survive: %+v", got)
	}
}

func TestOutsidersAndStaleBaseAreRefused(t *testing.T) {
	f, ctx := newFx(t)
	res, _ := f.s.Create(ctx, f.jules, CreateInput{Family: "chores", Class: ClassShared, Audience: policy.Audience{Kind: policy.AudienceSelected, IDs: []string{f.julesMem}}, Payload: map[string]any{"t": "x"}, ChangeID: "z1"})
	if _, err := f.s.Get(ctx, f.robin, res.Record.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("not in the audience: %v", err)
	}
	if _, err := f.s.Update(ctx, f.jules, res.Record.ID, 99, map[string]any{"t": "y"}, "z2"); !errors.Is(err, ErrBadInput) {
		t.Fatalf("a base revision from the future: %v", err)
	}
	other := Actor{"acc_jules", "grp_other"}
	if _, err := f.s.Get(ctx, other, res.Record.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another group: %v", err)
	}
}
