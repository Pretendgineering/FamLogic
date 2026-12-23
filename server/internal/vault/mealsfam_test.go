package vault

import (
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/meals"
	"github.com/pretendgineering/famlogic/server/internal/recipes"
)

// DATA-01: the meal plan is written a week a note, and an edit to a note
// changes nothing; the plan is rewritten from the app.
func TestMealWeekNoteIsReadOnly(t *testing.T) {
	f, ctx := newFx(t)
	rs := &recipes.Service{DB: f.db, Allow: f.allow}
	ms := &meals.Service{DB: f.db, Allow: f.allow, Recipes: rs, Clock: func() time.Time { return *f.now }}
	f.e.Families = append(f.e.Families, &MealWeeks{Service: ms})
	if err := f.e.SetEditor(ctx, f.group, "acc_robin"); err != nil {
		t.Fatal(err)
	}
	// 2027-01-06 is a Wednesday, so its week starts on Monday 2027-01-04.
	if _, err := ms.Plan(ctx, f.jules, meals.Input{Day: "2027-01-06", Slot: "Dinner", Title: "Cedar pancakes", Servings: 4}); err != nil {
		t.Fatal(err)
	}
	if _, err := ms.Plan(ctx, f.jules, meals.Input{Day: "2027-01-11", Slot: "Lunch", Title: "Soup", Servings: 2}); err != nil {
		t.Fatal(err)
	}
	f.sync(t)
	a := read(t, f.path("Meals", "Week of 2027-01-04.md"))
	if !strings.Contains(a, "type: meal_week") || !strings.Contains(a, "## Wednesday 2027-01-06") || !strings.Contains(a, "- Dinner: Cedar pancakes (serves 4)") || strings.Contains(a, "Soup") {
		t.Fatalf("the first week:\n%s", a)
	}
	if b := read(t, f.path("Meals", "Week of 2027-01-11.md")); !strings.Contains(b, "- Lunch: Soup") {
		t.Fatalf("the second week:\n%s", b)
	}
	p := f.path("Meals", "Week of 2027-01-04.md")
	edit(t, p, func(s string) string { return strings.Replace(s, "Cedar pancakes", "Pizza", 1) })
	f.sync(t)
	got, _ := ms.Week(ctx, f.jules, "2027-01-04", 7)
	if len(got) != 1 || got[0].Title != "Cedar pancakes" {
		t.Fatalf("the plan after the edit: %+v", got)
	}
	if rep := f.sync(t); rep != (Report{}) {
		t.Fatalf("a settled pass did %+v", rep)
	}
}
