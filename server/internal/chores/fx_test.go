package chores

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

type fx struct {
	rs                  *records.Service
	t                   *tasks.Service
	c                   *Service
	eng                 *jobs.Engine
	db                  *sql.DB
	g                   *groups.Service
	p                   *policy.Service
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
		if who.acc == "acc_casey" {
			f.caseyMem = m.MembershipID
		}
		if err := f.p.SetPreset(ctx, "acc_jules", f.group, m.MembershipID, who.preset); err != nil {
			t.Fatal(err)
		}
	}
	f.jules, f.robin, f.casey = records.Actor{AccountID: "acc_jules", GroupID: f.group}, records.Actor{AccountID: "acc_robin", GroupID: f.group}, records.Actor{AccountID: "acc_casey", GroupID: f.group}
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := f.p.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	f.rs = &records.Service{DB: db, Seal: kr, Now: clock, Allow: allow}
	f.t = &tasks.Service{DB: db, Records: f.rs, Allow: allow, Now: clock}
	f.db = db
	f.eng = &jobs.Engine{DB: db, Now: clock}
	f.c = &Service{DB: db, Tasks: f.t, Jobs: f.eng, Allow: allow, Now: clock}
	f.c.Register()
	return f, ctx
}

var everyone = policy.Audience{Kind: policy.AudienceEveryone}
