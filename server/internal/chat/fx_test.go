package chat

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

type told struct{ account, ref string }

// fx is the Cedar test group: Jules (adult, Group Admin, a guardian), Pat (adult), Sam (teenager) and
// Robin (a younger child who may only message approved contacts).
type fx struct {
	c                          *Service
	db                         *sql.DB
	now                        *time.Time
	jules, pat, sam, robin     records.Actor
	julesM, patM, samM, robinM string
	sent                       []told
	group                      string
	pol                        *policy.Service
}

func (f *fx) Notify(_ context.Context, n notify.Notice) (notify.Outcome, int, error) {
	f.sent = append(f.sent, told{n.AccountID, n.RecordRef})
	return notify.Alert, 1, nil
}

func (f *fx) tick(d time.Duration) { *f.now = f.now.Add(d) }

func newFx(t *testing.T) (*fx, context.Context) {
	t.Helper()
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "f.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	now := time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	master, _ := crypto.NewKey()
	kr, err := crypto.NewKeyring(context.Background(), db, master, nil, clock)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"acc_jules", "acc_pat", "acc_sam", "acc_robin"} {
		if _, err := db.Exec(`INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES (?, ?, ?, 'x', ?)`, id, id, id, now.Format(time.RFC3339Nano)); err != nil {
			t.Fatal(err)
		}
	}
	cat, _ := policy.Load()
	g, p := groups.NewService(db, clock), policy.NewService(db, cat, clock)
	ctx := context.Background()
	cedar, err := g.Create(ctx, "acc_jules", "Cedar", "Jules")
	if err != nil {
		t.Fatal(err)
	}
	join := func(acc, name, preset string) string {
		inv, _ := g.Invite(ctx, "acc_jules", cedar.GroupID)
		m, err := g.Accept(ctx, acc, inv.Token, name)
		if err != nil {
			t.Fatal(err)
		}
		if err := p.SetPreset(ctx, "acc_jules", cedar.GroupID, m.MembershipID, preset); err != nil {
			t.Fatal(err)
		}
		return m.MembershipID
	}
	patM, samM, robinM := join("acc_pat", "Pat", "adult"), join("acc_sam", "Sam", "teenager"), join("acc_robin", "Robin", "younger_child")
	// The tests here set supervision by hand, so Robin starts opted out of the default; the default has its own tests.
	if err := p.SetOverride(ctx, "acc_jules", cedar.GroupID, robinM, "chat", "supervised", "deny"); err != nil {
		t.Fatal(err)
	}
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := p.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	act := func(acc string) records.Actor { return records.Actor{AccountID: acc, GroupID: cedar.GroupID} }
	f := &fx{pol: p, now: &now, db: db, group: cedar.GroupID, julesM: cedar.MembershipID, patM: patM, samM: samM, robinM: robinM,
		jules: act("acc_jules"), pat: act("acc_pat"), sam: act("acc_sam"), robin: act("acc_robin")}
	f.c = &Service{DB: db, Allow: allow, Seal: kr, Notify: f, Clock: clock}
	return f, ctx
}
