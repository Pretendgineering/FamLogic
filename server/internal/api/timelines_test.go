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
	"github.com/pretendgineering/famlogic/server/internal/timelines"
)

func TestTimelinesAPI(t *testing.T) {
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
	tl := &timelines.Service{DB: db, Allow: allow, Clock: now}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Timelines: tl})
	_, _ = svc.Login(ctx, "Jules", pw, "phone", "web")
	rt1, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	ct, _ := svc.Login(ctx, "Casey", pw, "phone", "web")
	g := "/v1/groups/" + cedar.GroupID + "/timelines"
	read := func(b []byte, v any) { _ = json.Unmarshal(b, v) }
	if rec := do(h, "GET", g, "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	blocks := []map[string]any{{"start": 420, "end": 480, "label": "Breakfast"}, {"start": 1320, "end": 360, "label": "Sleep"}}
	if rec := do(h, "POST", g, ct.Token, map[string]any{"name": "Mine", "zone": "UTC", "blocks": blocks}); rec.Code != 403 {
		t.Fatalf("a child made a timeline: %d", rec.Code)
	}
	if rec := do(h, "POST", g, rt1.Token, map[string]any{"name": "Bad", "zone": "UTC", "blocks": []map[string]any{{"start": 60, "end": 200, "label": "a"}, {"start": 100, "end": 300, "label": "b"}}}); rec.Code != 400 {
		t.Fatalf("an overlap must be refused: %d", rec.Code)
	}
	var made Timeline
	rec := do(h, "POST", g, rt1.Token, map[string]any{"name": "Weekend", "zone": "UTC", "shared": true, "blocks": blocks})
	read(rec.Body.Bytes(), &made)
	if rec.Code != 201 || len(made.Blocks) != 2 || made.Rev != 1 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "PUT", g+"/"+made.Id+"/assignments/"+mem["Casey"], rt1.Token, map[string]any{"weekdays": []int{0, 1, 2, 3, 4, 5, 6}}); rec.Code != 204 {
		t.Fatalf("assign: %d %s", rec.Code, rec.Body.String())
	}
	var nowView TimelineNow
	rec = do(h, "GET", g+"/now", ct.Token, nil)
	read(rec.Body.Bytes(), &nowView)
	if rec.Code != 200 || nowView.Zone != "UTC" || nowView.TimelineId == nil {
		t.Fatalf("now: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", g+"/"+made.Id+"/assignments", ct.Token, nil); rec.Code != 403 {
		t.Fatalf("a child read who follows what: %d", rec.Code)
	}
	var list TimelineList
	rec = do(h, "GET", g, ct.Token, nil)
	read(rec.Body.Bytes(), &list)
	if len(list.Timelines) != 1 || list.Timelines[0].CanEdit {
		t.Fatalf("list: %s", rec.Body.String())
	}
	if rec := do(h, "DELETE", g+"/"+made.Id, ct.Token, nil); rec.Code != 403 {
		t.Fatalf("a child retired a timeline: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/"+made.Id, rt1.Token, nil); rec.Code != 204 {
		t.Fatalf("retire: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/"+made.Id, rt1.Token, nil); rec.Code != 404 {
		t.Fatalf("retired timeline: %d", rec.Code)
	}
}
