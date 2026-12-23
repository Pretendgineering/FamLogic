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
	"github.com/pretendgineering/famlogic/server/internal/testdb"
	"github.com/pretendgineering/famlogic/server/internal/wakeclock"
)

func TestWakeClockAPI(t *testing.T) {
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
	wk := &wakeclock.Service{DB: db, Allow: allow, Clock: now}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, WakeClock: wk})
	_, _ = svc.Login(ctx, "Jules", pw, "phone", "web")
	rt1, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	ct, _ := svc.Login(ctx, "Casey", pw, "phone", "web")
	g := "/v1/groups/" + cedar.GroupID + "/wake-schedules"
	read := func(b []byte, v any) { _ = json.Unmarshal(b, v) }
	day := map[string]any{"nearly": 390, "wake": 420, "bedtime": 1200}
	days := map[string]any{"0": day, "1": day, "2": day, "3": day, "4": day, "5": day, "6": day}
	req := map[string]any{"subjectId": mem["Casey"], "label": "Casey", "icon": "star", "color": "#3366aa", "homeZone": "UTC", "days": days}
	if rec := do(h, "GET", g, "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	if rec := do(h, "POST", g, ct.Token, req); rec.Code != 403 {
		t.Fatalf("a child set a clock: %d", rec.Code)
	}
	var made WakeSchedule
	rec := do(h, "POST", g, rt1.Token, req)
	read(rec.Body.Bytes(), &made)
	if rec.Code != 201 || len(made.Days) != 7 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var st WakeState
	rec = do(h, "GET", g+"/"+made.Id+"/now", ct.Token, nil)
	read(rec.Body.Bytes(), &st)
	if rec.Code != 200 || st.Symbol == "" || st.Words == "" {
		t.Fatalf("a child reads their own clock with a symbol: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "PUT", g+"/"+made.Id+"/exceptions/2099-01-01", ct.Token, day); rec.Code != 403 {
		t.Fatalf("a child overrode a day: %d", rec.Code)
	}
	if rec := do(h, "PUT", g+"/"+made.Id+"/exceptions/2099-01-01", rt1.Token, day); rec.Code != 200 {
		t.Fatalf("override: %d %s", rec.Code, rec.Body.String())
	}
	bad := map[string]any{"nearly": 500, "wake": 400, "bedtime": 1200}
	if rec := do(h, "PUT", g+"/"+made.Id+"/exceptions/2099-01-02", rt1.Token, bad); rec.Code != 400 {
		t.Fatalf("times out of order: %d", rec.Code)
	}
}
