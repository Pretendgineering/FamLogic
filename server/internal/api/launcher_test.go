package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/launcher"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func TestLauncherAPI(t *testing.T) {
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
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Launcher: &launcher.Service{DB: db, Allow: allow}})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	ct, _ := svc.Login(ctx, "Casey", pw, "phone", "web")
	g := "/v1/groups/" + cedar.GroupID + "/launcher"
	read := func(b []byte, v any) { _ = json.Unmarshal(b, v) }
	if rec := do(h, "GET", g+"/devices", "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	dev := map[string]any{"name": "Casey tablet", "subjectId": mem["Casey"], "mode": "standard", "managed": true, "zone": "UTC", "level": "launch"}
	if rec := do(h, "POST", g+"/devices", ct.Token, dev); rec.Code != 403 {
		t.Fatalf("a child registered a device: %d", rec.Code)
	}
	var made LauncherDevice
	rec := do(h, "POST", g+"/devices", rt.Token, dev)
	read(rec.Body.Bytes(), &made)
	if rec.Code != 201 || !made.Managed || made.Level != "launch" {
		t.Fatalf("register: %d %s", rec.Code, rec.Body.String())
	}
	policy := map[string]any{"version": 0, "policy": map[string]any{
		"default": "allowed", "apps": []any{
			map[string]any{"app": "games", "access": "allowed", "conditions": map[string]any{"mode": "all", "items": []any{map[string]any{"kind": "wake", "state": "up"}}}},
			map[string]any{"app": "video", "access": "approval"},
		},
		"bedtime": map[string]any{"enabled": false, "start": 1230, "end": 420, "windDownMinutes": 0},
		"school":  map[string]any{"enabled": false, "days": []int{0, 1, 2, 3, 4}, "start": 510, "end": 900},
	}}
	pp := g + "/devices/" + made.Id + "/policy"
	if rec := do(h, "PUT", pp, ct.Token, policy); rec.Code != 403 {
		t.Fatalf("a child set their own rules: %d", rec.Code)
	}
	var pv LauncherPolicyView
	rec = do(h, "PUT", pp, rt.Token, policy)
	read(rec.Body.Bytes(), &pv)
	if rec.Code != 200 || pv.Version != 1 || len(pv.Policy.Apps) != 2 {
		t.Fatalf("save rules: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "PUT", pp, rt.Token, policy); rec.Code != 409 {
		t.Fatalf("stale rules: %d", rec.Code)
	}
	var ev LauncherEvaluation
	rec = do(h, "POST", g+"/devices/"+made.Id+"/evaluate", ct.Token, map[string]any{"apps": []string{"games", "video", "org.famlogic.v1.app.dev"}, "usage": map[string]int{"video": 5}})
	read(rec.Body.Bytes(), &ev)
	if rec.Code != 200 || len(ev.Decisions) != 3 || ev.Decisions[0].Allowed || ev.Decisions[1].Allowed || !ev.Decisions[2].Allowed || ev.Level != "launch" {
		t.Fatalf("evaluate: %d %s", rec.Code, rec.Body.String())
	}
	if ev.Decisions[0].Reasons == nil || (*ev.Decisions[0].Reasons)[0].Code != "condition" {
		t.Fatalf("games say why: %+v", ev.Decisions[0])
	}
	// A device that is not in car mode has no car profile.
	if rec := do(h, "GET", g+"/devices/"+made.Id+"/car", rt.Token, nil); rec.Code != 400 {
		t.Fatalf("car profile on a phone: %d", rec.Code)
	}
	carDev := map[string]any{"name": "Cedar car", "mode": "car", "managed": false, "zone": "UTC", "level": "launch"}
	var car LauncherDevice
	rec = do(h, "POST", g+"/devices", rt.Token, carDev)
	read(rec.Body.Bytes(), &car)
	if rec.Code != 201 {
		t.Fatalf("register car: %d %s", rec.Code, rec.Body.String())
	}
	cp := g + "/devices/" + car.Id + "/car"
	var prof LauncherCarProfile
	rec = do(h, "GET", cp, rt.Token, nil)
	read(rec.Body.Bytes(), &prof)
	if rec.Code != 200 || len(prof.Drivers) != 0 || len(prof.OpenWhileDriving) != 4 {
		t.Fatalf("strict defaults: %d %s", rec.Code, rec.Body.String())
	}
	save := map[string]any{"vehicleId": "", "drivers": []string{mem["Robin"]}, "openWhileDriving": []string{"navigation"}}
	if rec := do(h, "PUT", cp, ct.Token, save); rec.Code != 403 {
		t.Fatalf("a child set the car profile: %d", rec.Code)
	}
	rec = do(h, "PUT", cp, rt.Token, save)
	read(rec.Body.Bytes(), &prof)
	if rec.Code != 200 || len(prof.Drivers) != 1 || len(prof.OpenWhileDriving) != 3 {
		t.Fatalf("save car profile (calls and safety stay open): %d %s", rec.Code, rec.Body.String())
	}
	save["openWhileDriving"] = []string{"navigation", "maintenance"}
	if rec := do(h, "PUT", cp, rt.Token, save); rec.Code != 400 {
		t.Fatalf("a parked-only screen opened while driving: %d", rec.Code)
	}
	var q LauncherRequest
	rec = do(h, "POST", g+"/devices/"+made.Id+"/requests", ct.Token, map[string]any{"kind": "app", "app": "video", "label": "Video"})
	read(rec.Body.Bytes(), &q)
	if rec.Code != 201 {
		t.Fatalf("ask: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", g+"/requests/"+q.Id+"/answer", ct.Token, map[string]any{"approve": true}); rec.Code != 403 {
		t.Fatalf("a child answered: %d", rec.Code)
	}
	var open LauncherRequestList
	rec = do(h, "GET", g+"/requests?open=true", jt.Token, nil)
	read(rec.Body.Bytes(), &open)
	if len(open.Requests) != 1 {
		t.Fatalf("guardian sees the request: %s", rec.Body.String())
	}
	if rec := do(h, "POST", g+"/requests/"+q.Id+"/answer", jt.Token, map[string]any{"approve": true}); rec.Code != 204 {
		t.Fatalf("answer: %d", rec.Code)
	}
	rec = do(h, "POST", g+"/devices/"+made.Id+"/evaluate", ct.Token, map[string]any{"apps": []string{"video"}})
	read(rec.Body.Bytes(), &ev)
	if !ev.Decisions[0].Allowed {
		t.Fatalf("video approved: %s", rec.Body.String())
	}
}
