package main

import (
	"testing"
)

// A list each person does: one list, each person's own ticks, points to each once.
func TestListEachPerson(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "tasks": true}, "setupDone": true})
	e.cookie = nil
	_, l := e.status("POST", "/api/lists", f.mom, map[string]any{"title": "Camp", "who": []string{f.kidID, f.teenID}})
	id := l["id"].(string)
	_, l = e.status("POST", "/api/lists/"+id+"/items", f.mom, map[string]any{"text": "Sleeping bag", "points": 3})
	item := l["items"].([]any)[0].(map[string]any)["id"].(string)
	if st, out := e.status("PUT", "/api/lists/"+id+"/each", f.kid, map[string]any{"each": true}); st != 403 {
		t.Fatalf("a child switched it: %d %v", st, out)
	}
	if st, out := e.status("PUT", "/api/lists/"+id+"/each", f.mom, map[string]any{"each": true}); st != 200 || out["each"] != true {
		t.Fatalf("each: %d %v", st, out)
	}
	stars := func(id string) float64 {
		e.app.store.mu.RLock()
		defer e.app.store.mu.RUnlock()
		return float64(e.app.store.d.Members[id].Stars)
	}
	k0, t0 := stars(f.kidID), stars(f.teenID)
	done := func(tok string) bool {
		_, out := e.status("GET", "/api/lists", tok, nil)
		for _, x := range out["lists"].([]any) {
			if x.(map[string]any)["id"] == id {
				return x.(map[string]any)["items"].([]any)[0].(map[string]any)["done"] == true
			}
		}
		t.Fatalf("no list")
		return false
	}
	path := "/api/lists/" + id + "/items/" + item
	if st, _ := e.status("PATCH", path, f.teen, map[string]any{"done": true}); st != 200 {
		t.Fatalf("teen tick: %d", st)
	}
	if !done(f.teen) || done(f.kid) {
		t.Fatalf("each's own ticks: teen %v kid %v", done(f.teen), done(f.kid))
	}
	e.status("PATCH", path, f.teen, map[string]any{"done": true}) // again: nothing more
	if got := stars(f.teenID) - t0; got != 3 {
		t.Fatalf("teen points: %v", got)
	}
	// A grown-up ticks for the younger child.
	if st, _ := e.status("PATCH", path, f.mom, map[string]any{"done": true, "for": f.kidID}); st != 200 {
		t.Fatalf("mom for kid: %d", st)
	}
	if !done(f.kid) || !done(f.mom) || stars(f.kidID)-k0 != 3 {
		t.Fatalf("everyone done: kid %v mom %v kid pts %v", done(f.kid), done(f.mom), stars(f.kidID)-k0)
	}
	// Taking the tick back takes the points back.
	e.status("PATCH", path, f.teen, map[string]any{"done": false})
	if done(f.teen) || !done(f.kid) || stars(f.teenID) != t0 {
		t.Fatalf("untick: teen %v kid %v pts %v", done(f.teen), done(f.kid), stars(f.teenID)-t0)
	}
	// A child can't tick for another.
	if st, _ := e.status("PATCH", path, f.teen, map[string]any{"done": true, "for": f.kidID}); st != 403 {
		t.Fatalf("teen for kid: %d", st)
	}
}
