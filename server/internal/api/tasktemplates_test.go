package api

import (
	"context"
	"encoding/json"
	"path/filepath"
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

func TestChecklistTemplatesAPI(t *testing.T) {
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
	base := "/v1/groups/" + cedar.GroupID + "/checklist-templates"
	read := func(b []byte, v any) { _ = json.Unmarshal(b, v) }
	_ = jt
	if rec := do(h, "GET", base, "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	body := map[string]any{"name": "Swim kit", "items": []string{"Towel", "Goggles"}, "links": []map[string]string{{"kind": "event_category", "value": "swimming"}}}
	if rec := do(h, "POST", base, ct.Token, body); rec.Code != 403 {
		t.Fatalf("a child made a template: %d", rec.Code)
	}
	if rec := do(h, "POST", base, rt.Token, map[string]any{"name": "x", "items": []string{}}); rec.Code != 400 {
		t.Fatalf("empty template: %d", rec.Code)
	}
	rec := do(h, "POST", base, rt.Token, body)
	var tpl ChecklistTemplate
	read(rec.Body.Bytes(), &tpl)
	if rec.Code != 201 || tpl.Name != "Swim kit" || len(tpl.Items) != 2 || len(tpl.Links) != 1 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var list ChecklistTemplateList
	rec = do(h, "GET", base, ct.Token, nil)
	read(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Templates) != 1 {
		t.Fatalf("a child lists: %d %s", rec.Code, rec.Body.String())
	}
	offers := "/v1/groups/" + cedar.GroupID + "/checklist-template-offers"
	rec = do(h, "POST", offers, ct.Token, map[string]any{"matches": []map[string]string{{"kind": "event_category", "value": "swimming"}}})
	read(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Templates) != 1 {
		t.Fatalf("offers: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "POST", offers, ct.Token, map[string]any{"matches": []map[string]string{{"kind": "event_category", "value": "football"}}})
	read(rec.Body.Bytes(), &list)
	if len(list.Templates) != 0 {
		t.Fatalf("offered for nothing: %s", rec.Body.String())
	}
	if rec := do(h, "POST", offers, ct.Token, map[string]any{"matches": []map[string]string{{"kind": "mood", "value": "x"}}}); rec.Code != 400 && rec.Code != 200 {
		t.Fatalf("odd kind: %d", rec.Code)
	}
	rec = do(h, "POST", base+"/"+tpl.Id+"/accept", rt.Token, map[string]any{"for": mem["Casey"], "changeId": "ac1"})
	var tk Task
	read(rec.Body.Bytes(), &tk)
	if rec.Code != 201 || tk.Title != "Swim kit" || len(tk.Items) != 2 || tk.Items[0].Done || len(tk.Assignees) != 1 || tk.Assignees[0] != mem["Casey"] {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", base+"/"+tpl.Id+"/accept", ct.Token, map[string]any{"for": mem["Robin"], "changeId": "ac2"}); rec.Code != 403 {
		t.Fatalf("a child assigned someone: %d", rec.Code)
	}
	if rec := do(h, "PUT", base+"/"+tpl.Id, ct.Token, body); rec.Code != 403 {
		t.Fatalf("a child edited: %d", rec.Code)
	}
	if rec := do(h, "DELETE", base+"/"+tpl.Id, rt.Token, nil); rec.Code != 204 {
		t.Fatalf("retire: %d", rec.Code)
	}
	if rec := do(h, "POST", base+"/"+tpl.Id+"/accept", rt.Token, map[string]any{"changeId": "ac3"}); rec.Code != 404 {
		t.Fatalf("a retired template: %d", rec.Code)
	}
	stranger, _ := svc.CreateAccount(ctx, "Sam", pw)
	_ = stranger
	st, _ := svc.Login(ctx, "Sam", pw, "phone", "web")
	if rec := do(h, "GET", base, st.Token, nil); rec.Code != 404 {
		t.Fatalf("non-member: %d", rec.Code)
	}
}
