package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/meals"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/recipes"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func TestMealsAPI(t *testing.T) {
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
	ml := &meals.Service{DB: db, Allow: allow, Clock: now, Recipes: rc}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Recipes: rc, Meals: ml})
	_, _ = svc.Login(ctx, "Jules", pw, "phone", "web")
	rt1, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	ct, _ := svc.Login(ctx, "Casey", pw, "phone", "web")
	rg := "/v1/groups/" + cedar.GroupID + "/recipes"
	g := "/v1/groups/" + cedar.GroupID + "/meals"
	read := func(b []byte, v any) { _ = json.Unmarshal(b, v) }
	var rec1 Recipe
	rec := do(h, "POST", rg, rt1.Token, map[string]any{"title": "Bread", "servings": 2, "shared": true, "steps": []string{"Mix."}, "ingredients": []map[string]any{{"name": "Flour", "quantity": 200, "unit": "g"}}})
	read(rec.Body.Bytes(), &rec1)
	if rec1.Id == "" {
		t.Fatalf("recipe: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", g, "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	if rec := do(h, "POST", g, ct.Token, map[string]any{"day": "2026-12-22", "slot": "Dinner", "title": "Soup", "servings": 2}); rec.Code != 403 {
		t.Fatalf("a child planned a meal: %d", rec.Code)
	}
	var m Meal
	rec = do(h, "POST", g, rt1.Token, map[string]any{"day": "2026-12-22", "slot": "Dinner", "recipeId": rec1.Id, "servings": 4})
	read(rec.Body.Bytes(), &m)
	if rec.Code != 201 || m.RecipeRev == nil || *m.RecipeRev != 1 {
		t.Fatalf("plan: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "PATCH", g+"/"+m.Id, rt1.Token, map[string]any{"day": "2026-12-24"}); rec.Code != 400 {
		t.Fatalf("a move needs day and slot together: %d", rec.Code)
	}
	if rec := do(h, "PATCH", g+"/"+m.Id, rt1.Token, map[string]any{"day": "2026-12-24", "slot": "Dinner", "servings": 6}); rec.Code != 200 {
		t.Fatalf("move: %d %s", rec.Code, rec.Body.String())
	}
	var pv MealShoppingPreview
	rec = do(h, "GET", g+"/shopping-preview?from=2026-12-21&days=7", ct.Token, nil)
	read(rec.Body.Bytes(), &pv)
	if rec.Code != 200 || len(pv.Lines) != 1 || *pv.Lines[0].Quantity != 600 {
		t.Fatalf("preview scaled to 6 servings: %d %s", rec.Code, rec.Body.String())
	}
	// A swap on one meal: a child cannot record it, a bad ingredient is refused, and the preview buys the swap.
	if rec := do(h, "POST", g+"/"+m.Id+"/swaps", ct.Token, map[string]any{"insteadOf": "Flour", "use": "Rice flour"}); rec.Code != 403 {
		t.Fatalf("a child records a swap: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/"+m.Id+"/swaps", rt1.Token, map[string]any{"insteadOf": "Butter", "use": "Oil"}); rec.Code != 400 {
		t.Fatalf("an ingredient that is not in the recipe: %d", rec.Code)
	}
	var sm Meal
	rec = do(h, "POST", g+"/"+m.Id+"/swaps", rt1.Token, map[string]any{"insteadOf": "flour", "use": "Rice flour"})
	read(rec.Body.Bytes(), &sm)
	if rec.Code != 200 || sm.Swaps == nil || len(*sm.Swaps) != 1 || (*sm.Swaps)[0].Use != "Rice flour" {
		t.Fatalf("record a swap: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "GET", g+"/shopping-preview?from=2026-12-21&days=7", ct.Token, nil)
	pv = MealShoppingPreview{}
	read(rec.Body.Bytes(), &pv)
	if len(pv.Lines) != 1 || pv.Lines[0].Name != "Rice flour" || pv.Lines[0].SwappedFor == nil || *pv.Lines[0].SwappedFor != "Flour" || *pv.Lines[0].Quantity != 600 {
		t.Fatalf("the preview buys the swap: %s", rec.Body.String())
	}
	rec = do(h, "DELETE", g+"/"+m.Id+"/swaps?insteadOf=Flour", rt1.Token, nil)
	sm = Meal{}
	read(rec.Body.Bytes(), &sm)
	if rec.Code != 200 || (sm.Swaps != nil && len(*sm.Swaps) != 0) {
		t.Fatalf("clear the swap: %d %s", rec.Code, rec.Body.String())
	}
	var sg MealSuggestions
	rec = do(h, "GET", g+"/suggestions?day=2027-01-20", ct.Token, nil)
	read(rec.Body.Bytes(), &sg)
	if rec.Code != 200 || len(sg.Suggestions) != 1 || sg.Suggestions[0].Times != 1 || sg.Suggestions[0].LastPlanned != "2026-12-24" {
		t.Fatalf("suggestions: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", g+"/suggestions?day=2026-12-28", ct.Token, nil); rec.Code != 200 || len(sg.Suggestions) != 1 {
		t.Fatalf("suggestions near: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/suggestions?day=soon", ct.Token, nil); rec.Code != 400 {
		t.Fatalf("a bad day: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/"+m.Id, ct.Token, nil); rec.Code != 403 {
		t.Fatalf("a child removed a meal: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/"+m.Id, rt1.Token, nil); rec.Code != 204 {
		t.Fatalf("remove: %d", rec.Code)
	}
}
