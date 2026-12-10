package main

import (
	"encoding/json"
	"testing"
)

// An emptied home stays empty: it isn't swapped back for the usual tiles, on any device.
func TestEmptyHomeIsKept(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	home := func() any {
		_, got := e.status("GET", "/api/members", f.mom, nil)
		return got["settings"].(map[string]any)["home"]
	}
	if h := home(); h != nil {
		t.Fatalf("never arranged should be null (the usual tiles): %v", h)
	}
	if st, _ := e.status("PATCH", "/api/me", f.mom, map[string]any{"home": []string{}}); st != 200 {
		t.Fatalf("empty home: %d", st)
	}
	if h, ok := home().([]any); !ok || len(h) != 0 {
		t.Fatalf("emptied home should come back as []: %v", home())
	}
	// It survives being saved and read back.
	m := Member{ID: "x", Home: []string{}, WebHome: []string{}}
	b, _ := json.Marshal(m)
	var back Member
	if err := json.Unmarshal(b, &back); err != nil || back.Home == nil || back.WebHome == nil {
		t.Fatalf("empty home lost on save: %s", b)
	}
	var fresh Member
	_ = json.Unmarshal([]byte(`{"id":"y"}`), &fresh)
	if fresh.Home != nil {
		t.Fatal("a member without a home got one")
	}
	// The web home too (the console, signed in as the admin).
	e.cookie = f.owner
	_, got := e.status("GET", "/api/console/home", "", nil)
	if got["set"] != false {
		t.Fatalf("web home never arranged: %v", got)
	}
	if st, _ := e.status("PUT", "/api/console/home", "", map[string]any{"tiles": []string{}}); st != 200 {
		t.Fatalf("empty web home: %d", st)
	}
	if _, got = e.status("GET", "/api/console/home", "", nil); got["set"] != true {
		t.Fatalf("emptied web home: %v", got)
	}
	if st, _ := e.status("PUT", "/api/console/home", "", map[string]any{"tiles": nil}); st != 200 {
		t.Fatalf("back to usual: %d", st)
	}
	if _, got = e.status("GET", "/api/console/home", "", nil); got["set"] != false {
		t.Fatalf("reset web home: %v", got)
	}
}
