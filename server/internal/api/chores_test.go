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
	"github.com/pretendgineering/famlogic/server/internal/tasks"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func TestChoresAPI(t *testing.T) {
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

	// Rotation: settings round-trip, the preview, substitutes and absences.
	var rt2 Task
	rec = do(h, "POST", g+"/tasks", jt.Token, map[string]any{"title": "Dishes", "changeId": "k2", "audience": map[string]any{"kind": "everyone"}, "repeat": map[string]any{"rule": "FREQ=DAILY"}})
	read(rec.Body.Bytes(), &rt2)
	rot := map[string]any{"mode": "rotating", "members": []string{mem["Robin"], mem["Casey"]}, "zone": "UTC", "start": "2026-12-21T09:00:00", "rule": "FREQ=DAILY",
		"weights": map[string]int{mem["Robin"]: 2}, "advance": "completion"}
	rec = do(h, "PUT", g+"/tasks/"+rt2.Id+"/chore", jt.Token, rot)
	var rs2 ChoreSettings
	read(rec.Body.Bytes(), &rs2)
	if rec.Code != 200 || rs2.Weights == nil || (*rs2.Weights)[mem["Robin"]] != 2 || *rs2.Advance != "completion" || !*rs2.SkipUnavailable {
		t.Fatalf("rotating settings: %d %s", rec.Code, rec.Body.String())
	}
	rot["weights"] = map[string]int{mem["Robin"]: 99}
	if rec := do(h, "PUT", g+"/tasks/"+rt2.Id+"/chore", jt.Token, rot); rec.Code != 400 {
		t.Fatalf("a huge weight: %d", rec.Code)
	}
	var pv ChorePreview
	rec = do(h, "GET", g+"/tasks/"+rt2.Id+"/chore/preview?count=3", rt.Token, nil)
	read(rec.Body.Bytes(), &pv)
	if rec.Code != 200 || len(pv.Entries) != 3 || pv.Entries[0].Assignee == nil || *pv.Entries[0].Assignee != mem["Robin"] {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", g+"/tasks/"+rt2.Id+"/chore/preview?count=0", rt.Token, nil); rec.Code != 400 {
		t.Fatalf("preview count 0: %d", rec.Code)
	}
	key := pv.Entries[1].Key
	sub := map[string]any{"occurrenceKey": key, "member": mem["Casey"]}
	if rec := do(h, "PUT", g+"/tasks/"+rt2.Id+"/chore/substitute", ct.Token, sub); rec.Code != 403 {
		t.Fatalf("a child set a substitute: %d", rec.Code)
	}
	if rec := do(h, "PUT", g+"/tasks/"+rt2.Id+"/chore/substitute", rt.Token, sub); rec.Code != 204 {
		t.Fatalf("substitute: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "GET", g+"/tasks/"+rt2.Id+"/chore/preview?count=3", rt.Token, nil)
	read(rec.Body.Bytes(), &pv)
	if string(pv.Entries[1].Source) != "substitute" {
		t.Fatalf("the preview ignores the substitute: %s", rec.Body.String())
	}
	ab := map[string]any{"memberId": mem["Casey"], "from": "2026-12-24", "until": "2026-12-26", "reason": "trip"}
	if rec := do(h, "POST", g+"/chores/absences", ct.Token, ab); rec.Code != 403 {
		t.Fatalf("a child recorded an absence: %d", rec.Code)
	}
	var made ChoreAbsence
	rec = do(h, "POST", g+"/chores/absences", rt.Token, ab)
	read(rec.Body.Bytes(), &made)
	if rec.Code != 201 || made.Id == "" {
		t.Fatalf("absence: %d %s", rec.Code, rec.Body.String())
	}
	ab["until"] = "2026-12-01"
	if rec := do(h, "POST", g+"/chores/absences", rt.Token, ab); rec.Code != 400 {
		t.Fatalf("backwards dates: %d", rec.Code)
	}
	var al ChoreAbsenceList
	rec = do(h, "GET", g+"/chores/absences", ct.Token, nil)
	read(rec.Body.Bytes(), &al)
	if rec.Code != 200 || len(al.Absences) != 1 {
		t.Fatalf("list absences: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "DELETE", g+"/chores/absences/"+made.Id, rt.Token, nil); rec.Code != 204 {
		t.Fatalf("remove absence: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/chores/absences/"+made.Id, rt.Token, nil); rec.Code != 404 {
		t.Fatalf("remove twice: %d", rec.Code)
	}

	// Open chores: claim, release and a bonus.
	var ot Task
	rec = do(h, "POST", g+"/tasks", jt.Token, map[string]any{"title": "Wash the car", "changeId": "k3", "audience": map[string]any{"kind": "everyone"}, "repeat": map[string]any{"rule": "FREQ=DAILY"}})
	read(rec.Body.Bytes(), &ot)
	oc := map[string]any{"mode": "open", "members": []string{}, "zone": "UTC", "start": "2026-12-21T09:00:00", "rule": "FREQ=DAILY",
		"bonus": map[string]any{"base": 2, "step": 1, "everyMinutes": 60, "max": 5}}
	bad = map[string]any{"mode": "shared", "members": []string{}, "zone": "UTC", "start": "2026-12-21T09:00:00", "rule": "FREQ=DAILY", "bonus": map[string]any{"base": 2}}
	if rec := do(h, "PUT", g+"/tasks/"+ot.Id+"/chore", jt.Token, bad); rec.Code != 400 {
		t.Fatalf("a bonus on a shared chore: %d", rec.Code)
	}
	rec = do(h, "PUT", g+"/tasks/"+ot.Id+"/chore", jt.Token, oc)
	var os2 ChoreSettings
	read(rec.Body.Bytes(), &os2)
	if rec.Code != 200 || os2.Bonus == nil || *os2.Bonus.Base != 2 || *os2.Bonus.Max != 5 {
		t.Fatalf("open settings: %d %s", rec.Code, rec.Body.String())
	}
	clock = time.Date(2026, 12, 21, 10, 30, 0, 0, time.UTC)
	if _, err := eng.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	var car ChoreOccurrence
	rec = do(h, "GET", g+"/chores/occurrences?tab=open", ct.Token, nil)
	read(rec.Body.Bytes(), &list)
	for _, o := range list.Occurrences {
		if o.Title == "Wash the car" {
			car = o
		}
	}
	if car.Id == "" || car.Bonus == nil || *car.Bonus != 3 {
		t.Fatalf("the open chore: %s", rec.Body.String())
	}
	cp := g + "/chores/occurrences/" + car.Id
	if rec := do(h, "POST", cp+"/claim", "", nil); rec.Code != 401 {
		t.Fatalf("claim signed out: %d", rec.Code)
	}
	var claimed ChoreOccurrence
	rec = do(h, "POST", cp+"/claim", ct.Token, nil)
	read(rec.Body.Bytes(), &claimed)
	if rec.Code != 200 || claimed.Assignee == nil || claimed.AssignedVia == nil || string(*claimed.AssignedVia) != "claim" {
		t.Fatalf("claim: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", cp+"/claim", ct.Token, nil); rec.Code != 200 {
		t.Fatalf("claiming your own again: %d", rec.Code)
	}
	if rec := do(h, "POST", cp+"/claim", rt.Token, nil); rec.Code != 409 {
		t.Fatalf("a second claimant: %d", rec.Code)
	}
	if rec := do(h, "POST", cp+"/release", rt.Token, nil); rec.Code != 200 {
		t.Fatalf("an adult released it: %d", rec.Code)
	}
	if rec := do(h, "POST", cp+"/claim", rt.Token, nil); rec.Code != 200 {
		t.Fatalf("claim after release: %d", rec.Code)
	}
	rec = do(h, "POST", cp+"/complete", rt.Token, map[string]any{"changeId": "car1"})
	var washed ChoreOccurrence
	read(rec.Body.Bytes(), &washed)
	if rec.Code != 200 || washed.Completion == nil || washed.Completion.BonusStars == nil || *washed.Completion.BonusStars != 3 {
		t.Fatalf("complete with bonus: %d %s", rec.Code, rec.Body.String())
	}
}
