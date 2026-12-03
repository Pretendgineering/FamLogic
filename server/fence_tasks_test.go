package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFenceOnItemsAndChores(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	vault := filepath.Join(filepath.Dir(e.dataFile()), "vault")
	e.do("POST", "/api/admin/login", "", map[string]string{"password": "correct horse"})
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "todos": true, "chores": true}, "setupDone": true})

	_, l := e.status("POST", "/api/lists", f.mom, map[string]any{"title": "Errands", "kind": "todos"})
	id := l["id"].(string)
	st, l := e.status("POST", "/api/lists/"+id+"/items", f.mom, map[string]any{"text": "Dry cleaning", "fence": "Main Street"})
	if st != 200 {
		t.Fatalf("add: %d %v", st, l)
	}
	var b []byte
	filepath.WalkDir(vault, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.Name() == "Errands.md" {
			b, _ = os.ReadFile(p)
		}
		return nil
	})
	if !strings.Contains(string(b), "- [ ] Dry cleaning 📍 Main_Street") {
		t.Fatalf("note:\n%s", b)
	}
	it := l["items"].([]any)[0].(map[string]any)
	if it["fence"] != "Main Street" || it["text"] != "Dry cleaning" {
		t.Fatalf("item: %v", it)
	}
	// Changing the fence keeps the item.
	_, l = e.status("PATCH", "/api/lists/"+id+"/items/"+it["id"].(string), f.mom, map[string]any{"fence": "School"})
	it = l["items"].([]any)[0].(map[string]any)
	if it["fence"] != "School" || it["done"] != false {
		t.Fatalf("after: %v", it)
	}
	st, c := e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Return library books", "fence": "Library"})
	if st != 200 || c["fence"] != "Library" {
		t.Fatalf("chore: %d %v", st, c)
	}
}
