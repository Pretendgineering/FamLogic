package meals

import (
	"errors"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/pantry"
	"github.com/pretendgineering/famlogic/server/internal/recipes"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

func q(f float64) *float64 { return &f }

func newRecipe(t *testing.T, f *fx, title string, servings int, flour float64) recipes.Recipe {
	t.Helper()
	r, err := f.rc.Save(t.Context(), f.robin, recipes.Input{Title: title, Servings: servings, Shared: true, Body: recipes.Body{
		Ingredients: []recipes.Ingredient{{Name: "Flour", Quantity: q(flour), Unit: "g"}, {Name: "Salt", ToTaste: true}},
		Steps:       []string{"Mix."},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestMovingADinnerLeavesNoDuplicateIngredients(t *testing.T) {
	f, ctx := newFx(t)
	r := newRecipe(t, f, "Bread", 2, 200)
	e, err := f.c.Plan(ctx, f.robin, Input{Day: "2026-12-22", Slot: "Dinner", RecipeID: r.ID, Servings: 4})
	if err != nil {
		t.Fatal(err)
	}
	before, _ := f.c.Preview(ctx, f.robin, "2026-12-21", 7)
	if len(before) != 2 || *before[0].Quantity != 400 {
		t.Fatalf("flour scaled to the planned servings: %+v", before)
	}
	if _, err := f.c.Move(ctx, f.robin, e.ID, "2026-12-24", "Dinner"); err != nil {
		t.Fatal(err)
	}
	after, _ := f.c.Preview(ctx, f.robin, "2026-12-21", 7)
	if len(after) != 2 || *after[0].Quantity != 400 {
		t.Fatalf("after the move nothing is added twice: %+v", after)
	}
	week, _ := f.c.Week(ctx, f.robin, "2026-12-21", 3)
	if len(week) != 0 {
		t.Fatalf("the old days no longer show the meal: %+v", week)
	}
}

func TestARecipeEditNeverChangesAPlannedMealUntilAskedAndLeftoversAddNothing(t *testing.T) {
	f, ctx := newFx(t)
	r := newRecipe(t, f, "Bread", 2, 200)
	e, _ := f.c.Plan(ctx, f.robin, Input{Day: "2026-12-22", Slot: "Dinner", RecipeID: r.ID})
	if _, err := f.c.Plan(ctx, f.robin, Input{Day: "2026-12-23", Slot: "Lunch", Title: "Leftover bread", LeftoverOf: e.ID, Servings: 2}); err != nil {
		t.Fatal(err)
	}
	rev2, err := f.rc.Save(ctx, f.robin, recipes.Input{ID: r.ID, Title: "Bread", Servings: 2, Shared: true, Body: recipes.Body{
		Ingredients: []recipes.Ingredient{{Name: "Flour", Quantity: q(300), Unit: "g"}}, Steps: []string{"Mix."}}})
	if err != nil || rev2.Rev != 2 {
		t.Fatalf("second revision: %v", err)
	}
	week, _ := f.c.Week(ctx, f.robin, "2026-12-22", 1)
	if week[0].RecipeRev != 1 || week[0].NewerRev != 2 {
		t.Fatalf("the plan still pins revision 1 and says a newer one exists: %+v", week[0])
	}
	pv, _ := f.c.Preview(ctx, f.robin, "2026-12-21", 7)
	if *pv[0].Quantity != 200 || len(pv[0].Meals) != 1 {
		t.Fatalf("revision 1 amounts, and the leftover added nothing: %+v", pv)
	}
	if _, err := f.c.UseLatestRecipe(ctx, f.robin, e.ID); err != nil {
		t.Fatal(err)
	}
	pv, _ = f.c.Preview(ctx, f.robin, "2026-12-21", 7)
	if *pv[0].Quantity != 300 {
		t.Fatalf("after the deliberate update: %+v", pv)
	}
}

func TestSlotsCooksAndPermissions(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.c.Plan(ctx, f.casey, Input{Day: "2026-12-22", Slot: "Dinner", Title: "Soup", Servings: 2}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child may only view: %v", err)
	}
	e, err := f.c.Plan(ctx, f.robin, Input{Day: "2026-12-22", Slot: "Dinner", Title: "Soup", Servings: 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Plan(ctx, f.robin, Input{Day: "2026-12-22", Slot: "Elevenses", Title: "Tea", Servings: 2}); !errors.Is(err, ErrBad) {
		t.Fatalf("an unknown slot is refused: %v", err)
	}
	if _, err := f.c.SetSlots(ctx, f.robin, []string{"Breakfast", "Elevenses", "Dinner"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Plan(ctx, f.robin, Input{Day: "2026-12-22", Slot: "Elevenses", Title: "Tea", Servings: 2}); err != nil {
		t.Fatalf("a configured slot works: %v", err)
	}
	if _, err := f.c.SetSlots(ctx, f.robin, []string{"A", "a"}); !errors.Is(err, ErrBad) {
		t.Fatalf("duplicate slot names are refused: %v", err)
	}
	if _, err := f.c.AssignCook(ctx, f.casey, e.ID, f.caseyMem); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child cannot assign cooks: %v", err)
	}
	got, err := f.c.AssignCook(ctx, f.robin, e.ID, f.caseyMem)
	if err != nil || got.CookID != f.caseyMem {
		t.Fatalf("cook assigned: %+v %v", got, err)
	}
	if list, err := f.c.Week(ctx, f.casey, "2026-12-22", 1); err != nil || len(list) != 2 {
		t.Fatalf("a child sees the plan read-only: %+v %v", list, err)
	}
	if err := f.c.Remove(ctx, f.casey, e.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child cannot remove: %v", err)
	}
	if err := f.c.Remove(ctx, f.robin, e.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Get(ctx, f.robin, e.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("removed: %v", err)
	}
}

func TestSendToChecklistAddsEachIngredientOnceAndOnlyWhatIsShort(t *testing.T) {
	f, ctx := newFx(t)
	tk := &tasks.Service{DB: f.db, Records: f.rs, Allow: f.c.Allow, Now: func() time.Time { return *f.now }}
	stock := &pantry.Service{DB: f.db, Allow: f.c.Allow, Clock: func() time.Time { return *f.now }}
	f.c.Lists, f.c.Stock = tk, stock
	list, err := tk.Create(ctx, f.robin, tasks.CreateInput{Title: "Shop", Items: []string{"Eggs"}, ChangeID: "c1"})
	if err != nil || list.Kind != tasks.KindChecklist {
		t.Fatalf("a checklist: %+v %v", list, err)
	}
	r := newRecipe(t, f, "Bread", 2, 200)
	e, _ := f.c.Plan(ctx, f.robin, Input{Day: "2026-12-22", Slot: "Dinner", RecipeID: r.ID, Servings: 2})
	added, skipped, err := f.c.SendToChecklist(ctx, f.robin, list.ID, "2026-12-21", 7, false)
	if err != nil || added != 2 || skipped != 0 {
		t.Fatalf("both lines go once: %d %d %v", added, skipped, err)
	}
	if _, err := f.c.Move(ctx, f.robin, e.ID, "2026-12-24", "Dinner"); err != nil {
		t.Fatal(err)
	}
	added, skipped, _ = f.c.SendToChecklist(ctx, f.robin, list.ID, "2026-12-21", 7, false)
	if added != 0 || skipped != 2 {
		t.Fatalf("after moving the meal, sending again adds nothing: %d %d", added, skipped)
	}
	got, _ := tk.Get(ctx, f.robin, list.ID)
	if len(got.Items) != 3 || got.Items[1].Text != "200 g Flour" {
		t.Fatalf("the checklist keeps Eggs and gains the lines: %+v", got.Items)
	}
	// With flour in the pantry, only salt is short.
	list2, _ := tk.Create(ctx, f.robin, tasks.CreateInput{Title: "Shop 2", Items: []string{"Milk"}, ChangeID: "c2"})
	if _, err := stock.ConfirmPurchase(ctx, f.robin, []pantry.Purchase{{Name: "Flour", Quantity: 500, Unit: "g"}}); err != nil {
		t.Fatal(err)
	}
	added, _, err = f.c.SendToChecklist(ctx, f.robin, list2.ID, "2026-12-21", 7, true)
	got2, _ := tk.Get(ctx, f.robin, list2.ID)
	if err != nil || added != 1 || got2.Items[1].Text != "Salt, to taste" {
		t.Fatalf("flour is covered by the pantry: %d %+v %v", added, got2.Items, err)
	}
	items, _ := stock.Items(ctx, f.robin)
	if items[0].Quantity != 500 {
		t.Fatalf("sending to a list never changes stock: %+v", items)
	}
}
