package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/calendar"
	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/meetings"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

// QA-MEETING over HTTP: an adult plans and closes a meeting, a child takes a job
// but cannot edit it, and pressing Finish repeatedly makes each task once.
func TestMeetingsAPI(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "m.db"))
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
	pol := policy.NewService(db, cat, time.Now)
	for _, who := range []struct{ id, name, preset string }{{robin.ID, "Robin", "adult"}, {casey.ID, "Casey", "younger_child"}} {
		inv, _ := gs.Invite(ctx, jules.ID, cedar.GroupID)
		m, err := gs.Accept(ctx, who.id, inv.Token, who.name)
		if err != nil {
			t.Fatal(err)
		}
		if err := pol.SetPreset(ctx, jules.ID, cedar.GroupID, m.MembershipID, who.preset); err != nil {
			t.Fatal(err)
		}
	}
	master, _ := crypto.NewKey()
	kr, _ := crypto.NewKeyring(ctx, db, master, nil, time.Now)
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := pol.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	rs := &records.Service{DB: db, Seal: kr, Allow: allow}
	calSvc := &calendar.Service{DB: db, Records: rs}
	tm := &httpTasks{made: map[string]bool{}}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Changes: rs, Calendar: calSvc, Meetings: &meetings.Service{Records: rs, Allow: allow, Tasks: tm}})
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	ct, _ := svc.Login(ctx, "Casey", pw, "phone", "web")
	base := "/v1/groups/" + cedar.GroupID + "/meetings"
	if rec := do(h, "GET", base, "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	var m Meeting
	rec := do(h, "POST", base, rt.Token, map[string]any{"title": "Sunday meeting", "changeId": "m1", "items": []map[string]any{{"title": "Chores", "jobs": []map[string]any{{"text": "Wash the car"}}}}})
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	if rec.Code != 201 || len(m.Items) != 1 || len(m.Items[0].Jobs) != 1 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	job := m.Items[0].Jobs[0].Id
	if rec := do(h, "POST", base, ct.Token, map[string]any{"title": "Mine", "changeId": "m2"}); rec.Code != 403 {
		t.Fatalf("a younger child making one: %d", rec.Code)
	}
	if rec := do(h, "PUT", base+"/"+m.Id, ct.Token, map[string]any{"baseRevision": m.Revision, "minutes": "hi", "changeId": "e1"}); rec.Code != 403 {
		t.Fatalf("a child editing: %d", rec.Code)
	}
	rec = do(h, "POST", base+"/"+m.Id+"/jobs/"+job+"/volunteer", ct.Token, map[string]any{"take": true, "changeId": "v1"})
	if rec.Code != 200 {
		t.Fatalf("a child takes a job: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", base+"/"+m.Id+"/jobs/"+job+"/volunteer", rt.Token, map[string]any{"take": true, "changeId": "v2"}); rec.Code != 409 {
		t.Fatalf("a taken job: %d", rec.Code)
	}
	var pv MeetingPreview
	_ = json.Unmarshal(do(h, "GET", base+"/"+m.Id+"/preview", rt.Token, nil).Body.Bytes(), &pv)
	if len(pv.Planned) != 1 || len(pv.Unassigned) != 0 {
		t.Fatalf("preview: %+v", pv)
	}
	for i := 0; i < 3; i++ {
		if rec := do(h, "POST", base+"/"+m.Id+"/end", rt.Token, map[string]any{"accept": []string{job}, "changeId": "end"}); rec.Code != 200 {
			t.Fatalf("end %d: %d %s", i, rec.Code, rec.Body.String())
		}
	}
	if len(tm.made) != 1 {
		t.Fatalf("tasks made = %v", tm.made)
	}
	if rec := do(h, "PUT", base+"/"+m.Id, rt.Token, map[string]any{"baseRevision": 99, "minutes": "late", "changeId": "e2"}); rec.Code != 409 {
		t.Fatalf("editing an ended meeting: %d", rec.Code)
	}

	// Recurring items: a child cannot set them up, an adult can, and the next meeting has them.
	var set MeetingSettings
	if rec := do(h, "PUT", base+"/settings", ct.Token, map[string]any{"baseRevision": 0, "standing": []map[string]any{{"title": "Week ahead"}}, "changeId": "s1"}); rec.Code != 403 {
		t.Fatalf("a child saving settings: %d", rec.Code)
	}
	if rec := do(h, "PUT", base+"/settings", rt.Token, map[string]any{"baseRevision": 0, "standing": []map[string]any{{"title": "Week ahead"}}, "changeId": "s2"}); rec.Code != 200 {
		t.Fatalf("an adult saving settings: %d %s", rec.Code, rec.Body.String())
	} else {
		_ = json.Unmarshal(rec.Body.Bytes(), &set)
	}
	if rec := do(h, "GET", base+"/settings", ct.Token, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Week ahead") {
		t.Fatalf("a child reading settings: %d %s", rec.Code, rec.Body.String())
	}
	var m2 Meeting
	_ = json.Unmarshal(do(h, "POST", base, rt.Token, map[string]any{"title": "Next", "changeId": "m9"}).Body.Bytes(), &m2)
	if len(m2.Items) != 1 || m2.Items[0].Standing == "" || m2.Chair == "" {
		t.Fatalf("the next meeting: %+v", m2)
	}
	var nx NextMeeting
	if rec := do(h, "GET", base+"/next", ct.Token, nil); rec.Code != 200 {
		t.Fatalf("next: %d %s", rec.Code, rec.Body.String())
	} else {
		_ = json.Unmarshal(rec.Body.Bytes(), &nx)
	}
	if nx.Meeting == nil {
		t.Fatal("a child sees no next meeting")
	}
	if rec := do(h, "POST", base+"/"+m2.Id+"/stars", rt.Token, map[string]any{"member": "x", "amount": 1, "reason": "r", "changeId": "k1"}); rec.Code != 409 {
		t.Fatalf("stars with no rewards service: %d", rec.Code)
	}
}

type httpTasks struct{ made map[string]bool }

func (h *httpTasks) MakeTask(_ context.Context, _, _, _, _, _ string, _ []string, changeID string) error {
	h.made[changeID] = true
	return nil
}
