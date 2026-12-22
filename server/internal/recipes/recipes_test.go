package recipes

import (
	"errors"
	"testing"
)

func q(f float64) *float64 { return &f }

func pasta() Input {
	return Input{Title: "Pasta", Servings: 2, Shared: true, Body: Body{
		Ingredients: []Ingredient{{Name: "Pasta", Quantity: q(200), Unit: "g"}, {Name: "Salt", ToTaste: true}, {Name: "Pepper", Quantity: q(1), Unit: "pinch", ToTaste: true}},
		Steps:       []string{"Boil the water for 10 minutes at 100 C."},
	}}
}

func TestScalingChangesOnlyNumbersAndNeverTheOriginal(t *testing.T) {
	f, ctx := newFx(t)
	r, err := f.c.Save(ctx, f.robin, pasta())
	if err != nil {
		t.Fatal(err)
	}
	sc, err := f.c.Scaled(ctx, f.robin, r.ID, 0, 4)
	if err != nil {
		t.Fatal(err)
	}
	if *sc[0].Quantity != 400 || sc[1].Quantity != nil || *sc[2].Quantity != 1 {
		t.Fatalf("only the numeric amount scales; to-taste lines stay: %+v", sc)
	}
	again, _ := f.c.Get(ctx, f.robin, r.ID, 0)
	if *again.Ingredients[0].Quantity != 200 || again.Steps[0] != r.Steps[0] {
		t.Fatalf("the saved original must not change: %+v", again)
	}
}

func TestEditingMakesANewRevisionAndAPinnedOneStaysPut(t *testing.T) {
	f, ctx := newFx(t)
	r, _ := f.c.Save(ctx, f.robin, pasta())
	in := pasta()
	in.ID = r.ID
	in.Ingredients[0].Quantity = q(300)
	r2, err := f.c.Save(ctx, f.jules, in) // another adult edits a group recipe
	if err != nil {
		t.Fatal(err)
	}
	if r2.Rev != 2 || r2.LatestRev != 2 {
		t.Fatalf("a new revision: %+v", r2)
	}
	pinned, _ := f.c.Get(ctx, f.robin, r.ID, 1)
	if *pinned.Ingredients[0].Quantity != 200 || pinned.LatestRev != 2 {
		t.Fatalf("revision 1 stays as planned and says a newer one exists: %+v", pinned)
	}
}

func TestPrivacyAndPermissions(t *testing.T) {
	f, ctx := newFx(t)
	mine := pasta()
	mine.Shared = false
	priv, err := f.c.Save(ctx, f.robin, mine)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Get(ctx, f.jules, priv.ID, 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a private recipe is hidden: %v", err)
	}
	if _, err := f.c.Save(ctx, f.casey, pasta()); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a younger child may only view: %v", err)
	}
	shared, _ := f.c.Save(ctx, f.robin, pasta())
	list, err := f.c.List(ctx, f.casey)
	if err != nil || len(list) != 1 || list[0].ID != shared.ID || list[0].CanEdit {
		t.Fatalf("a child sees only the group recipe, read-only: %+v %v", list, err)
	}
	bad := pasta()
	bad.Ingredients = append(bad.Ingredients, Ingredient{Name: "", Quantity: q(1)})
	if _, err := f.c.Save(ctx, f.robin, bad); !errors.Is(err, ErrBad) {
		t.Fatalf("an ingredient with no name is refused: %v", err)
	}
	if err := f.c.Retire(ctx, f.casey, shared.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child cannot retire it: %v", err)
	}
	if err := f.c.Retire(ctx, f.robin, shared.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Get(ctx, f.robin, shared.ID, 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("retired: %v", err)
	}
}
