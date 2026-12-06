package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Points on list items and a bonus for finishing a list: paid once, taken back when the tick is,
// set only by a parent. Links go with an item as plain http(s) addresses.
func TestListPointsAndLinks(t *testing.T) {
	f := newDeleteFamily(t)
	e := f.e
	e.cookie = nil
	stars := func() int { m, _ := e.app.store.MemberByID(f.teenID); return m.Stars }
	_, l := e.status("POST", "/api/lists", f.mom, map[string]any{"title": "Tidy room", "kind": "list", "who": []string{f.teenID}})
	id := l["id"].(string)
	base := "/api/lists/" + id
	if st, _ := e.status("PUT", base+"/points", f.teen, map[string]any{"points": 50}); st != http.StatusForbidden {
		t.Fatalf("the teen setting the list's points: %d", st)
	}
	if st, _ := e.status("POST", base+"/items", f.teen, map[string]any{"text": "Desk", "points": 9}); st != http.StatusForbidden {
		t.Fatalf("the teen giving an item points: %d", st)
	}
	if st, _ := e.status("POST", base+"/items", f.mom, map[string]any{"text": "Bad link", "url": "javascript:alert(1)"}); st != http.StatusBadRequest {
		t.Fatalf("a javascript: link: %d", st)
	}
	e.status("PUT", base+"/points", f.mom, map[string]any{"points": 10})
	e.status("POST", base+"/items", f.mom, map[string]any{"text": "Make the bed", "points": 3, "url": "https://example.com/how-to-make-a-bed"})
	_, got := e.status("POST", base+"/items", f.mom, map[string]any{"text": "Hoover the floor", "points": 2})
	items := got["items"].([]any)
	bed, floor := items[0].(map[string]any), items[1].(map[string]any)
	if bed["url"] != "https://example.com/how-to-make-a-bed" || bed["points"] != float64(3) || got["points"] != float64(10) {
		t.Fatalf("item/list: %v", got)
	}
	tick := func(item map[string]any, done bool) map[string]any {
		st, out := e.status("PATCH", base+"/items/"+item["id"].(string), f.teen, map[string]any{"done": done})
		if st != 200 {
			t.Fatalf("tick %v %v: %d %v", item["text"], done, st, out)
		}
		return out
	}
	start := stars()
	for _, c := range []struct {
		item map[string]any
		done bool
		want int
	}{
		{bed, true, 3}, {bed, true, 3}, // ticking it again pays nothing
		{bed, false, 0}, {bed, true, 3}, // taking it back takes them back; once more pays once more
		{floor, true, 3 + 2 + 10}, // the last one: its points and the list's bonus
		{floor, true, 15},
		{floor, false, 3}, // reopened: the bonus goes back too
		{floor, true, 15},
	} {
		out := tick(c.item, c.done)
		if got := stars() - start; got != c.want {
			t.Fatalf("after %v done=%v: %d points, want %d", c.item["text"], c.done, got, c.want)
		}
		// An item keeps its id while it's ticked and paid.
		found := false
		for _, it := range out["items"].([]any) {
			found = found || it.(map[string]any)["id"] == c.item["id"]
		}
		if !found {
			t.Fatalf("the item's id changed: %v", out["items"])
		}
	}
	// A parent can change an item's link and points without losing who earned them.
	_, out := e.status("PATCH", base+"/items/"+bed["id"].(string), f.mom, map[string]any{"url": "https://example.org/bed"})
	for _, it := range out["items"].([]any) { // an item's id follows its line
		if it := it.(map[string]any); it["text"] == "Make the bed" {
			bed = it
		}
	}
	tick(bed, false)
	if got := stars() - start; got != 15-3-10 {
		t.Fatalf("after changing the link and unticking: %d", got)
	}
	b, _ := os.ReadFile(filepath.Join(filepath.Dir(e.dataFile()), "vault", "Lists", "Tidy room.md"))
	if note := string(b); !strings.Contains(note, "🔗 https://example.org/bed ⭐ 3") || !strings.Contains(note, "points: 10") {
		t.Fatalf("note:\n%s", note)
	}
}

// "Make it a list": the item becomes a list of its own, for the same person, named after it,
// with its points as the list's bonus, and comes off its list. Only someone who may take it off.
func TestItemToList(t *testing.T) {
	f := newDeleteFamily(t)
	e := f.e
	e.cookie = nil
	_, l := e.status("POST", "/api/lists", f.mom, map[string]any{"title": "Weekend jobs", "kind": "todos"})
	base := "/api/lists/" + l["id"].(string)
	_, got := e.status("POST", base+"/items", f.mom, map[string]any{"text": "Sort the garage", "who": f.dadID, "points": 5})
	item := got["items"].([]any)[0].(map[string]any)["id"].(string)
	if st, _ := e.status("POST", base+"/items/"+item+"/list", f.teen, nil); st != http.StatusForbidden {
		t.Fatalf("the teen turning Mom's item into a list: %d", st)
	}
	st, out := e.status("POST", base+"/items/"+item+"/list", f.mom, nil)
	if st != 200 {
		t.Fatalf("make it a list: %d %v", st, out)
	}
	made, from := out["list"].(map[string]any), out["from"].(map[string]any)
	if made["title"] != "Sort the garage" || made["points"] != float64(5) || len(made["who"].([]any)) != 1 || made["who"].([]any)[0] != f.dadID {
		t.Fatalf("the new list: %v", made)
	}
	if len(from["items"].([]any)) != 0 {
		t.Fatalf("the item is still on its list: %v", from)
	}
}
