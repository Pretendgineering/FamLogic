package meals

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/pantry"
	"github.com/pretendgineering/famlogic/server/internal/recipes"
	"github.com/pretendgineering/famlogic/server/internal/records"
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

type fakeRota struct{ order []string }

func (r fakeRota) PreviewTurns(_ context.Context, _ records.Actor, _ string, dates []string) ([]string, error) {
	out := make([]string, 0, len(dates))
	for i := range dates {
		out = append(out, r.order[i%len(r.order)])
	}
	return out, nil
}

func TestCooksFollowTheLinkedRotationAndKeepHandChoices(t *testing.T) {
	f, ctx := newFx(t)
	f.c.Rotation = fakeRota{order: []string{f.robinMem, f.julesMem}}
	if _, err := f.c.FillCooks(ctx, f.robin, "2026-12-21", 7); !errors.Is(err, ErrBad) {
		t.Fatalf("filling before linking is refused: %v", err)
	}
	if err := f.c.LinkCookChore(ctx, f.casey, "chore1"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child links a rotation: %v", err)
	}
	if err := f.c.LinkCookChore(ctx, f.robin, "chore1"); err != nil {
		t.Fatal(err)
	}
	a, _ := f.c.Plan(ctx, f.robin, Input{Day: "2026-12-22", Slot: "Dinner", Title: "Soup", Servings: 4})
	b, _ := f.c.Plan(ctx, f.robin, Input{Day: "2026-12-23", Slot: "Dinner", Title: "Pasta", Servings: 4})
	c, _ := f.c.Plan(ctx, f.robin, Input{Day: "2026-12-24", Slot: "Dinner", Title: "Rice", Servings: 4})
	if _, err := f.c.AssignCook(ctx, f.robin, b.ID, f.caseyMem); err != nil {
		t.Fatal(err)
	}
	n, err := f.c.FillCooks(ctx, f.robin, "2026-12-21", 7)
	if err != nil || n != 2 {
		t.Fatalf("two meals had no cook: %d %v", n, err)
	}
	for id, want := range map[string]string{a.ID: f.robinMem, b.ID: f.caseyMem, c.ID: f.julesMem} {
		got, _ := f.c.entry(ctx, f.group, id)
		if got.CookID != want {
			t.Fatalf("meal %s cook %s, want %s", id, got.CookID, want)
		}
	}
}

func TestAPlannedMealCanHostAPollForTheGroupOnly(t *testing.T) {
	f, ctx := newFx(t)
	e, err := f.c.Plan(ctx, f.robin, Input{Day: "2026-12-22", Slot: "Dinner", Title: "Soup", Servings: 4})
	if err != nil {
		t.Fatal(err)
	}
	info, err := f.c.Host(ctx, f.casey, e.ID)
	if err != nil || info.Class != records.ClassShared || info.Audience.Kind != "everyone" || info.Owner != f.caseyMem {
		t.Fatalf("a member who can view the plan sees the host: %+v %v", info, err)
	}
	if _, err := f.c.Host(ctx, f.robin, "no-such-meal"); !errors.Is(err, records.ErrNotFound) {
		t.Fatalf("an unknown meal: %v", err)
	}
	other := records.Actor{AccountID: "someone-else", GroupID: "some-other-group"}
	if _, err := f.c.Host(ctx, other, e.ID); !errors.Is(err, records.ErrNotFound) {
		t.Fatalf("a stranger must not find the meal: %v", err)
	}
}

func TestAScreenSeesTheWeekWithoutRecipeLinksOrCooks(t *testing.T) {
	f, ctx := newFx(t)
	e, err := f.c.Plan(ctx, f.robin, Input{Day: "2026-12-22", Slot: "Dinner", Title: "Soup", Servings: 4})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.AssignCook(ctx, f.robin, e.ID, f.robinMem); err != nil {
		t.Fatal(err)
	}
	got, err := f.c.ScreenWeek(ctx, f.group, "2026-12-22", 7)
	if err != nil || len(got) != 1 || got[0].Title != "Soup" || got[0].Servings != 4 {
		t.Fatalf("a screen sees the plan: %+v %v", got, err)
	}
	if got[0].CookID != "" || got[0].RecipeID != "" {
		t.Fatalf("cooks and recipe links stay off the wall: %+v", got[0])
	}
	if _, err := f.c.ScreenWeek(ctx, f.group, "bad", 7); !errors.Is(err, ErrBad) {
		t.Fatalf("a bad day is refused: %v", err)
	}
	if other, _ := f.c.ScreenWeek(ctx, "grp_other", "2026-12-22", 7); len(other) != 0 {
		t.Fatalf("another group's plan is never shown: %+v", other)
	}
}

