package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Items can be changed after they're made; each person pins their own lists.
func TestListItemEditAndPins(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	vault := filepath.Join(filepath.Dir(e.dataFile()), "vault")
	e.do("POST", "/api/admin/login", "", map[string]string{"password": "correct horse"})
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "chat": true, "todos": true}, "setupDone": true})

	_, a := e.status("POST", "/api/lists", f.mom, map[string]any{"title": "Alpha"})
	_, b := e.status("POST", "/api/lists", f.mom, map[string]any{"title": "Beta"})
	_, l := e.status("POST", "/api/lists/"+a["id"].(string)+"/items", f.mom, map[string]any{"text": "Milk", "who": f.dadID})
	item := l["items"].([]any)[0].(map[string]any)["id"].(string)
	// Tick it, then rename it and give it a date and a fence: it stays ticked.
	e.status("PATCH", "/api/lists/"+a["id"].(string)+"/items/"+item, f.mom, map[string]any{"done": true})
	_, l = e.status("GET", "/api/lists", f.mom, nil)
	for _, x := range l["lists"].([]any) {
		if x.(map[string]any)["title"] == "Alpha" {
			item = x.(map[string]any)["items"].([]any)[0].(map[string]any)["id"].(string)
		}
	}
	st, got := e.status("PATCH", "/api/lists/"+a["id"].(string)+"/items/"+item, f.mom, map[string]any{"text": "Oat milk", "due": "2026-12-20", "fence": "Shop", "who": ""})
	if st != 200 {
		t.Fatalf("edit: %d %v", st, got)
	}
	it := got["items"].([]any)[0].(map[string]any)
	if it["text"] != "Oat milk" || it["due"] != "2026-12-20" || it["fence"] != "Shop" || it["done"] != true || it["who"] != nil {
		t.Fatalf("edited: %v", it)
	}
	raw, _ := os.ReadFile(filepath.Join(vault, "Lists", "Alpha.md"))
	if !strings.Contains(string(raw), "- [x] Oat milk 📅 2026-12-20 📍 Shop ✅ ") {
		t.Fatalf("note:\n%s", raw)
	}
	if st, _ := e.status("PATCH", "/api/lists/"+a["id"].(string)+"/items/"+it["id"].(string), f.mom, map[string]any{"text": "  "}); st != 400 {
		t.Fatalf("empty text: %d", st)
	}
	if st, _ := e.status("PATCH", "/api/lists/"+a["id"].(string)+"/items/"+it["id"].(string), f.kid, map[string]any{"text": "Cake"}); st != 403 {
		t.Fatalf("a younger child can't change items: %d", st)
	}

	// Mom pins Beta: it comes first for her, not for Dad.
	if st, _ := e.status("PUT", "/api/lists/"+b["id"].(string)+"/pin", f.mom, map[string]any{"pinned": true}); st != 200 {
		t.Fatalf("pin: %d", st)
	}
	first := func(tok string) (string, any) {
		_, l := e.status("GET", "/api/lists", tok, nil)
		x := l["lists"].([]any)[0].(map[string]any)
		return x["title"].(string), x["pinned"]
	}
	if title, p := first(f.mom); title != "Beta" || p != true {
		t.Fatalf("mom's first: %s %v", title, p)
	}
	if title, p := first(f.dad); title != "Alpha" || p != nil {
		t.Fatalf("dad's first: %s %v", title, p)
	}
	// The main admin, signed in to the console with the admin password, pins too.
	if st, _ := e.status("PUT", "/api/lists/"+a["id"].(string)+"/pin", "", map[string]any{"pinned": true}); st != 200 {
		t.Fatalf("admin pin: %d", st)
	}
	e.status("PUT", "/api/lists/"+b["id"].(string)+"/pin", f.mom, map[string]any{"pinned": false})
	if title, _ := first(f.mom); title != "Alpha" {
		t.Fatalf("unpinned: %s", title)
	}
}
