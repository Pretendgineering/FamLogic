package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/progress"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func TestProgressTrackerAPI(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	jules, _ := svc.CreateAccount(ctx, "Jules", pw)
	robin, _ := svc.CreateAccount(ctx, "Robin", pw)
	casey, _ := svc.CreateAccount(ctx, "Casey", pw)
	gs := groups.NewService(db, time.Now)
	cedar, _ := gs.Create(ctx, jules.ID, "Cedar", "Jules")
	cat, _ := policy.Load()
	ps := policy.NewService(db, cat, time.Now)
	mem := map[string]string{"Jules": cedar.MembershipID}
	for _, who := range []struct{ id, name, preset string }{{robin.ID, "Robin", "adult"}, {casey.ID, "Casey", "younger_child"}} {
		inv, _ := gs.Invite(ctx, jules.ID, cedar.GroupID)
		m, err := gs.Accept(ctx, who.id, inv.Token, who.name)
		if err != nil {
			t.Fatal(err)
		}
		mem[who.name] = m.MembershipID
		if err := ps.SetPreset(ctx, jules.ID, cedar.GroupID, m.MembershipID, who.preset); err != nil {
			t.Fatal(err)
		}
	}
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := ps.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	clock := time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC)
	now := func() time.Time { return clock }
	pr := &progress.Service{DB: db, Allow: allow, Clock: now}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Progress: pr})
	_, _ = svc.Login(ctx, "Jules", pw, "phone", "web")
	rt1, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	ct, _ := svc.Login(ctx, "Casey", pw, "phone", "web")
	g := "/v1/groups/" + cedar.GroupID + "/progress"
	read := func(b []byte, v any) { _ = json.Unmarshal(b, v) }
	if rec := do(h, "GET", g, "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	var tr Tracker
	rec := do(h, "POST", g, ct.Token, map[string]any{"name": "Reading", "unit": "min", "kind": "count", "target": 100})
	read(rec.Body.Bytes(), &tr)
	if rec.Code != 201 || tr.Audience != "private" {
		t.Fatalf("a child makes a private tracker: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", g, ct.Token, map[string]any{"name": "Family", "kind": "count", "shared": true}); rec.Code != 403 {
		t.Fatalf("a child made a group tracker: %d", rec.Code)
	}
	if rec := do(h, "GET", g, rt1.Token, nil); rec.Code != 200 || !json.Valid(rec.Body.Bytes()) {
		t.Fatalf("list: %d", rec.Code)
	} else {
		var l TrackerList
		read(rec.Body.Bytes(), &l)
		if len(l.Trackers) != 0 {
			t.Fatalf("an adult must not see a child's private tracker: %s", rec.Body.String())
		}
	}
	if rec := do(h, "POST", g+"/"+tr.Id+"/entries", rt1.Token, map[string]any{"value": 5}); rec.Code != 404 {
		t.Fatalf("an adult adding to a child's private tracker: %d", rec.Code)
	}
	rec = do(h, "POST", g+"/"+tr.Id+"/entries", ct.Token, map[string]any{"value": 40, "note": "chapter 2"})
	read(rec.Body.Bytes(), &tr)
	if rec.Code != 200 || tr.Current != 40 || tr.Fraction == nil || *tr.Fraction != 0.4 || tr.Streak != 1 {
		t.Fatalf("an entry: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", g+"/"+tr.Id+"/entries", ct.Token, map[string]any{"value": 1, "day": "2099-01-01"}); rec.Code != 400 {
		t.Fatalf("a day in the future: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/"+tr.Id+"/entries/"+tr.Entries[0].Id, ct.Token, nil); rec.Code != 200 {
		t.Fatalf("remove an entry: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/"+tr.Id, ct.Token, nil); rec.Code != 204 {
		t.Fatalf("archive: %d", rec.Code)
	}
}
