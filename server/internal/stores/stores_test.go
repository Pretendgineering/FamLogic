package stores

import (
	"errors"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

// A checklist shown by a store's aisle order: items group by aisle, unknown items last under Other,
// and nothing about the checklist itself changes.
func TestAChecklistShowsByAStoresAisleOrderWithoutChangingTheList(t *testing.T) {
	f, ctx := newFx(t)
	tk := &tasks.Service{DB: f.db, Records: f.rs, Allow: f.c.Allow, Now: func() time.Time { return *f.now }}
	f.c.Lists = tk
	list, err := tk.Create(ctx, f.robin, tasks.CreateInput{Title: "Shop", Items: []string{"2 l Milk", "Olive oil", "Tomatoes", "Batteries", "Oil filter"}, ChangeID: "c1"})
	if err != nil {
		t.Fatal(err)
	}
	// A younger child cannot add a store; an adult can, and a duplicate name is refused.
	if _, err := f.c.Add(ctx, f.casey, "Corner Market"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a younger child adds a store: %v", err)
	}
	st, err := f.c.Add(ctx, f.robin, "Corner Market")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Add(ctx, f.robin, "corner market"); !errors.Is(err, ErrBad) {
		t.Fatalf("the same store twice: %v", err)
	}
	if st, err = f.c.Update(ctx, f.robin, st.ID, "Corner Market", []string{"Produce", "Dairy", "Tins and oils"}); err != nil || len(st.Aisles) != 3 {
		t.Fatalf("set the aisles: %+v %v", st, err)
	}
	if _, err := f.c.Update(ctx, f.robin, st.ID, "Corner Market", []string{"Produce", "other"}); !errors.Is(err, ErrBad) {
		t.Fatalf("an aisle named Other: %v", err)
	}
	// An item can only go in an aisle the store has.
	if _, err := f.c.SetItem(ctx, f.robin, st.ID, "milk", "Frozen"); !errors.Is(err, ErrBad) {
		t.Fatalf("an aisle the store does not have: %v", err)
	}
	for _, x := range [][2]string{{"milk", "Dairy"}, {"oil", "Tins and oils"}, {"olive oil", "Tins and oils"}, {"tomatoes", "Produce"}} {
		if _, err := f.c.SetItem(ctx, f.robin, st.ID, x[0], x[1]); err != nil {
			t.Fatal(err)
		}
	}
	// With no store linked the list shows as it always did: nothing to group.
	if g, err := f.c.Grouped(ctx, f.robin, list.ID); err != nil || len(g.Groups) != 0 || g.StoreID != "" {
		t.Fatalf("no store linked: %+v %v", g, err)
	}
	g, err := f.c.Link(ctx, f.robin, list.ID, st.ID)
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	byAisle := map[string]int{}
	for _, gr := range g.Groups {
		order = append(order, gr.Aisle)
		byAisle[gr.Aisle] = len(gr.ItemIDs)
	}
	if len(order) != 4 || order[0] != "Produce" || order[1] != "Dairy" || order[2] != "Tins and oils" || order[3] != Other {
		t.Fatalf("aisle order, Other last: %v", order)
	}
	// "Oil filter" contains the remembered "oil", so it lands with the oils: a remembered name is a name match only.
	if byAisle["Produce"] != 1 || byAisle["Dairy"] != 1 || byAisle["Tins and oils"] != 2 || byAisle[Other] != 1 {
		t.Fatalf("items by aisle: %v", byAisle)
	}
	// The checklist itself is untouched.
	after, _ := tk.Get(ctx, f.robin, list.ID)
	if len(after.Items) != 5 || after.Items[0].Text != "2 l Milk" || after.Revision != list.Revision {
		t.Fatalf("the list is unchanged: %+v", after)
	}
	// Dropping an aisle forgets what was remembered there, and those items go to Other.
	if _, err := f.c.Update(ctx, f.robin, st.ID, "Corner Market", []string{"Produce", "Dairy"}); err != nil {
		t.Fatal(err)
	}
	g, _ = f.c.Grouped(ctx, f.robin, list.ID)
	if last := g.Groups[len(g.Groups)-1]; last.Aisle != Other || len(last.ItemIDs) != 3 {
		t.Fatalf("a dropped aisle's items fall to Other: %+v", g)
	}
	// Someone who cannot read the list is told it is not found, and unlinking restores the plain list.
	if _, err := f.c.Grouped(ctx, f.casey, list.ID); err == nil {
		t.Fatalf("a younger child reading a private list")
	}
	if g, err = f.c.Link(ctx, f.robin, list.ID, ""); err != nil || len(g.Groups) != 0 {
		t.Fatalf("unlink: %+v %v", g, err)
	}
	if err := f.c.Remove(ctx, f.casey, st.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a younger child removes a store: %v", err)
	}
	if err := f.c.Remove(ctx, f.robin, st.ID); err != nil {
		t.Fatal(err)
	}
}