func TestWhatCanIMakeRanksRecipesByWhatThePantryCovers(t *testing.T) {
	f, ctx := newFx(t)
	stock := &pantry.Service{DB: f.db, Allow: f.c.Allow, Clock: func() time.Time { return *f.now }}
	f.c.Stock = stock
	r := newRecipe(t, f, "Bread", 2, 200)
	got, err := f.c.CanMake(ctx, f.robin, 0)
	if err != nil || len(got) != 1 || got[0].RecipeID != r.ID || len(got[0].Missing) != 2 || got[0].Total != 2 {
		t.Fatalf("an empty pantry misses both lines: %+v %v", got, err)
	}
	if _, err := stock.ConfirmPurchase(ctx, f.robin, []pantry.Purchase{{Name: "Flour", Quantity: 500, Unit: "g"}}); err != nil {
		t.Fatal(err)
	}
	got, _ = f.c.CanMake(ctx, f.robin, 0)
	if len(got[0].Missing) != 1 || got[0].Missing[0].Name != "Salt" {
		t.Fatalf("with flour only salt is missing: %+v", got[0].Missing)
	}
	// Doubling the servings doubles the flour: 400 g is still covered by 500 g, 1 kg would not be.
	got, _ = f.c.CanMake(ctx, f.robin, 4)
	if got[0].Servings != 4 || len(got[0].Missing) != 1 {
		t.Fatalf("400 g of flour is covered: %+v", got[0])
	}
	got, _ = f.c.CanMake(ctx, f.robin, 10)
	if len(got[0].Missing) != 2 {
		t.Fatalf("1 kg of flour is not covered by 500 g: %+v", got[0].Missing)
	}
	if _, err := f.c.CanMake(ctx, f.robin, 999); !errors.Is(err, ErrBad) {
		t.Fatalf("servings are checked: %v", err)
	}
}

// A swap on one meal changes that meal's shopping lines only: not the recipe, not another meal, and
// it survives moving the meal. A younger child cannot record one.
func TestASwapOnOneMealChangesOnlyThatMealsShoppingLines(t *testing.T) {
	f, ctx := newFx(t)
	r := newRecipe(t, f, "Bread", 2, 200)
	one, err := f.c.Plan(ctx, f.robin, Input{Day: "2026-12-22", Slot: "Dinner", RecipeID: r.ID, Servings: 2})
	if err != nil {
		t.Fatal(err)
	}
	two, err := f.c.Plan(ctx, f.robin, Input{Day: "2026-12-23", Slot: "Dinner", RecipeID: r.ID, Servings: 2})
	if err != nil {
		t.Fatal(err)
	}
	// An ingredient the recipe does not have, or an empty one, is refused.
	if _, err := f.c.SetSwap(ctx, f.robin, one.ID, "Butter", "Oil"); !errors.Is(err, ErrBad) {
		t.Fatalf("an ingredient that is not in the recipe: %v", err)
	}
	if _, err := f.c.SetSwap(ctx, f.robin, one.ID, "Flour", " "); !errors.Is(err, ErrBad) {
		t.Fatalf("nothing to use instead: %v", err)
	}
	if _, err := f.c.SetSwap(ctx, f.casey, one.ID, "Flour", "Rice flour"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a younger child records a swap: %v", err)
	}
	e, err := f.c.SetSwap(ctx, f.robin, one.ID, "flour", "Rice flour")
	if err != nil || len(e.Swaps) != 1 || e.Swaps[0].InsteadOf != "Flour" || e.Swaps[0].Use != "Rice flour" {
		t.Fatalf("record a swap: %+v %v", e, err)
	}
	pv, _ := f.c.Preview(ctx, f.robin, "2026-12-21", 7)
	var rice, flour *PreviewLine
	for i := range pv {
		switch pv[i].Name {
		case "Rice flour":
			rice = &pv[i]
		case "Flour":
			flour = &pv[i]
		}
	}
	if rice == nil || rice.SwappedFor != "Flour" || *rice.Quantity != 200 || len(rice.Meals) != 1 {
		t.Fatalf("the swapped meal buys the swap, with the amount unchanged: %+v", pv)
	}
	if flour == nil || *flour.Quantity != 200 || flour.SwappedFor != "" {
		t.Fatalf("the other meal still buys the recipe's own ingredient: %+v", pv)
	}
	// The recipe itself is untouched, and the swap follows the meal when it moves.
	got, _ := f.rc.Get(ctx, f.robin, r.ID, 0)
	if got.Ingredients[0].Name != "Flour" {
		t.Fatalf("the recipe is unchanged: %+v", got.Ingredients)
	}
	moved, _ := f.c.Move(ctx, f.robin, one.ID, "2026-12-24", "Dinner")
	if len(moved.Swaps) != 1 {
		t.Fatalf("the swap moves with the meal: %+v", moved)
	}
	// A second swap for the same ingredient replaces the first; clearing goes back to the recipe.
	e, _ = f.c.SetSwap(ctx, f.robin, one.ID, "Flour", "Oat flour")
	if len(e.Swaps) != 1 || e.Swaps[0].Use != "Oat flour" {
		t.Fatalf("replace: %+v", e.Swaps)
	}
	e, err = f.c.ClearSwap(ctx, f.robin, one.ID, "Flour")
	if err != nil || len(e.Swaps) != 0 {
		t.Fatalf("clear: %+v %v", e, err)
	}
	pv, _ = f.c.Preview(ctx, f.robin, "2026-12-21", 7)
	if len(pv) != 2 || pv[0].Name != "Flour" || *pv[0].Quantity != 400 {
		t.Fatalf("back to the recipe: %+v", pv)
	}
	_ = two
}
