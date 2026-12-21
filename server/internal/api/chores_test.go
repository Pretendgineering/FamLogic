package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/chores"
	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/store"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

func TestChoresAPI(t *testing.T) {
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
	mem := map[string]string{}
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
	master, _ := crypto.NewKey()
	kr, err := crypto.NewKeyring(ctx, db, master, nil, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := ps.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	rs := &records.Service{DB: db, Seal: kr, Allow: allow}
	clock := time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC)
	now := func() time.Time { return clock }
	ts := &tasks.Service{DB: db, Records: rs, Allow: allow, Now: now}
	eng := &jobs.Engine{DB: db, Now: now}
	cs := &chores.Service{DB: db, Tasks: ts, Jobs: eng, Allow: allow, Now: now}
	cs.Register()
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Tasks: ts, Chores: cs})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	ct, _ := svc.Login(ctx, "Casey", pw, "phone", "web")
	g := "/v1/groups/" + cedar.GroupID
	read := func(b []byte, v any) { _ = json.Unmarshal(b, v) }
	var tk Task
	rec := do(h, "POST", g+"/tasks", jt.Token, map[string]any{"title": "Feed the cat", "changeId": "k1", "audience": map[string]any{"kind": "everyone"}, "repeat": map[string]any{"rule": "FREQ=DAILY"}})
	read(rec.Body.Bytes(), &tk)
	if rec.Code != 201 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	cfg := map[string]any{"mode": "shared", "members": []string{}, "zone": "UTC", "start": "2026-12-20T09:00:00", "rule": "FREQ=DAILY"}
	if rec := do(h, "PUT", g+"/tasks/"+tk.Id+"/chore", "", cfg); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	if rec := do(h, "PUT", g+"/tasks/"+tk.Id+"/chore", ct.Token, cfg); rec.Code != 403 {
		t.Fatalf("a child configured a chore: %d", rec.Code)
	}
	bad := map[string]any{"mode": "rotating", "members": []string{}, "zone": "UTC", "start": "2026-12-20T09:00:00", "rule": "FREQ=DAILY"}
	if rec := do(h, "PUT", g+"/tasks/"+tk.Id+"/chore", jt.Token, bad); rec.Code != 400 {
		t.Fatalf("rotating: %d %s", rec.Code, rec.Body.String())
	}
	var set ChoreSettings
	rec = do(h, "PUT", g+"/tasks/"+tk.Id+"/chore", jt.Token, cfg)
	read(rec.Body.Bytes(), &set)
	if rec.Code != 200 || string(set.Mode) != "shared" || set.DueAfterMinutes == nil || *set.DueAfterMinutes != 1440 {
		t.Fatalf("configure: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", g+"/tasks/"+tk.Id+"/chore", ct.Token, nil); rec.Code != 200 {
		t.Fatalf("settings: %d", rec.Code)
	}
	clock = time.Date(2026, 12, 20, 9, 30, 0, 0, time.UTC)
	if _, err := eng.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if rec := do(h, "GET", g+"/chores/occurrences?tab=bogus", rt.Token, nil); rec.Code != 400 {
		t.Fatalf("bad tab: %d", rec.Code)
	}
	var list ChoreOccurrenceList
	rec = do(h, "GET", g+"/chores/occurrences?tab=open", rt.Token, nil)
	read(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Occurrences) != 1 || list.Occurrences[0].Title != "Feed the cat" {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	occ := list.Occurrences[0]
	path := g + "/chores/occurrences/" + occ.Id
	var done, again ChoreOccurrence
	rec = do(h, "POST", path+"/complete", rt.Token, map[string]any{"changeId": "d1", "note": "done"})
	read(rec.Body.Bytes(), &done)
	if rec.Code != 200 || string(done.Status) != "completed" || done.Completion == nil {
		t.Fatalf("complete: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "POST", path+"/complete", rt.Token, map[string]any{"changeId": "d2"})
	read(rec.Body.Bytes(), &again)
	if rec.Code != 200 || again.Completion.Id != done.Completion.Id {
		t.Fatalf("second device: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", path+"/complete", ct.Token, map[string]any{"changeId": "d3"}); rec.Code != 409 {
		t.Fatalf("someone else after it was done: %d", rec.Code)
	}
	if rec := do(h, "POST", path+"/skip", ct.Token, map[string]any{}); rec.Code != 403 {
		t.Fatalf("a child skipped: %d", rec.Code)
	}
	rec = do(h, "POST", path+"/undo", rt.Token, nil)
	var undone ChoreOccurrence
	read(rec.Body.Bytes(), &undone)
	if rec.Code != 200 || string(undone.Status) != "open" || undone.Completion != nil {
		t.Fatalf("undo: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "POST", path+"/skip", rt.Token, map[string]any{"reason": "away"})
	var skipped ChoreOccurrence
	read(rec.Body.Bytes(), &skipped)
	if rec.Code != 200 || string(skipped.Status) != "skipped" || skipped.History == nil {
		t.Fatalf("skip: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", path+"/complete", rt.Token, map[string]any{"changeId": "d4"}); rec.Code != 409 {
		t.Fatalf("completing a skipped chore: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/chores/occurrences/co_nope", rt.Token, nil); rec.Code != 404 {
		t.Fatalf("unknown occurrence: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/tasks/"+tk.Id+"/chore", rt.Token, nil); rec.Code != 204 {
		t.Fatalf("retire: %d", rec.Code)
	}
}
