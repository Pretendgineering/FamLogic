package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/routines"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func TestRoutinesAPI(t *testing.T) {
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
	eng := &jobs.Engine{DB: db, Now: now}
	rt0 := &routines.Service{DB: db, Jobs: eng, Allow: allow, Now: now}
	rt0.Register()
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Routines: rt0})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	rt1, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	ct, _ := svc.Login(ctx, "Casey", pw, "phone", "web")
	g := "/v1/groups/" + cedar.GroupID + "/routines"
	read := func(b []byte, v any) { _ = json.Unmarshal(b, v) }
	body := map[string]any{"title": "Bedtime", "kind": "routine", "members": []string{mem["Casey"]}, "start": "2026-12-20T19:00:00", "zone": "UTC", "rule": "FREQ=DAILY", "endsAfterMin": 120,
		"steps": []map[string]any{{"text": "Brush teeth"}, {"text": "Pajamas on"}}}
	if rec := do(h, "GET", g, "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	if rec := do(h, "POST", g, ct.Token, body); rec.Code != 403 {
		t.Fatalf("a child made a routine: %d", rec.Code)
	}
	var rt Routine
	rec := do(h, "POST", g, rt1.Token, body)
	read(rec.Body.Bytes(), &rt)
	if rec.Code != 201 || len(rt.Steps) != 2 || rt.Steps[0].Picture == nil || *rt.Steps[0].Picture != "🪥" || !rt.EndWhenDone {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var sched RoutineScheduleList
	rec = do(h, "GET", g+"/schedule?from=2026-12-23T00:00:00Z&to=2026-12-24T00:00:00Z", ct.Token, nil)
	read(rec.Body.Bytes(), &sched)
	if rec.Code != 200 || len(sched.Entries) != 1 || sched.Entries[0].Title != "Bedtime" || sched.Entries[0].Key != "2026-12-23T19:00:00" || sched.Entries[0].Members[0] != mem["Casey"] {
		t.Fatalf("schedule: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", g+"/schedule?from=2026-12-23T00:00:00Z", ct.Token, nil); rec.Code != 400 {
		t.Fatalf("no end: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/schedule?from=2026-12-23T00:00:00Z&to=2026-12-24T00:00:00Z", "", nil); rec.Code != 401 {
		t.Fatalf("signed out: %d", rec.Code)
	}
	if rec := do(h, "POST", g, rt1.Token, map[string]any{"title": "x", "kind": "routine", "steps": []any{}}); rec.Code != 400 {
		t.Fatalf("no steps: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/"+rt.Id, ct.Token, nil); rec.Code != 200 {
		t.Fatalf("a child reading: %d", rec.Code)
	}
	var run RoutineRun
	rec = do(h, "POST", g+"/"+rt.Id+"/start", ct.Token, map[string]any{})
	read(rec.Body.Bytes(), &run)
	if rec.Code != 201 || run.MemberId != mem["Casey"] || len(run.Steps) != 2 {
		t.Fatalf("start: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", g+"/"+rt.Id+"/start", ct.Token, map[string]any{"memberId": mem["Robin"]}); rec.Code != 403 {
		t.Fatalf("a child started for another: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/runs/"+run.Id, jt.Token, nil); rec.Code != 200 {
		t.Fatalf("an adult reading a child's run: %d", rec.Code)
	}
	rr := g + "/runs/" + run.Id
	if rec := do(h, "POST", rr+"/steps/0/complete", ct.Token, nil); rec.Code != 200 {
		t.Fatalf("tick: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", rr+"/steps/7/complete", ct.Token, nil); rec.Code != 404 {
		t.Fatalf("no such step: %d", rec.Code)
	}
	if rec := do(h, "POST", rr+"/steps/1/help", ct.Token, map[string]any{"kind": "more_time"}); rec.Code != 201 {
		t.Fatalf("ask: %d %s", rec.Code, rec.Body.String())
	}
	var hl RoutineHelpList
	if rec := do(h, "GET", g+"/help", ct.Token, nil); rec.Code != 403 {
		t.Fatalf("a child read the queue: %d", rec.Code)
	}
	read(do(h, "GET", g+"/help", rt1.Token, nil).Body.Bytes(), &hl)
	if len(hl.Help) != 1 {
		t.Fatalf("queue %+v", hl)
	}
	if rec := do(h, "POST", g+"/help/"+hl.Help[0].Id+"/answer", rt1.Token, map[string]any{"extraSecs": 60}); rec.Code != 200 {
		t.Fatalf("answer: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "POST", rr+"/steps/1/complete", ct.Token, nil)
	read(rec.Body.Bytes(), &run)
	if rec.Code != 200 || !run.Complete || run.CloseReason == nil || *run.CloseReason != "all_done" {
		t.Fatalf("finish: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", rr+"/steps/0/undo", ct.Token, nil); rec.Code != 409 {
		t.Fatalf("undo on a closed run: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/"+rt.Id, ct.Token, nil); rec.Code != 403 {
		t.Fatalf("a child banked a routine: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/"+rt.Id, rt1.Token, nil); rec.Code != 204 {
		t.Fatalf("bank: %d", rec.Code)
	}
}
