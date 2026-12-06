package main

import (
	"net/http"
	"slices"
	"testing"
)

// One routine for two children: the same steps, each child's own ticks. A step is ticked for the
// family once both have done it; a grown-up can tick for either, or for both at once.
func TestSharedRoutineEachOwnTicks(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.do("POST", "/api/admin/login", "", map[string]string{"password": "correct horse"})
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "chat": true, "todos": true, "routines": true}, "setupDone": true})
	e.cookie = nil
	_, r := e.status("POST", "/api/routines", f.mom, map[string]any{"title": "Bedtime", "who": []string{f.kidID, f.teenID}, "items": []string{"Brush teeth", "Pyjamas"}})
	id := r["id"].(string)
	step := r["items"].([]any)[0].(map[string]any)["id"].(string)
	path := "/api/routines/" + id + "/items/" + step
	// What each person sees of the first step: done (for them), and who's done it.
	sees := func(tok string) (bool, []string) {
		_, out := e.status("GET", "/api/routines", tok, nil)
		for _, x := range out["routines"].([]any) {
			if l := x.(map[string]any); l["id"] == id {
				it := l["items"].([]any)[0].(map[string]any)
				var by []string
				for _, b := range asSlice(it["doneBy"]) {
					by = append(by, b.(string))
				}
				return it["done"] == true, by
			}
		}
		t.Fatalf("no routine for %s", tok)
		return false, nil
	}
	tick := func(tok string, done bool, forWho string) int {
		st, _ := e.status("POST", path, tok, map[string]any{"done": done, "for": forWho})
		return st
	}
	check := func(what string, kid, teen, mom bool) {
		t.Helper()
		k, _ := sees(f.kid)
		tn, _ := sees(f.teen)
		m, by := sees(f.mom)
		if k != kid || tn != teen || m != mom {
			t.Fatalf("%s: kid %v teen %v mom %v (done by %v)", what, k, tn, m, by)
		}
	}
	tick(f.kid, true, "")
	check("the kid ticked", true, false, false)
	if _, by := sees(f.mom); !slices.Equal(by, []string{f.kidID}) {
		t.Fatalf("done by: %v", by)
	}
	tick(f.teen, true, "")
	check("both ticked", true, true, true)
	tick(f.kid, false, "")
	check("the kid took it back", false, true, false)
	if st := tick(f.kid, true, f.teenID); st != http.StatusForbidden {
		t.Fatalf("the kid ticking for the teen: %d", st)
	}
	if st := tick(f.mom, true, f.kidID); st != 200 {
		t.Fatalf("Mom ticking for the kid: %d", st)
	}
	check("Mom ticked for the kid", true, true, true)
	tick(f.mom, false, "") // for everyone
	check("Mom took it back for both", false, false, false)
	tick(f.mom, true, "")
	check("Mom ticked it for both", true, true, true)
}

func asSlice(v any) []any {
	if s, ok := v.([]any); ok {
		return s
	}
	return nil
}
