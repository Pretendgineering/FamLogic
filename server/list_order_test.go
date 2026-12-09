package main

import "testing"

// Each person keeps their own order of list boxes: saved on the server (so every device
// shows it), pinned lists stay first, a new list comes first, and an order can't name a
// list the person can't see (nor reveal it to them); a display has none.
func TestListOrderPerPerson(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"tasks": true}, "setupDone": true})
	e.cookie = nil
	mk := func(who, title string, for_ []string) string {
		_, l := e.status("POST", "/api/lists", who, map[string]any{"title": title, "who": for_})
		return l["id"].(string)
	}
	a := mk(f.mom, "Groceries", nil)
	b := mk(f.mom, "Hardware", nil)
	c := mk(f.mom, "Camping", nil)
	private := mk(f.dad, "Dad's secret", []string{f.dadID})
	titles := func(who string) []string {
		_, got := e.do("GET", "/api/lists", who, nil)
		out := []string{}
		for _, l := range got["lists"].([]any) {
			m := l.(map[string]any)
			if id := m["id"].(string); id == a || id == b || id == c || id == private {
				out = append(out, m["title"].(string))
			}
		}
		return out
	}
	// The kid can't see Dad's list: naming it in their order is dropped, not revealed.
	if st, got := e.status("PUT", "/api/me/list-order", f.kid, map[string]any{"order": []string{private, b}}); st != 200 || len(asSlice(got["order"])) != 1 {
		t.Fatalf("kid's order: %d %v", st, got)
	}
	st, got := e.status("PUT", "/api/me/list-order", f.mom, map[string]any{"order": []string{c, private, a, c, "nope", b}})
	if st != 200 || len(asSlice(got["order"])) != 4 {
		t.Fatalf("save: %d %v", st, got)
	}
	if got := titles(f.mom); len(got) != 4 || got[0] != "Camping" || got[1] != "Dad's secret" || got[2] != "Groceries" || got[3] != "Hardware" {
		t.Fatalf("Mom's order: %v", got)
	}
	// Dad's own order is untouched by Mom's.
	if got := titles(f.dad); len(got) != 4 {
		t.Fatalf("Dad's lists: %v", got)
	}
	// Pinned first, whatever the order.
	e.status("PUT", "/api/lists/"+b+"/pin", f.mom, map[string]any{"pinned": true})
	if got := titles(f.mom); got[0] != "Hardware" || got[1] != "Camping" {
		t.Fatalf("pinned first: %v", got)
	}
	// A new list comes before the ordered ones (after pinned).
	mk(f.mom, "New one", nil)
	_, all := e.do("GET", "/api/lists", f.mom, nil)
	ls := all["lists"].([]any)
	if ls[0].(map[string]any)["title"] != "Hardware" || ls[1].(map[string]any)["title"] != "New one" {
		t.Fatalf("new list placement: %v %v", ls[0].(map[string]any)["title"], ls[1].(map[string]any)["title"])
	}
	e.do("POST", "/api/admin/login", "", map[string]string{"password": "correct horse"})
	_, ms := e.status("GET", "/api/admin/members", "", nil)
	circle := ms["circles"].([]any)[0].(map[string]any)["id"].(string)
	_, inv := e.status("POST", "/api/admin/invites", "", map[string]any{"name": "Den", "circleId": circle, "access": "display"})
	e.cookie = nil
	_, joined := e.status("POST", "/api/join", "", map[string]any{"code": inv["code"]})
	if st, _ := e.status("PUT", "/api/me/list-order", joined["token"].(string), map[string]any{"order": []string{a}}); st != 403 {
		t.Fatalf("a display saved an order: %d", st)
	}
}

// A list's name, kind and people change after it's made (for whoever may make lists); someone's
// own list stays theirs (only its name changes); a child can't; a view-only share can't.
func TestListDetailsChange(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"tasks": true}, "setupDone": true})
	e.cookie = nil
	_, l := e.status("POST", "/api/lists", f.mom, map[string]any{"title": "Beach", "who": []string{}})
	id := l["id"].(string)
	e.status("POST", "/api/lists/"+id+"/items", f.mom, map[string]any{"text": "Towels"})
	st, got := e.status("PATCH", "/api/lists/"+id, f.mom, map[string]any{"title": "Beach trip", "kind": "todos", "who": []string{f.kidID, f.momID, f.kidID}})
	if st != 200 || got["title"] != "Beach trip" || got["kind"] != "todos" || len(asSlice(got["who"])) != 2 || len(asSlice(got["items"])) != 1 {
		t.Fatalf("change: %d %v", st, got)
	}
	// Back to a family list: nobody tagged; the item is still there.
	st, got = e.status("PATCH", "/api/lists/"+id, f.mom, map[string]any{"kind": "list", "who": []string{}})
	if st != 200 || got["kind"] != "list" || len(asSlice(got["who"])) != 0 || len(asSlice(got["items"])) != 1 || got["title"] != "Beach trip" {
		t.Fatalf("back: %d %v", st, got)
	}
	if st, _ := e.status("PATCH", "/api/lists/"+id, f.mom, map[string]any{"title": "  "}); st != 400 {
		t.Fatalf("an empty name: %d", st)
	}
	if st, _ := e.status("PATCH", "/api/lists/"+id, f.mom, map[string]any{"who": []string{"nobody"}}); st != 400 {
		t.Fatalf("an unknown person: %d", st)
	}
	if st, _ := e.status("PATCH", "/api/lists/"+id, f.kid, map[string]any{"title": "Mine now"}); st != 403 {
		t.Fatalf("a child renamed a list: %d", st)
	}
	// Mom's own list: renamed, yes; given to others or made a shared list, no.
	_, all := e.do("GET", "/api/lists", f.mom, nil)
	own := ""
	for _, x := range all["lists"].([]any) {
		m := x.(map[string]any)
		if m["personal"] == true && len(asSlice(m["who"])) == 1 && asSlice(m["who"])[0] == f.momID {
			own = m["id"].(string)
		}
	}
	if own == "" {
		t.Fatal("no own list")
	}
	if st, _ := e.status("PATCH", "/api/lists/"+own, f.mom, map[string]any{"who": []string{f.momID, f.dadID}}); st != 400 {
		t.Fatalf("own list given away: %d", st)
	}
	if st, _ := e.status("PATCH", "/api/lists/"+own, f.mom, map[string]any{"kind": "list"}); st != 400 {
		t.Fatalf("own list made shared: %d", st)
	}
	if st, got := e.status("PATCH", "/api/lists/"+own, f.mom, map[string]any{"title": "Mom's jobs", "who": []string{f.momID}}); st != 200 || got["title"] != "Mom's jobs" {
		t.Fatalf("own list renamed: %d %v", st, got)
	}
	// Shared with Dad to look at: he can't change it.
	e.status("PUT", "/api/lists/"+own+"/sharing", f.mom, map[string]any{"view": []string{f.dadID}})
	if st, _ := e.status("PATCH", "/api/lists/"+own, f.dad, map[string]any{"title": "Dad's now"}); st != 403 {
		t.Fatalf("a view-only share renamed it: %d", st)
	}
}
