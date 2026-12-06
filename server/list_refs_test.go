package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Plain bullet lines on a list are kept for reference: shown (with their links and sections),
// added, reworded and removed, but never ticked or counted as things to do, and the note keeps
// everything else as it was.
func TestListReferenceLines(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "tasks": true}, "setupDone": true})
	e.cookie = nil
	_, l := e.status("POST", "/api/lists", f.mom, map[string]any{"title": "Cabin", "who": []string{}})
	id := l["id"].(string)
	vault := filepath.Join(filepath.Dir(e.dataFile()), "vault")
	path := filepath.Join(vault, "Lists", "Cabin.md")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Written by hand in Obsidian: a ticked and an open item, and reference lines (one with a link, one under a heading).
	note := string(b) + "\n- Gate code is 4412\n- [ ] Bring wood\n- [x] Book it\n* Wifi: CabinNet 🔗 https://example.test/wifi\n\n## Packing\n- [ ] Boots\n  - spare laces\n"
	os.WriteFile(path, []byte(note), 0o644)
	get := func() map[string]any {
		_, out := e.status("GET", "/api/lists", f.mom, nil)
		for _, x := range out["lists"].([]any) {
			if x.(map[string]any)["id"] == id {
				return x.(map[string]any)
			}
		}
		t.Fatal("no list")
		return nil
	}
	got := get()
	if n := len(got["items"].([]any)); n != 3 {
		t.Fatalf("items: %d %v", n, got["items"])
	}
	refs := got["refs"].([]any)
	if len(refs) != 3 {
		t.Fatalf("refs: %v", refs)
	}
	r0, r1, r2 := refs[0].(map[string]any), refs[1].(map[string]any), refs[2].(map[string]any)
	if r0["text"] != "Gate code is 4412" || r1["url"] != "https://example.test/wifi" || r2["section"] != "Packing" || r2["text"] != "spare laces" {
		t.Fatalf("refs read wrong: %v", refs)
	}
	ref := r0["id"].(string)
	if !strings.HasPrefix(ref, "r") {
		t.Fatalf("ref id %q", ref)
	}
	// Not something to tick.
	if st, _ := e.status("POST", "/api/lists/"+id+"/items/"+ref, f.mom, map[string]any{"done": true}); st != 400 {
		t.Fatalf("ticked a reference line: %d", st)
	}
	// Added, from the app.
	if st, out := e.status("POST", "/api/lists/"+id+"/items", f.teen, map[string]any{"text": "Key under the mat", "ref": true, "section": "Packing"}); st != 200 || len(out["refs"].([]any)) != 4 {
		t.Fatalf("add ref: %d %v", st, out)
	}
	// Reworded, keeping its place.
	if st, out := e.status("PATCH", "/api/lists/"+id+"/items/"+ref, f.mom, map[string]any{"text": "Gate code is 9981"}); st != 200 {
		t.Fatalf("reword: %d %v", st, out)
	}
	after, _ := os.ReadFile(path)
	if !strings.Contains(string(after), "- Gate code is 9981") || strings.Contains(string(after), "4412") || !strings.Contains(string(after), "- [x] Book it") || !strings.Contains(string(after), "  - spare laces") {
		t.Fatalf("note after reword:\n%s", after)
	}
	// Removing: by the creator rule, as items are. Nobody knows who wrote the hand-written ones;
	// the teen added theirs.
	var teens string
	for _, x := range get()["refs"].([]any) {
		if x.(map[string]any)["text"] == "Key under the mat" {
			teens = x.(map[string]any)["id"].(string)
		}
	}
	wifi := r1["id"].(string)
	if st, _ := e.status("DELETE", "/api/lists/"+id+"/items/"+wifi, f.dad, nil); st != 403 {
		t.Fatalf("Dad removed a hand-written line: %d", st)
	}
	if st, _ := e.status("DELETE", "/api/lists/"+id+"/items/"+teens, f.teen, nil); st != 200 {
		t.Fatalf("the teen removed theirs: %d", st)
	}
	if n := len(get()["refs"].([]any)); n != 3 {
		t.Fatalf("refs after remove: %d", n)
	}
	if n := len(get()["items"].([]any)); n != 3 {
		t.Fatalf("items changed: %d", n)
	}
}

// An item can wait for a day: until it starts it's not yet to do, its fence reminder stays
// quiet, and the mark survives ticking and editing.
func TestListItemStarts(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "tasks": true}, "setupDone": true})
	e.cookie = nil
	_, l := e.status("POST", "/api/lists", f.mom, map[string]any{"title": "Garden", "kind": "todos", "who": []string{}})
	id := l["id"].(string)
	if st, _ := e.status("POST", "/api/lists/"+id+"/items", f.mom, map[string]any{"text": "Plant bulbs", "starts": "2026-12-20", "due": "2026-12-10"}); st != 400 {
		t.Fatalf("start after due: %d", st)
	}
	st, out := e.status("POST", "/api/lists/"+id+"/items", f.mom, map[string]any{"text": "Plant bulbs", "starts": "2999-03-01", "due": "2999-03-15"})
	if st != 200 {
		t.Fatalf("add: %d %v", st, out)
	}
	it := out["items"].([]any)[0].(map[string]any)
	if it["starts"] != "2999-03-01" || it["notYet"] != true || it["due"] != "2999-03-15" || it["text"] != "Plant bulbs" {
		t.Fatalf("item: %v", it)
	}
	// Moved to a day that's come: it's on now.
	st, out = e.status("PATCH", "/api/lists/"+id+"/items/"+it["id"].(string), f.mom, map[string]any{"starts": "2020-01-01"})
	if st != 200 {
		t.Fatalf("patch: %d %v", st, out)
	}
	it = out["items"].([]any)[0].(map[string]any)
	if it["notYet"] == true || it["starts"] != "2020-01-01" || it["due"] != "2999-03-15" {
		t.Fatalf("after patch: %v", it)
	}
	st, out = e.status("POST", "/api/lists/"+id+"/items/"+it["id"].(string), f.mom, map[string]any{"done": true})
	if it2 := out["items"].([]any)[0].(map[string]any); st != 200 || it2["done"] != true || it2["starts"] != "2020-01-01" {
		t.Fatalf("tick: %d %v", st, out)
	}
}
