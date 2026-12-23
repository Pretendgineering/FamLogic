package vault

import (
	"strings"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/recipes"
)

// DATA-01: a shared recipe is a note; writing under "## Notes" saves a new
// revision with the notes changed, and a rewritten ingredient or a forged
// servings count changes nothing. A private recipe is never mirrored.
func TestRecipeNoteTakesNotesOnly(t *testing.T) {
	f, ctx := newFx(t)
	rs := &recipes.Service{DB: f.db, Allow: f.allow}
	f.e.Families = append(f.e.Families, &Recipes{Service: rs})
	if err := f.e.SetEditor(ctx, f.group, "acc_robin"); err != nil {
		t.Fatal(err)
	}
	two := 2.0
	rc, err := rs.Save(ctx, f.jules, recipes.Input{Title: "Cedar pancakes", Servings: 4, Shared: true,
		Body: recipes.Body{Ingredients: []recipes.Ingredient{{Name: "flour", Quantity: &two, Unit: "cups"}, {Name: "salt", ToTaste: true}}, Steps: []string{"Mix.", "Fry."}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rs.Save(ctx, f.jules, recipes.Input{Title: "Jules private stew", Servings: 2, Body: recipes.Body{}}); err != nil {
		t.Fatal(err)
	}
	f.sync(t)
	p := f.path("Recipes", "Cedar pancakes.md")
	note := read(t, p)
	if !strings.Contains(note, "type: recipe") || !strings.Contains(note, "- 2 cups flour") || !strings.Contains(note, "- salt (to taste)") || !strings.Contains(note, "1. Mix.") || !strings.HasSuffix(strings.TrimSpace(note), "## Notes") {
		t.Fatalf("the note:\n%s", note)
	}
	if strings.Contains(note, "private stew") {
		t.Fatal("a private recipe was mirrored")
	}
	edit(t, p, func(s string) string {
		s = strings.Replace(s, "servings: 4", "servings: 40", 1)
		s = strings.Replace(s, "- 2 cups flour", "- 200 cups flour", 1)
		return strings.TrimRight(s, "\n") + "\n\nTry it with blueberries.\n"
	})
	if rep := f.sync(t); rep.Applied != 1 || rep.Flagged != 0 {
		t.Fatalf("pass: %+v", rep)
	}
	got, err := rs.Get(ctx, f.jules, rc.ID, 0)
	if err != nil || got.Notes != "Try it with blueberries." || got.Servings != 4 || *got.Ingredients[0].Quantity != 2 || got.Rev != 2 {
		t.Fatalf("recipe after the edit: %+v %v", got, err)
	}
	// The first revision is untouched, so a planned meal keeps what it was planned with.
	old, _ := rs.Get(ctx, f.jules, rc.ID, 1)
	if old.Notes != "" {
		t.Fatalf("revision 1 changed: %q", old.Notes)
	}
	if rep := f.sync(t); rep != (Report{}) {
		t.Fatalf("a settled pass did %+v", rep)
	}
}
