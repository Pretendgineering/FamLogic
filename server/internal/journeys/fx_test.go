package journeys

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/places"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

type told struct{ account, ref string }

type fx struct {
	c                  *Service
	pl                 *places.Service
	db                 *sql.DB
	now                *time.Time
	robin, jules, pat  records.Actor
	robinMem, julesMem string
	patMem             string
	sent               []told
	group              string
}

func (f *fx) Notify(_ context.Context, n notify.Notice) (notify.Outcome, int, error) {
	f.sent = append(f.sent, told{n.AccountID, n.RecordRef})
	return notify.Alert, 1, nil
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
	master, _ := crypto.NewKey()
	if _, err := crypto.NewKeyring(context.Background(), db, master, nil, clock); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"acc_jules", "acc_robin", "acc_pat"} {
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
	inv, _ := g.Invite(ctx, "acc_jules", cedar.GroupID)
	m, err := g.Accept(ctx, "acc_robin", inv.Token, "Robin")
	if err != nil {
		t.Fatal(err)
	}
	inv2, _ := g.Invite(ctx, "acc_jules", cedar.GroupID)
	pm, err := g.Accept(ctx, "acc_pat", inv2.Token, "Pat")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.SetPreset(ctx, "acc_jules", cedar.GroupID, m.MembershipID, "adult"); err != nil {
		t.Fatal(err)
	}
	if err := p.SetPreset(ctx, "acc_jules", cedar.GroupID, pm.MembershipID, "adult"); err != nil {
		t.Fatal(err)
	}
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := p.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	f := &fx{now: &now, db: db, group: cedar.GroupID, robinMem: m.MembershipID, julesMem: cedar.MembershipID, patMem: pm.MembershipID,
		pat:   records.Actor{AccountID: "acc_pat", GroupID: cedar.GroupID},
		robin: records.Actor{AccountID: "acc_robin", GroupID: cedar.GroupID}, jules: records.Actor{AccountID: "acc_jules", GroupID: cedar.GroupID}}
	f.pl = &places.Service{DB: db, Allow: allow, Clock: clock}
	f.c = &Service{DB: db, Allow: allow, Places: f.pl, Notify: f, Clock: clock}
	return f, ctx
}
