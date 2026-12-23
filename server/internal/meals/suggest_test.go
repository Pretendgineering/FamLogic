package meals

import "testing"

// Suggestions come from the plan's history: most often first, nothing planned in the last ten
// days or already coming up, leftovers not counted, and only what the person may see.
func TestSuggestionsFromHistory(t *testing.T) {
	f, ctx := newFx(t)
	plan := func(day, title string) {
		t.Helper()
		if _, err := f.c.Plan(ctx, f.robin, Input{Day: day, Slot: "Dinner", Title: title, Servings: 4}); err != nil {
			t.Fatal(err)
		}
	}
	plan("2026-11-02", "Tacos")
	plan("2026-11-09", "Tacos")
	plan("2026-11-16", "Tacos")
	plan("2026-11-10", "Pasta")
	plan("2026-11-23", "Pasta")
	plan("2026-11-12", "Soup")
	plan("2026-12-18", "Curry") // within the ten days before the 24th
	plan("2026-12-26", "Pizza") // already coming up
	plan("2026-12-01", "Roast")
	if _, err := f.c.Plan(ctx, f.robin, Input{Day: "2026-12-02", Slot: "Lunch", Title: "Tacos", LeftoverOf: "x", Servings: 2}); err == nil {
		// a leftover of nothing is refused or ignored; either way it must not count below
		_ = err
	}
	got, err := f.c.Suggestions(ctx, f.robin, "2026-12-24", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, g := range got {
		titles = append(titles, g.Title)
	}
	want := []string{"Tacos", "Pasta", "Soup", "Roast"} // ties: longest since last planned first
	if len(titles) != len(want) {
		t.Fatalf("got %v want %v", titles, want)
	}
	for i := range want {
		if titles[i] != want[i] {
			t.Fatalf("got %v want %v", titles, want)
		}
	}
	if got[0].Times != 3 || got[0].LastPlanned != "2026-11-16" {
		t.Fatalf("tally: %+v", got[0])
	}
	// Planned the day itself: leave it out. A child may see the plan but suggestions need only view.
	plan("2026-12-24", "Tacos")
	got, _ = f.c.Suggestions(ctx, f.robin, "2026-12-24", 0, 0)
	for _, g := range got {
		if g.Title == "Tacos" {
			t.Fatalf("a meal already planned that day was suggested: %+v", got)
		}
	}
	if _, err := f.c.Suggestions(ctx, f.robin, "tomorrow", 0, 0); err == nil {
		t.Fatal("a bad day was accepted")
	}
	if l, err := f.c.Suggestions(ctx, f.robin, "2026-12-24", 0, 2); err != nil || len(l) != 2 {
		t.Fatalf("limit: %v %v", l, err)
	}
}
