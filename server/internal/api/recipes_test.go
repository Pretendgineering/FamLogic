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
	"github.com/pretendgineering/famlogic/server/internal/recipes"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func TestRecipesAPI(t *testing.T) {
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
	rc := &recipes.Service{DB: db, Allow: allow, Clock: now}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Recipes: rc})
	_, _ = svc.Login(ctx, "Jules", pw, "phone", "web")
	rt1, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	ct, _ := svc.Login(ctx, "Casey", pw, "phone", "web")
	g := "/v1/groups/" + cedar.GroupID + "/recipes"
	read := func(b []byte, v any) { _ = json.Unmarshal(b, v) }
	req := map[string]any{"title": "Pasta", "servings": 2, "shared": true, "steps": []string{"Boil."}, "ingredients": []map[string]any{{"name": "Pasta", "quantity": 200, "unit": "g"}, {"name": "Salt", "toTaste": true}}}
	if rec := do(h, "GET", g, "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	if rec := do(h, "POST", g, ct.Token, req); rec.Code != 403 {
		t.Fatalf("a child saved a recipe: %d", rec.Code)
	}
	var made Recipe
	rec := do(h, "POST", g, rt1.Token, req)
	read(rec.Body.Bytes(), &made)
	if rec.Code != 201 || made.Rev != 1 || len(made.Ingredients) != 2 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var sc ScaledIngredients
	rec = do(h, "GET", g+"/"+made.Id+"/scaled?servings=6", ct.Token, nil)
	read(rec.Body.Bytes(), &sc)
	if rec.Code != 200 || sc.Ingredients[0].Quantity == nil || *sc.Ingredients[0].Quantity != 600 || sc.Ingredients[1].Quantity != nil {
		t.Fatalf("scaled: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", g+"/"+made.Id+"/scaled?servings=0", ct.Token, nil); rec.Code != 400 {
		t.Fatalf("zero servings: %d", rec.Code)
	}
	req["title"] = "Pasta v2"
	var v2 Recipe
	rec = do(h, "PUT", g+"/"+made.Id, rt1.Token, req)
	read(rec.Body.Bytes(), &v2)
	if rec.Code != 200 || v2.Rev != 2 {
		t.Fatalf("revise: %d %s", rec.Code, rec.Body.String())
	}
	var old Recipe
	rec = do(h, "GET", g+"/"+made.Id+"?rev=1", ct.Token, nil)
	read(rec.Body.Bytes(), &old)
	if old.Title != "Pasta" || old.LatestRev != 2 {
		t.Fatalf("a pinned revision stays: %s", rec.Body.String())
	}
	if rec := do(h, "DELETE", g+"/"+made.Id, ct.Token, nil); rec.Code != 403 {
		t.Fatalf("a child retired it: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/"+made.Id, rt1.Token, nil); rec.Code != 204 {
		t.Fatalf("retire: %d", rec.Code)
	}
}
