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
	"github.com/pretendgineering/famlogic/server/internal/meals"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/pantry"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/recipes"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/stores"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func TestPantryAndHandoffAPI(t *testing.T) {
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
	master, _ := crypto.NewKey()
	kr, err := crypto.NewKeyring(ctx, db, master, nil, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := ps.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	clock := time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC)
	now := func() time.Time { return clock }
	rc := &recipes.Service{DB: db, Allow: allow, Clock: now}
	tk := &tasks.Service{DB: db, Records: &records.Service{DB: db, Seal: kr, Now: now, Allow: allow}, Allow: allow, Now: now}
	pn := &pantry.Service{DB: db, Allow: allow, Clock: now}
	ml := &meals.Service{DB: db, Allow: allow, Clock: now, Recipes: rc, Lists: tk, Stock: pn}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Recipes: rc, Meals: ml, Pantry: pn, MealHandoff: ml, Stores: &stores.Service{DB: db, Allow: allow, Lists: tk}})
	_, _ = svc.Login(ctx, "Jules", pw, "phone", "web")
	rt1, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	ct, _ := svc.Login(ctx, "Casey", pw, "phone", "web")
	g := "/v1/groups/" + cedar.GroupID + "/pantry"
	read := func(b []byte, v any) { _ = json.Unmarshal(b, v) }
	if rec := do(h, "GET", g, "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	if rec := do(h, "POST", g, ct.Token, map[string]any{"name": "Flour", "unit": "g"}); rec.Code != 403 {
		t.Fatalf("a child added stock: %d", rec.Code)
	}
	var it PantryItem
	rec := do(h, "POST", g, rt1.Token, map[string]any{"name": "Flour", "unit": "g"})
	read(rec.Body.Bytes(), &it)
	if rec.Code != 201 || it.Id == "" {
		t.Fatalf("add: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", g+"/"+it.Id+"/adjustments", rt1.Token, map[string]any{"delta": -5, "reason": "used"}); rec.Code != 400 {
		t.Fatalf("stock cannot go below zero: %d", rec.Code)
	}
	rec = do(h, "POST", g+"/purchases", rt1.Token, map[string]any{"lines": []map[string]any{{"name": "Flour", "quantity": 500, "unit": "g"}}})
	var l PantryList
	read(rec.Body.Bytes(), &l)
	if rec.Code != 200 || len(l.Items) != 1 || l.Items[0].Quantity != 500 {
		t.Fatalf("purchase: %d %s", rec.Code, rec.Body.String())
	}
	var h2 PantryAdjustmentList
	rec = do(h, "GET", g+"/"+it.Id+"/adjustments", ct.Token, nil)
	read(rec.Body.Bytes(), &h2)
	if rec.Code != 200 || len(h2.Adjustments) != 1 || h2.Adjustments[0].Reason != "purchase" {
		t.Fatalf("a child can read the history: %d %s", rec.Code, rec.Body.String())
	}
	// A batch carries its dates, a child can read the use-soon list, and closing one adjusts stock with its reason.
	flour := l.Items[0].Id
	if rec := do(h, "POST", g+"/"+flour+"/lots", rt1.Token, map[string]any{"quantity": 200}); rec.Code != 400 {
		t.Fatalf("a batch without a date: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/"+flour+"/lots", ct.Token, map[string]any{"quantity": 200, "bestBefore": "2099-01-01"}); rec.Code != 403 {
		t.Fatalf("a child adds a batch: %d", rec.Code)
	}
	rec = do(h, "POST", g+"/"+flour+"/lots", rt1.Token, map[string]any{"quantity": 200, "bestBefore": "2000-01-01"})
	var lot PantryLot
	read(rec.Body.Bytes(), &lot)
	if rec.Code != 201 || lot.DueKind == nil || *lot.DueKind != PantryLotDueKind("best_before") || lot.Days >= 0 {
		t.Fatalf("add a batch: %d %s", rec.Code, rec.Body.String())
	}
	var lots PantryLotList
	rec = do(h, "GET", g+"/lots?within=7", ct.Token, nil)
	read(rec.Body.Bytes(), &lots)
	if rec.Code != 200 || len(lots.Lots) != 1 {
		t.Fatalf("use soon: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", g+"/lots?within=x", ct.Token, nil); rec.Code != 400 {
		t.Fatalf("a bad within: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/lots/"+lot.Id+"/close", rt1.Token, map[string]any{"how": "expired"}); rec.Code != 400 {
		t.Fatalf("a reason from the list: %d", rec.Code)
	}
	rec = do(h, "POST", g+"/lots/"+lot.Id+"/close", rt1.Token, map[string]any{"how": "discarded"})
	var closed PantryLotClosed
	read(rec.Body.Bytes(), &closed)
	if rec.Code != 200 || closed.Item.Quantity != 300 {
		t.Fatalf("close a batch: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "DELETE", g+"/"+it.Id, ct.Token, nil); rec.Code != 403 {
		t.Fatalf("a child removed stock: %d", rec.Code)
	}
	if rec := do(h, "POST", "/v1/groups/"+cedar.GroupID+"/meals/send-to-checklist", rt1.Token, map[string]any{"taskId": "nope", "from": "2026-12-21"}); rec.Code != 404 {
		t.Fatalf("an unknown checklist: %d %s", rec.Code, rec.Body.String())
	}
	cooks := "/v1/groups/" + cedar.GroupID + "/meals/cooks"
	if rec := do(h, "PUT", cooks, ct.Token, map[string]any{"choreId": ""}); rec.Code != 403 {
		t.Fatalf("a child linked the cook rotation: %d", rec.Code)
	}
	if rec := do(h, "POST", cooks+"/fill", rt1.Token, map[string]any{"from": "2026-12-21"}); rec.Code != 400 {
		t.Fatalf("filling cooks before linking a rotation: %d %s", rec.Code, rec.Body.String())
	}
	var cc MealCookChore
	rec = do(h, "GET", cooks, ct.Token, nil)
	read(rec.Body.Bytes(), &cc)
	if rec.Code != 200 || cc.ChoreId != "" {
		t.Fatalf("no rotation linked yet: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "DELETE", g+"/"+it.Id, rt1.Token, nil); rec.Code != 204 {
		t.Fatalf("retire: %d", rec.Code)
	}
	// Store aisle order: an adult sets it up, a younger child cannot, and a list linked to a store is
	// shown by aisle while its own items stay as they were.
	list, err := tk.Create(ctx, records.Actor{AccountID: robin.ID, GroupID: cedar.GroupID}, tasks.CreateInput{Title: "Shop", Items: []string{"Milk", "Apples", "Batteries"}, ChangeID: "sc1"})
	if err != nil {
		t.Fatal(err)
	}
	sb := "/v1/groups/" + cedar.GroupID + "/stores"
	if rec := do(h, "POST", sb, ct.Token, map[string]any{"name": "Corner Market"}); rec.Code != 403 {
		t.Fatalf("a child adds a store: %d", rec.Code)
	}
	var st ShopStore
	rec = do(h, "POST", sb, rt1.Token, map[string]any{"name": "Corner Market"})
	read(rec.Body.Bytes(), &st)
	if rec.Code != 201 || st.Id == "" {
		t.Fatalf("add a store: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", sb, rt1.Token, map[string]any{"name": "corner market"}); rec.Code != 400 {
		t.Fatalf("the same store twice: %d", rec.Code)
	}
	if rec := do(h, "PUT", sb+"/"+st.Id, rt1.Token, map[string]any{"name": "Corner Market", "aisles": []string{"Produce", "Dairy"}}); rec.Code != 200 {
		t.Fatalf("aisles: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "PUT", sb+"/"+st.Id+"/items", rt1.Token, map[string]any{"name": "milk", "aisle": "Frozen"}); rec.Code != 400 {
		t.Fatalf("an aisle the store does not have: %d", rec.Code)
	}
	for _, x := range [][2]string{{"milk", "Dairy"}, {"apples", "Produce"}} {
		if rec := do(h, "PUT", sb+"/"+st.Id+"/items", rt1.Token, map[string]any{"name": x[0], "aisle": x[1]}); rec.Code != 200 {
			t.Fatalf("remember %s: %d", x[0], rec.Code)
		}
	}
	tb := "/v1/groups/" + cedar.GroupID + "/tasks/" + list.ID
	var ag AisleGrouping
	rec = do(h, "GET", tb+"/aisles", rt1.Token, nil)
	read(rec.Body.Bytes(), &ag)
	if rec.Code != 200 || len(ag.Groups) != 0 {
		t.Fatalf("no store linked: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "PUT", tb+"/store", rt1.Token, map[string]any{"storeId": st.Id})
	read(rec.Body.Bytes(), &ag)
	if rec.Code != 200 || len(ag.Groups) != 3 || ag.Groups[0].Aisle != "Produce" || ag.Groups[1].Aisle != "Dairy" || ag.Groups[2].Aisle != "Other" {
		t.Fatalf("grouped by aisle: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "PUT", tb+"/store", ct.Token, map[string]any{"storeId": ""}); rec.Code != 403 {
		t.Fatalf("a child unlinks: %d", rec.Code)
	}
	if rec := do(h, "DELETE", sb+"/"+st.Id, rt1.Token, nil); rec.Code != 204 {
		t.Fatalf("remove the store: %d", rec.Code)
	}
	rec = do(h, "GET", tb+"/aisles", rt1.Token, nil)
	ag = AisleGrouping{}
	read(rec.Body.Bytes(), &ag)
	if rec.Code != 200 || len(ag.Groups) != 0 {
		t.Fatalf("a removed store leaves the list plain: %d %s", rec.Code, rec.Body.String())
	}
}
