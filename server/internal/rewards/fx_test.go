package rewards

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

type fx struct {
	s                   *Service
	db                  *sql.DB
	now                 *time.Time
	jules, robin, casey records.Actor
	julesMem, robinMem  string
	caseyMem            string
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
	now := time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	for _, id := range []string{"acc_jules", "acc_robin", "acc_casey"} {
		if _, err := db.Exec(`INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES (?, ?, ?, 'x', ?)`, id, id, id, now.Format(time.RFC3339Nano)); err != nil {
			t.Fatal(err)
		}
	}
	cat, _ := policy.Load()
	f := &fx{now: &now, db: db}
	g := groups.NewService(db, clock)
	p := policy.NewService(db, cat, clock)
	ctx := context.Background()
	cedar, err := g.Create(ctx, "acc_jules", "Cedar", "Jules")
	if err != nil {
		t.Fatal(err)
	}
	f.group, f.julesMem = cedar.GroupID, cedar.MembershipID
	for _, who := range []struct{ acc, name, preset string }{{"acc_robin", "Robin", "adult"}, {"acc_casey", "Casey", "younger_child"}} {
		inv, _ := g.Invite(ctx, "acc_jules", f.group)
		m, err := g.Accept(ctx, who.acc, inv.Token, who.name)
		if err != nil {
			t.Fatal(err)
		}
		if who.acc == "acc_robin" {
			f.robinMem = m.MembershipID
		} else {
			f.caseyMem = m.MembershipID
		}
		if err := p.SetPreset(ctx, "acc_jules", f.group, m.MembershipID, who.preset); err != nil {
			t.Fatal(err)
		}
	}
	f.jules, f.robin, f.casey = records.Actor{AccountID: "acc_jules", GroupID: f.group}, records.Actor{AccountID: "acc_robin", GroupID: f.group}, records.Actor{AccountID: "acc_casey", GroupID: f.group}
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := p.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	f.s = &Service{DB: db, Allow: allow, Now: clock}
	return f, ctx
}

// earn gives a member stars through the same door chores use.
func (f *fx) earn(t *testing.T, member, key string, n int) {
	t.Helper()
	tx, err := f.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.Earn(context.Background(), tx, f.group, member, key, n, KindEarn, "chore"); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func (f *fx) balance(t *testing.T, a records.Actor, member string) int {
	t.Helper()
	_, b, err := f.s.Balance(context.Background(), a, member)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
