package api

import (
	"context"
	"encoding/json"
	"github.com/pretendgineering/famlogic/server/internal/caldav"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/calendar"
	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/search"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

type calFx struct {
	h          http.Handler
	jt, rt, ct identity.Session
	mem        map[string]string
	g          string
	cal        *calendar.Service
	ids        *identity.Service
	tasks      *tasks.Service
	group      string
}

func newCalFx(t *testing.T) *calFx {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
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
	master, _ := crypto.NewKey()
	kr, _ := crypto.NewKeyring(ctx, db, master, nil, time.Now)
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := ps.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	rs := &records.Service{DB: db, Seal: kr, Allow: allow}
	calSvc := &calendar.Service{DB: db, Records: rs}
	taskSvc := &tasks.Service{DB: db, Records: rs, Allow: allow}
	searchSvc := &search.Service{Groups: gs, Adapters: []search.Adapter{tasks.SearchAdapter{S: taskSvc}}}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Calendar: calSvc, CalDAV: &caldav.Handler{Cal: calSvc, Auth: svc}, Search: searchSvc, SearchHistory: &search.History{DB: db}})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	ct, _ := svc.Login(ctx, "Casey", pw, "phone", "web")
	g := "/v1/groups/" + cedar.GroupID
	return &calFx{h: h, jt: jt, rt: rt, ct: ct, mem: mem, g: g, cal: calSvc, ids: svc, tasks: taskSvc, group: cedar.GroupID}
}

func TestCalendarSharingAPI(t *testing.T) {
	fx := newCalFx(t)
	h, jt, rt, ct, mem, g := fx.h, fx.jt, fx.rt, fx.ct, fx.mem, fx.g
	var cal Calendar
	rec := do(h, "POST", g+"/calendars", rt.Token, map[string]any{"name": "Family", "audience": map[string]any{"kind": "everyone"}, "changeId": "c1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &cal)
	has := func(c Calendar, a string) bool {
		for _, x := range c.Can {
			if x == a {
				return true
			}
		}
		return false
	}
	if rec.Code != 201 || !has(cal, "rename") || !has(cal, "change_sharing") {
		t.Fatalf("owner: %d %s", rec.Code, rec.Body.String())
	}
	var seen Calendar
	rec = do(h, "GET", g+"/calendars/"+cal.Id, jt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &seen)
	if rec.Code != 200 || !has(seen, "add_items") || has(seen, "rename") || has(seen, "edit_items") {
		t.Fatalf("a shared calendar starts at Contribute: %s", rec.Body.String())
	}
	sharing := g + "/calendars/" + cal.Id + "/sharing"
	if rec := do(h, "GET", sharing, jt.Token, nil); rec.Code != 403 {
		t.Fatalf("a contributor reads the sharing list: %d", rec.Code)
	}
	var list CalendarShareList
	rec = do(h, "GET", sharing, rt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Rules) != 1 || list.Rules[0].Member != "*" || *list.Rules[0].Level != "contribute" {
		t.Fatalf("sharing list: %d %s", rec.Code, rec.Body.String())
	}
	rename := map[string]any{"name": "Cedar family", "baseRevision": cal.Revision, "changeId": "r1"}
	if rec := do(h, "PATCH", g+"/calendars/"+cal.Id, jt.Token, rename); rec.Code != 403 {
		t.Fatalf("a contributor renames: %d", rec.Code)
	}
	put := func(tok string, rules []map[string]any, id string) int {
		return do(h, "PUT", sharing, tok, map[string]any{"rules": rules, "changeId": id}).Code
	}
	if c := put(jt.Token, nil, "s0"); c != 403 {
		t.Fatalf("a contributor changes sharing: %d", c)
	}
	if c := put(rt.Token, []map[string]any{{"member": "*", "level": "boss"}}, "s1"); c != 400 {
		t.Fatalf("bad level: %d", c)
	}
	if c := put(rt.Token, []map[string]any{{"member": "m_stranger", "level": "view"}}, "s2"); c != 400 {
		t.Fatalf("stranger: %d", c)
	}
	rules := []map[string]any{{"member": "*", "level": "view"}, {"member": mem["Jules"], "level": "manage"}, {"member": mem["Casey"], "noAccess": true}}
	if c := put(rt.Token, rules, "s3"); c != 200 {
		t.Fatalf("set sharing: %d", c)
	}
	if rec := do(h, "PATCH", g+"/calendars/"+cal.Id, jt.Token, rename); rec.Code != 200 {
		t.Fatalf("a manager renames: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", g+"/calendars/"+cal.Id, ct.Token, nil); rec.Code != 404 {
		t.Fatalf("no access hides it: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/events", jt.Token, map[string]any{"calendarId": cal.Id, "title": "Pizza", "start": "2026-12-24T18:00:00", "zone": "UTC", "changeId": "e1"}); rec.Code != 201 {
		t.Fatalf("manager adds: %d", rec.Code)
	}
}
