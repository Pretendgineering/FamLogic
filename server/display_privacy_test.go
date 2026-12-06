package main

import (
	"net/http"
	"strings"
	"testing"
)

// A family display (TV, wall tablet) shows only the family's things: never a list, chore or
// routine for one person (Dad's own To-Do, a list just for Dad), and it can't tick or add to them
// either, whatever it asks the API directly.
func TestDisplaySeesOnlyFamilyThings(t *testing.T) {
	f := newDeleteFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "chat": true, "todos": true, "lists": true, "chores": true, "routines": true}, "setupDone": true})
	_, inv := e.do("POST", "/api/admin/invites", "", map[string]any{"name": "Kitchen TV", "access": "display"})
	e.cookie = nil
	_, out := e.do("POST", "/api/join", "", map[string]string{"code": inv["code"].(string), "name": "Kitchen TV"})
	tv := out["token"].(string)

	_, own := e.status("GET", "/api/lists", f.dad, nil) // makes Dad's own To-Do
	dadOwn := ""
	for _, l := range own["lists"].([]any) {
		if m := l.(map[string]any); m["personal"] == true {
			dadOwn = m["id"].(string)
		}
	}
	_, dadList := e.status("POST", "/api/lists", f.dad, map[string]any{"title": "Dad's errands", "kind": "todos", "who": []string{f.dadID}})
	_, famList := e.status("POST", "/api/lists", f.dad, map[string]any{"title": "Groceries", "kind": "todos"})
	firstItem := func(l map[string]any) string { return l["items"].([]any)[0].(map[string]any)["id"].(string) }
	_, l1 := e.status("POST", "/api/lists/"+dadOwn+"/items", f.dad, map[string]any{"text": "Private thing"})
	_, l2 := e.status("POST", "/api/lists/"+dadList["id"].(string)+"/items", f.dad, map[string]any{"text": "Errand"})
	_, l3 := e.status("POST", "/api/lists/"+famList["id"].(string)+"/items", f.dad, map[string]any{"text": "Milk"})
	// On the family's list, an item tagged to Dad alone is his, not the house's.
	_, l4 := e.status("POST", "/api/lists/"+famList["id"].(string)+"/items", f.mom, map[string]any{"text": "Dad's razor blades", "who": f.dadID})
	dadItem := ""
	for _, it := range l4["items"].([]any) {
		if m := it.(map[string]any); m["text"] == "Dad's razor blades" {
			dadItem = m["id"].(string)
		}
	}
	if dadItem == "" {
		t.Fatalf("tagged item: %v", l4)
	}
	_, dadChore := e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Dad's chore", "who": []string{f.dadID}})
	e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Family chore"})
	_, dadRoutine := e.status("POST", "/api/routines", f.mom, map[string]any{"title": "Dad's routine", "who": []string{f.dadID}, "items": []string{"Stretch"}})
	e.status("POST", "/api/routines", f.mom, map[string]any{"title": "House routine", "items": []string{"Lights off"}})

	body := func(path string) string {
		st, out := e.status("GET", path, tv, nil)
		if st != 200 {
			t.Fatalf("TV GET %s: %d", path, st)
		}
		return asJSON(out)
	}
	for _, path := range []string{"/api/lists", "/api/chores", "/api/routines", "/api/display/board"} {
		got := body(path)
		for _, private := range []string{"Private thing", "Dad's errands", "Errand", "Dad's chore", "Dad's routine", "razor blades"} {
			if strings.Contains(got, private) {
				t.Errorf("TV %s shows %q", path, private)
			}
		}
	}
	if got := body("/api/lists"); !strings.Contains(got, "Groceries") || !strings.Contains(got, "Milk") {
		t.Errorf("TV lists lost the family's: %s", got)
	}
	if got := body("/api/chores"); !strings.Contains(got, "Family chore") {
		t.Errorf("TV chores lost the family's: %s", got)
	}
	if got := body("/api/routines"); !strings.Contains(got, "House routine") {
		t.Errorf("TV routines lost the family's: %s", got)
	}
	// Ticking straight on a person's list is refused too; the family's is fine.
	for _, c := range []struct {
		list, item string
		ok         bool
	}{{dadOwn, firstItem(l1), false}, {dadList["id"].(string), firstItem(l2), false}, {famList["id"].(string), firstItem(l3), true}, {famList["id"].(string), dadItem, false}} {
		st, _ := e.status("POST", "/api/lists/"+c.list+"/items/"+c.item, tv, map[string]any{"done": true})
		if (st == http.StatusOK) != c.ok {
			t.Errorf("TV ticking on %s: %d", c.list, st)
		}
	}
	if st, _ := e.status("POST", "/api/chores/"+dadChore["id"].(string)+"/done", tv, map[string]any{}); st == http.StatusOK {
		t.Error("TV ticked Dad's chore")
	}
	if st, _ := e.status("POST", "/api/chores/"+dadChore["id"].(string)+"/undo", tv, map[string]any{}); st == http.StatusOK {
		t.Error("TV undid Dad's chore")
	}
	item := dadRoutine["items"].([]any)[0].(map[string]any)["id"].(string)
	if st, _ := e.status("POST", "/api/routines/"+dadRoutine["id"].(string)+"/items/"+item, tv, map[string]any{"done": true}); st == http.StatusOK {
		t.Error("TV ticked Dad's routine")
	}
}
