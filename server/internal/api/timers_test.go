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
	"github.com/pretendgineering/famlogic/server/internal/timers"
)

func TestTimersAPI(t *testing.T) {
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
	tm := &timers.Service{DB: db, Allow: allow, Now: now}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Timers: tm})
	_, _ = svc.Login(ctx, "Jules", pw, "phone", "web")
	rt1, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	ct, _ := svc.Login(ctx, "Casey", pw, "phone", "web")
	g := "/v1/groups/" + cedar.GroupID + "/timers"
	read := func(b []byte, v any) { _ = json.Unmarshal(b, v) }
	if rec := do(h, "GET", g, "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	var tm1 Timer
	rec := do(h, "POST", g, ct.Token, map[string]any{"name": "Teeth", "kind": "timer", "durationSecs": 120, "sourceRef": "bedtime"})
	read(rec.Body.Bytes(), &tm1)
	if rec.Code != 201 || tm1.State != "idle" || tm1.RemainingSecs != 120 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", g, ct.Token, map[string]any{"name": "Kitchen", "kind": "timer", "durationSecs": 60, "shared": true}); rec.Code != 403 {
		t.Fatalf("a child made a group timer: %d", rec.Code)
	}
	if rec := do(h, "POST", g, ct.Token, map[string]any{"name": "", "kind": "timer", "durationSecs": 60}); rec.Code != 400 {
		t.Fatalf("nameless: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/"+tm1.Id, rt1.Token, nil); rec.Code != 404 {
		t.Fatalf("a private timer was readable: %d", rec.Code)
	}
	rec = do(h, "POST", g+"/"+tm1.Id+"/actions/start", ct.Token, nil)
	read(rec.Body.Bytes(), &tm1)
	if rec.Code != 200 || tm1.State != "running" || tm1.EndsAt == nil {
		t.Fatalf("start: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", g+"/"+tm1.Id+"/actions/explode", ct.Token, nil); rec.Code != 400 {
		t.Fatalf("a made-up action: %d", rec.Code)
	}
	if rec := do(h, "PUT", g+"/"+tm1.Id+"/shares/"+mem["Robin"], ct.Token, map[string]any{"level": "view"}); rec.Code != 204 {
		t.Fatalf("share: %d", rec.Code)
	}
	var seen Timer
	rec = do(h, "GET", g+"/"+tm1.Id, rt1.Token, nil)
	read(rec.Body.Bytes(), &seen)
	if rec.Code != 200 || seen.SourceRef != nil || len(seen.Can) != 1 {
		t.Fatalf("a viewer saw too much: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", g+"/"+tm1.Id+"/actions/pause", rt1.Token, nil); rec.Code != 403 {
		t.Fatalf("a viewer paused it: %d", rec.Code)
	}
	var sw Timer
	read(do(h, "POST", g, ct.Token, map[string]any{"name": "Lap", "kind": "stopwatch"}).Body.Bytes(), &sw)
	do(h, "POST", g+"/"+sw.Id+"/actions/start", ct.Token, nil)
	if rec := do(h, "POST", g+"/"+sw.Id+"/laps", ct.Token, nil); rec.Code != 200 {
		t.Fatalf("lap: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", g+"/"+sw.Id+"/results", ct.Token, map[string]any{"note": "first"}); rec.Code != 201 {
		t.Fatalf("save: %d %s", rec.Code, rec.Body.String())
	}
	var rl TimerResultList
	read(do(h, "GET", g+"/"+sw.Id+"/results", ct.Token, nil).Body.Bytes(), &rl)
	if len(rl.Results) != 1 {
		t.Fatalf("results %+v", rl)
	}
	var pl TimerPresetList
	do(h, "POST", g+"/presets", ct.Token, map[string]any{"name": "Pasta", "durationSecs": 600})
	read(do(h, "GET", g+"/presets", ct.Token, nil).Body.Bytes(), &pl)
	if len(pl.Presets) != 1 {
		t.Fatalf("presets %+v", pl)
	}
	if rec := do(h, "DELETE", g+"/presets/"+pl.Presets[0].Id, ct.Token, nil); rec.Code != 204 {
		t.Fatalf("delete preset: %d", rec.Code)
	}
}
