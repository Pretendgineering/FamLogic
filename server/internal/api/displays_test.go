package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/displays"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/store"
	"github.com/pretendgineering/famlogic/server/internal/tiles"
)

func TestDisplaysAPI(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "t.db"))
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
	for _, who := range []struct{ id, name, preset string }{{robin.ID, "Robin", "adult"}, {casey.ID, "Casey", "younger_child"}} {
		inv, _ := gs.Invite(ctx, jules.ID, cedar.GroupID)
		m, err := gs.Accept(ctx, who.id, inv.Token, who.name)
		if err != nil {
			t.Fatal(err)
		}
		if err := ps.SetPreset(ctx, jules.ID, cedar.GroupID, m.MembershipID, who.preset); err != nil {
			t.Fatal(err)
		}
	}
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := ps.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	tc, _ := tiles.Load()
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Displays: &displays.Service{DB: db, Allow: allow, Tiles: tc}})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	ct, _ := svc.Login(ctx, "Casey", pw, "phone", "web")
	g := "/v1/groups/" + cedar.GroupID
	read := func(b []byte, v any) { _ = json.Unmarshal(b, v) }
	req := map[string]any{
		"name": "Kitchen", "orientation": "landscape", "textScale": 120,
		"pages": []any{map[string]any{"id": "p1", "name": "Today", "columns": 4, "pageRows": 4, "items": []any{
			map[string]any{"id": "a", "tile": "clock", "w": 2, "h": 2, "col": 0, "row": 0},
			map[string]any{"id": "b", "tile": "feed", "w": 2, "h": 2, "col": 2, "row": 0},
		}}},
		"rotation": map[string]any{"enabled": false, "seconds": 0},
		"schedule": []any{},
		"dimming":  map[string]any{"dimAfterMinutes": 0, "nightStart": -1, "nightEnd": -1, "nightMode": "dim"},
		"timeline": map[string]any{"enabled": false, "edge": "bottom", "size": "medium", "ticks": false},
	}
	if rec := do(h, "GET", g+"/display-profiles", "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/display-profiles", ct.Token, req); rec.Code != 403 {
		t.Fatalf("a child made a profile: %d", rec.Code)
	}
	var made DisplayProfile
	rec := do(h, "POST", g+"/display-profiles", rt.Token, req)
	read(rec.Body.Bytes(), &made)
	if rec.Code != 201 || made.Version != 1 || len(made.Pages) != 1 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	req["textScale"] = 5
	if rec := do(h, "POST", g+"/display-profiles", rt.Token, req); rec.Code != 400 {
		t.Fatalf("bad text scale: %d", rec.Code)
	}
	req["textScale"] = 140
	req["version"] = 1
	if rec := do(h, "PUT", g+"/display-profiles/"+made.Id, rt.Token, req); rec.Code != 200 {
		t.Fatalf("update: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "PUT", g+"/display-profiles/"+made.Id, rt.Token, req); rec.Code != 409 {
		t.Fatalf("stale: %d", rec.Code)
	}
	var cp DisplayProfile
	rec = do(h, "POST", g+"/display-profiles/"+made.Id+"/duplicate", rt.Token, map[string]any{"name": "Weekend"})
	read(rec.Body.Bytes(), &cp)
	if rec.Code != 201 || cp.Id == made.Id || cp.TextScale != 140 {
		t.Fatalf("duplicate: %d %s", rec.Code, rec.Body.String())
	}
	sc := map[string]any{"name": "Kitchen TV", "room": "Kitchen", "profileId": made.Id, "viewer": map[string]any{"modules": []string{"calendar"}, "addGroceries": true, "timers": true}}
	if rec := do(h, "POST", g+"/displays", rt.Token, sc); rec.Code != 403 {
		t.Fatalf("an adult preset cannot manage screens: %d", rec.Code)
	}
	var disp Display
	rec = do(h, "POST", g+"/displays", jt.Token, sc)
	read(rec.Body.Bytes(), &disp)
	if rec.Code != 201 || disp.Viewer.Modules[0] != "calendar" {
		t.Fatalf("display: %d %s", rec.Code, rec.Body.String())
	}
	var pv DisplayPreview
	rec = do(h, "GET", g+"/display-profiles/"+made.Id+"/preview?displayId="+disp.Id, ct.Token, nil)
	read(rec.Body.Bytes(), &pv)
	if rec.Code != 200 || len(pv.Pages[0].Items) != 1 || len(pv.Pages[0].Hidden) != 1 || pv.Pages[0].Hidden[0].Tile != "feed" {
		t.Fatalf("preview hides what the screen may not show: %d %s", rec.Code, rec.Body.String())
	}
	sc["viewer"] = map[string]any{"modules": []string{"server"}, "addGroceries": false, "timers": false}
	if rec := do(h, "PUT", g+"/displays/"+disp.Id, jt.Token, sc); rec.Code != 400 {
		t.Fatalf("server can never be shown: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/display-profiles/"+made.Id, rt.Token, nil); rec.Code != 204 {
		t.Fatalf("retire: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/display-profiles/"+made.Id, rt.Token, nil); rec.Code != 404 {
		t.Fatalf("retired profile is gone: %d", rec.Code)
	}
}
