package meals

import (
	"context"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/pantry"
	"github.com/pretendgineering/famlogic/server/internal/recipes"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

type dueStock struct{ due []string }

func (d dueStock) Shortages(context.Context, records.Actor, []pantry.Need) ([]pantry.Short, error) {
	return nil, nil
}
func (d dueStock) DueSoon(context.Context, records.Actor, int) ([]string, error) { return d.due, nil }

// Recipes using food that is due soon are offered, the ones using the most first; names match as
// whole words; nothing is planned or changed.
func TestUseSoonOffersRecipesUsingFoodDueSoon(t *testing.T) {
	f, ctx := newFx(t)
	save := func(title string, names ...string) {
		t.Helper()
		if _, err := f.rc.Save(ctx, f.robin, recipesInput(title, names)); err != nil {
			t.Fatal(err)
		}
	}
	save("Pancakes", "Whole Milk", "Eggs", "Flour")
	save("Milkshake", "Milkshake powder")
	save("Omelette", "Eggs", "Salt")
	save("Bread", "Flour")
	if _, err := f.c.UseSoon(ctx, f.robin, 0); err != ErrNotFound {
		t.Fatalf("no pantry: %v", err)
	}
	f.c.Stock = dueStock{due: []string{"milk", "eggs"}}
	got, err := f.c.UseSoon(ctx, f.robin, 0)
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v %v", got, err)
	}
	if got[0].Title != "Pancakes" || len(got[0].Uses) != 2 || got[1].Title != "Omelette" || len(got[1].Uses) != 1 {
		t.Fatalf("order or uses: %+v", got)
	}
	f.c.Stock = dueStock{}
	if got, _ := f.c.UseSoon(ctx, f.robin, 0); len(got) != 0 {
		t.Fatalf("nothing due: %+v", got)
	}
}

func recipesInput(title string, names []string) recipes.Input {
	var ing []recipes.Ingredient
	for _, n := range names {
		ing = append(ing, recipes.Ingredient{Name: n})
	}
	return recipes.Input{Title: title, Servings: 2, Shared: true, Body: recipes.Body{Ingredients: ing, Steps: []string{"Cook."}}}
}
