package main

import (
	"net/http"
	"testing"
)

// Admin Mode: an admin's usual To-Do is their own; Admin Mode shows children's own lists too,
// but never another grown-up's.
func TestAdminModeLists(t *testing.T) {
	f := newDeleteFamily(t) // Gran is an admin; Mom and Dad are grown-ups who aren't
	e := f.e
	e.cookie = nil
	// The teen, Mom and Gran open To-Do: each gets a list of their own.
	e.status("GET", "/api/lists", f.teen, nil)
	_, momView := e.status("GET", "/api/lists", f.mom, nil)
	momList := ""
	for _, l := range momView["lists"].([]any) {
		if m := l.(map[string]any); m["personal"] == true {
			momList = m["id"].(string)
		}
	}
	_, g := e.status("GET", "/api/lists", f.gran, nil)
	teenList := ""
	_, all := e.status("GET", "/api/lists?adminMode=1", f.gran, nil)
	for _, l := range all["lists"].([]any) {
		if m := l.(map[string]any); m["personal"] == true && m["who"] != nil {
			if who := m["who"].([]any); len(who) == 1 && who[0] == f.teenID {
				teenList = m["id"].(string)
			}
		}
	}
	if teenList == "" || all["adminMode"] != true {
		t.Fatalf("Admin Mode should show the teen's own list: %v", all)
	}
	has := func(res map[string]any, id string) bool {
		for _, l := range res["lists"].([]any) {
			if l.(map[string]any)["id"] == id {
				return true
			}
		}
		return false
	}
	if has(g, teenList) || g["adminMode"] != false || g["canAdminMode"] != true {
		t.Fatalf("Gran's usual view shows the teen's own list: %v", g)
	}
	// Direct requests follow the same rule: not found without Admin Mode, fine with it.
	add := map[string]any{"text": "Pack lunch"}
	if st, _ := e.status("POST", "/api/lists/"+teenList+"/items", f.gran, add); st != http.StatusNotFound {
		t.Fatalf("add without Admin Mode: %d", st)
	}
	if st, _ := e.status("POST", "/api/lists/"+teenList+"/items?adminMode=1", f.gran, add); st != http.StatusCreated && st != http.StatusOK {
		t.Fatalf("add in Admin Mode: %d", st)
	}
	// Someone who isn't an admin can't turn it on: refused, not ignored.
	if st, _ := e.status("GET", "/api/lists?adminMode=1", f.mom, nil); st != http.StatusForbidden {
		t.Fatalf("Mom asking for Admin Mode: %d", st)
	}
	// The teen still sees their own list; another grown-up (Mom, not an admin) doesn't, and
	// can't reach it directly either.
	if _, own := e.status("GET", "/api/lists", f.teen, nil); !has(own, teenList) {
		t.Fatal("the teen lost their own list")
	}
	if _, mom := e.status("GET", "/api/lists", f.mom, nil); has(mom, teenList) || mom["canAdminMode"] != false {
		t.Fatalf("Mom sees the teen's own list: %v", mom)
	}
	for _, c := range []struct{ method, path string }{{"GET", "/api/lists/" + teenList}, {"POST", "/api/lists/" + teenList + "/items"}, {"DELETE", "/api/lists/" + teenList}} {
		if st, _ := e.status(c.method, c.path, f.mom, add); st != http.StatusNotFound {
			t.Fatalf("Mom %s %s: %d", c.method, c.path, st)
		}
	}
	// Another grown-up's own list (Mom's) is hers: Admin Mode doesn't reach it, listed or asked
	// for directly, to look, add or delete.
	if momList == "" || has(all, momList) {
		t.Fatalf("Admin Mode shows Mom's own list (%q): %v", momList, all)
	}
	for _, c := range []struct{ method, path string }{{"GET", "/api/lists/" + momList}, {"POST", "/api/lists/" + momList + "/items"}, {"DELETE", "/api/lists/" + momList}} {
		if st, _ := e.status(c.method, c.path+"?adminMode=1", f.gran, add); st != http.StatusNotFound {
			t.Fatalf("Gran in Admin Mode %s Mom's list: %d", c.method, st)
		}
	}
	// The main admin's console login isn't a person: it reaches children's lists, as before, but
	// not a grown-up's own.
	e.cookie = f.owner
	_, own := e.status("GET", "/api/lists", "", nil)
	if !has(own, teenList) || has(own, momList) {
		t.Fatalf("console owner: teen's %v, Mom's %v", has(own, teenList), has(own, momList))
	}
}
