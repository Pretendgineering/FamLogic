package main

import (
	"net/http"
	"testing"
)

// Admin Mode: an admin's usual To-Do is their own; Admin Mode shows everyone's own lists too.
func TestAdminModeLists(t *testing.T) {
	f := newDeleteFamily(t) // Gran is an admin; Mom and Dad are grown-ups who aren't
	e := f.e
	e.cookie = nil
	// The teen and Gran open To-Do: each gets a list of their own.
	e.status("GET", "/api/lists", f.teen, nil)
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
	// The teen still sees their own list; other grown-ups' view is unchanged for now.
	if _, own := e.status("GET", "/api/lists", f.teen, nil); !has(own, teenList) {
		t.Fatal("the teen lost their own list")
	}
	if _, mom := e.status("GET", "/api/lists", f.mom, nil); !has(mom, teenList) || mom["canAdminMode"] != false {
		t.Fatalf("Mom's view changed: %v", mom)
	}
	// The main admin's console login isn't a person: it sees everything, as before.
	e.cookie = f.owner
	if _, own := e.status("GET", "/api/lists", "", nil); !has(own, teenList) {
		t.Fatal("console owner lost the teen's list")
	}
}
