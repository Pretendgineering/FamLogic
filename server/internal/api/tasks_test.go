package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func TestTasksAPI(t *testing.T) {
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
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Tasks: &tasks.Service{DB: db, Records: rs, Allow: allow}})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	ct, _ := svc.Login(ctx, "Casey", pw, "phone", "web")
	base := "/v1/groups/" + cedar.GroupID + "/tasks"
	var tk Task
	read := func(b []byte, v any) { _ = json.Unmarshal(b, v) }

	if rec := do(h, "GET", base+"?tab=tasks", "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	if rec := do(h, "GET", base+"?tab=bogus", rt.Token, nil); rec.Code != 400 {
		t.Fatalf("bad tab: %d", rec.Code)
	}
	// Title-only create is private; nobody else sees it.
	rec := do(h, "POST", base, rt.Token, map[string]any{"title": "Buy batteries", "changeId": "a1"})
	read(rec.Body.Bytes(), &tk)
	if rec.Code != 201 || !tk.Private || string(tk.Kind) != "single" || string(tk.Status) != "open" {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var list TaskList
	rec = do(h, "GET", base+"?tab=tasks", jt.Token, nil)
	read(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Tasks) != 0 {
		t.Fatalf("a private task leaked: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", base+"/"+tk.Id, jt.Token, nil); rec.Code != 404 {
		t.Fatalf("private get by someone else: %d", rec.Code)
	}
	// A stranger sees no such group.
	stranger, _ := svc.CreateAccount(ctx, "Sam", pw)
	_ = stranger
	st, _ := svc.Login(ctx, "Sam", pw, "phone", "web")
	if rec := do(h, "GET", base+"?tab=tasks", st.Token, nil); rec.Code != 404 {
		t.Fatalf("non-member: %d", rec.Code)
	}
	// Assign to a child who can complete but not create.
	rec = do(h, "POST", base, rt.Token, map[string]any{"title": "Feed the cat", "assignees": []string{mem["Casey"]}, "changeId": "a2"})
	var cat1 Task
	read(rec.Body.Bytes(), &cat1)
	if rec.Code != 201 || cat1.Private {
		t.Fatalf("assigned create: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", base, ct.Token, map[string]any{"title": "Mine", "changeId": "a3"}); rec.Code != 403 {
		t.Fatalf("a child created a task: %d", rec.Code)
	}
	rec = do(h, "POST", base+"/"+cat1.Id+"/complete", ct.Token, map[string]any{"baseRevision": cat1.Revision, "changeId": "a4"})
	var done Task
	read(rec.Body.Bytes(), &done)
	if rec.Code != 200 || string(done.Status) != "done" || done.CompletedBy != mem["Casey"] {
		t.Fatalf("complete: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "PATCH", base+"/"+cat1.Id, ct.Token, map[string]any{"baseRevision": done.Revision, "changeId": "a5", "title": "x"}); rec.Code != 403 {
		t.Fatalf("assignee edited: %d", rec.Code)
	}
	// Edit, structure changes the kind, and both repeat fields together are refused.
	rec = do(h, "PATCH", base+"/"+tk.Id, rt.Token, map[string]any{"baseRevision": tk.Revision, "changeId": "a6", "items": []map[string]any{{"text": "AA", "done": false}}})
	var edited Task
	read(rec.Body.Bytes(), &edited)
	if rec.Code != 200 || string(edited.Kind) != "checklist" || edited.Items[0].Id == "" {
		t.Fatalf("edit: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "PATCH", base+"/"+tk.Id, rt.Token, map[string]any{"baseRevision": edited.Revision, "changeId": "a7", "repeat": map[string]any{"rule": "FREQ=DAILY"}, "clearRepeat": true}); rec.Code != 400 {
		t.Fatalf("both repeat fields: %d", rec.Code)
	}
	rec = do(h, "GET", base+"?tab=checklists", rt.Token, nil)
	read(rec.Body.Bytes(), &list)
	if len(list.Tasks) != 1 {
		t.Fatalf("checklist tab: %s", rec.Body.String())
	}
	// Delete and restore.
	if rec := do(h, "DELETE", base+"/"+tk.Id, rt.Token, nil); rec.Code != 204 {
		t.Fatalf("delete: %d", rec.Code)
	}
	if rec := do(h, "GET", base+"/"+tk.Id, rt.Token, nil); rec.Code != 404 {
		t.Fatalf("deleted task still readable: %d", rec.Code)
	}
	if rec := do(h, "POST", base+"/"+tk.Id+"/restore", rt.Token, nil); rec.Code != 204 {
		t.Fatalf("restore: %d", rec.Code)
	}
	// Prerequisites: a blocked task cannot be completed, only overridden with a reason.
	var first, second Task
	rec = do(h, "POST", base, rt.Token, map[string]any{"title": "First", "audience": map[string]any{"kind": "everyone"}, "changeId": "p1"})
	read(rec.Body.Bytes(), &first)
	rec = do(h, "POST", base, rt.Token, map[string]any{"title": "Second", "assignees": []string{mem["Casey"]}, "audience": map[string]any{"kind": "everyone"}, "changeId": "p2"})
	read(rec.Body.Bytes(), &second)
	rec = do(h, "PUT", base+"/"+second.Id+"/prerequisites", rt.Token, map[string]any{"baseRevision": second.Revision, "changeId": "p3", "prerequisites": []string{first.Id}})
	read(rec.Body.Bytes(), &second)
	if rec.Code != 200 || !second.Waiting.Blocked || len(second.Waiting.Blockers) != 1 || second.Waiting.Blockers[0].Title != "First" {
		t.Fatalf("set prerequisites: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "PUT", base+"/"+first.Id+"/prerequisites", rt.Token, map[string]any{"baseRevision": first.Revision, "changeId": "p4", "prerequisites": []string{second.Id}}); rec.Code != 400 {
		t.Fatalf("a loop was accepted: %d", rec.Code)
	}
	if rec := do(h, "POST", base+"/"+second.Id+"/complete", ct.Token, map[string]any{"baseRevision": second.Revision, "changeId": "p5"}); rec.Code != 409 {
		t.Fatalf("blocked task completed: %d", rec.Code)
	}
	if rec := do(h, "POST", base+"/"+second.Id+"/complete", ct.Token, map[string]any{"baseRevision": second.Revision, "changeId": "p6", "overrideReason": "ok"}); rec.Code != 403 {
		t.Fatalf("a child overrode: %d", rec.Code)
	}
	rec = do(h, "GET", base+"?tab=tasks&ready=true", ct.Token, nil)
	read(rec.Body.Bytes(), &list)
	for _, x := range list.Tasks {
		if x.Id == second.Id {
			t.Fatalf("a blocked task showed as ready: %s", rec.Body.String())
		}
	}
	rec = do(h, "POST", base+"/"+second.Id+"/complete", rt.Token, map[string]any{"baseRevision": second.Revision, "changeId": "p7", "overrideReason": "Donated"})
	var over Task
	read(rec.Body.Bytes(), &over)
	if rec.Code != 200 || string(over.Status) != "done" || over.History[len(over.History)-1].Note == nil {
		t.Fatalf("override: %d %s", rec.Code, rec.Body.String())
	}
	// Checklist ticks, conversion preview and confirmation, and restore from history.
	var groc Task
	rec = do(h, "POST", base, rt.Token, map[string]any{"title": "Groceries", "items": []string{"Milk", "Eggs"}, "audience": map[string]any{"kind": "everyone"}, "changeId": "k1"})
	read(rec.Body.Bytes(), &groc)
	rec = do(h, "PUT", base+"/"+groc.Id+"/items/"+groc.Items[0].Id, ct.Token, map[string]any{"baseRevision": groc.Revision, "changeId": "k2", "done": true})
	var ticked Task
	read(rec.Body.Bytes(), &ticked)
	if rec.Code != 200 || !ticked.Items[0].Done || ticked.Items[0].By == nil || *ticked.Items[0].By != mem["Casey"] {
		t.Fatalf("tick: %d %s", rec.Code, rec.Body.String())
	}
	var res ConvertTaskResult
	rec = do(h, "POST", base+"/"+groc.Id+"/convert", rt.Token, map[string]any{"baseRevision": ticked.Revision, "changeId": "k3", "to": "single"})
	read(rec.Body.Bytes(), &res)
	if rec.Code != 200 || res.Applied || !res.Plan.NeedsConfirmation || len(res.Plan.Loses) != 1 {
		t.Fatalf("unconfirmed conversion should only show the plan: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "POST", base+"/"+groc.Id+"/convert", rt.Token, map[string]any{"baseRevision": ticked.Revision, "changeId": "k4", "to": "single", "confirmed": true})
	res = ConvertTaskResult{}
	read(rec.Body.Bytes(), &res)
	if rec.Code != 200 || !res.Applied || res.Task == nil || string(res.Task.Kind) != "single" || len(res.Task.Items) != 0 {
		t.Fatalf("confirmed conversion: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", base+"/"+groc.Id+"/convert", rt.Token, map[string]any{"baseRevision": res.Task.Revision, "changeId": "k5", "to": "chore"}); rec.Code != 400 {
		t.Fatalf("a chore with no repeat: %d", rec.Code)
	}
	var vl TaskVersionList
	rec = do(h, "GET", base+"/"+groc.Id+"/versions", rt.Token, nil)
	read(rec.Body.Bytes(), &vl)
	if rec.Code != 200 || len(vl.Versions) < 3 {
		t.Fatalf("versions: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "POST", base+"/"+groc.Id+"/versions/"+itoa(groc.Revision)+"/restore", rt.Token, map[string]any{"changeId": "k6"})
	var back Task
	read(rec.Body.Bytes(), &back)
	if rec.Code != 200 || string(back.Kind) != "checklist" || len(back.Items) != 2 {
		t.Fatalf("restore: %d %s", rec.Code, rec.Body.String())
	}
}

func itoa(n int) string { return strconv.Itoa(n) }
