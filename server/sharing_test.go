package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A grown-up shares their own list: exactly what they share, with anyone, admins included; Admin
// Mode neither adds to it nor takes it away.
func TestShareOwnList(t *testing.T) {
	f := newDeleteFamily(t) // Gran is an admin; Mom and Dad aren't; Kid is a younger child
	e := f.e
	e.cookie = nil
	e.status("PUT", "/api/admin/modules", "", nil) // (modules already on)
	momList := ""
	_, own := e.status("GET", "/api/lists", f.mom, nil)
	for _, l := range own["lists"].([]any) {
		if m := l.(map[string]any); m["personal"] == true {
			momList = m["id"].(string)
		}
	}
	if momList == "" {
		t.Fatalf("Mom's own list: %v", own)
	}
	base := "/api/lists/" + momList
	_, l := e.status("POST", base+"/items", f.mom, map[string]any{"text": "Book the dentist"})
	momItem := l["items"].([]any)[0].(map[string]any)["id"].(string)
	share := func(tok string, view, edit []string) (int, map[string]any) {
		return e.status("PUT", base+"/sharing", tok, map[string]any{"view": view, "edit": edit})
	}
	modes := []string{"", "?adminMode=1"}
	sees := func(tok, mode string) (bool, string) {
		_, out := e.status("GET", "/api/lists"+mode, tok, nil)
		for _, l := range out["lists"].([]any) {
			if m := l.(map[string]any); m["id"] == momList {
				a, _ := m["access"].(string)
				if m["view"] != nil || m["edit"] != nil {
					t.Fatalf("the share itself was sent to someone it isn't theirs: %v", m)
				}
				return true, a
			}
		}
		return false, ""
	}
	code := func(method, path, tok string, body any) int { st, _ := e.status(method, path, tok, body); return st }

	// Not shared: Gran (an admin) doesn't have it, Admin Mode or not.
	for _, mode := range modes {
		if ok, _ := sees(f.gran, mode); ok {
			t.Fatalf("Gran sees Mom's unshared list (%q)", mode)
		}
	}
	// Only Mom shares it, and only with people who use the app.
	if st, _ := share(f.gran, []string{f.granID}, nil); st != http.StatusNotFound {
		t.Fatalf("Gran sharing Mom's list: %d", st)
	}
	if st, _ := share(f.mom, []string{"nobody"}, nil); st != http.StatusBadRequest {
		t.Fatalf("sharing with nobody real: %d", st)
	}

	// View: Gran sees it, the same with Admin Mode on or off, and can't change anything.
	if st, out := share(f.mom, []string{f.granID}, nil); st != 200 || fmt.Sprint(out["list"].(map[string]any)["view"]) != "["+f.granID+"]" {
		t.Fatalf("share to view: %d %v", st, out)
	}
	for _, mode := range modes {
		if ok, access := sees(f.gran, mode); !ok || access != "view" {
			t.Fatalf("Gran, view (%q): %v %q", mode, ok, access)
		}
		for _, c := range []struct {
			method, path string
			body         any
		}{
			{"POST", base + "/items" + mode, map[string]any{"text": "x"}},
			{"PATCH", base + "/items/" + momItem + mode, map[string]any{"done": true}},
			{"DELETE", base + "/items/" + momItem + mode, nil},
			{"POST", base + "/clear" + mode, nil},
			{"DELETE", base + mode, nil},
			{"PUT", base + "/sharing" + mode, map[string]any{"edit": []string{f.granID}}},
		} {
			if st := code(c.method, c.path, f.gran, c.body); st != http.StatusForbidden {
				t.Fatalf("Gran with View: %s %s = %d", c.method, c.path, st)
			}
		}
	}
	// Dad wasn't shared with: nothing.
	if ok, _ := sees(f.dad, ""); ok || code("POST", base+"/items", f.dad, map[string]any{"text": "x"}) != http.StatusNotFound {
		t.Fatal("Dad has Mom's list")
	}

	// Edit: Gran ticks, adds and changes; still not reassigning, deleting Mom's, or the list.
	share(f.mom, nil, []string{f.granID})
	for _, mode := range modes {
		if ok, access := sees(f.gran, mode); !ok || access != "edit" {
			t.Fatalf("Gran, edit (%q): %v %q", mode, ok, access)
		}
	}
	if st := code("PATCH", base+"/items/"+momItem, f.gran, map[string]any{"done": true}); st != 200 {
		t.Fatalf("Gran ticking: %d", st)
	}
	st, got := e.status("POST", base+"/items", f.gran, map[string]any{"text": "Pick up the prescription"})
	if st != 200 {
		t.Fatalf("Gran adding: %d", st)
	}
	granItem := ""
	for _, it := range got["items"].([]any) {
		if it := it.(map[string]any); it["text"] == "Pick up the prescription" {
			granItem = it["id"].(string)
			if it["canDelete"] != true {
				t.Fatalf("Gran can't delete what she added: %v", it)
			}
		} else if it["canDelete"] == true {
			t.Fatalf("Gran may delete Mom's item: %v", it)
		}
	}
	st, got = e.status("PATCH", base+"/items/"+momItem, f.gran, map[string]any{"text": "Book the dentist for June"})
	if st != 200 {
		t.Fatalf("Gran changing: %d", st)
	}
	for _, it := range got["items"].([]any) { // an item's id follows its text
		if it := it.(map[string]any); it["text"] == "Book the dentist for June" {
			momItem = it["id"].(string)
		}
	}
	if st := code("PATCH", base+"/items/"+momItem, f.gran, map[string]any{"who": f.dadID}); st != http.StatusForbidden {
		t.Fatalf("Gran giving Mom's item to Dad: %d", st)
	}
	for _, mode := range modes { // Admin Mode adds nothing: Mom's item and list stay Mom's to delete
		if st := code("DELETE", base+"/items/"+momItem+mode, f.gran, nil); st != http.StatusForbidden {
			t.Fatalf("Gran deleting Mom's item (%q): %d", mode, st)
		}
		if st := code("DELETE", base+mode, f.gran, nil); st != http.StatusForbidden {
			t.Fatalf("Gran deleting Mom's list (%q): %d", mode, st)
		}
	}
	if st := code("DELETE", base+"/items/"+granItem, f.gran, nil); st != 200 {
		t.Fatalf("Gran deleting her own addition: %d", st)
	}
	// Steward's note tool can't rewrite a shared list's note (who it's for, who it's shared with).
	gran, _ := e.app.store.MemberByID(f.granID)
	if res := asJSON(stewardTool("write_note")(e.app, gran, map[string]any{"path": "To-dos/Mom.md", "text": "---\ntype: todos\n---\n# Mom\n"})); !strings.Contains(res, "shared with you") {
		t.Fatalf("Steward rewrote a shared list: %s", res)
	}

	// A role still limits a share: the younger child given Edit gets View, and Mom is told.
	_, out := share(f.mom, nil, []string{f.kidID})
	if fmt.Sprint(out["viewOnly"]) != "[Kid]" {
		t.Fatalf("role limit not said: %v", out)
	}
	if ok, access := sees(f.kid, ""); !ok || access != "view" {
		t.Fatalf("Kid with Edit: %v %q", ok, access)
	}
	if st := code("PATCH", base+"/items/"+momItem, f.kid, map[string]any{"done": false}); st != http.StatusForbidden {
		t.Fatalf("Kid ticking with a view-only role: %d", st)
	}

	// Taking Gran off: gone at once, Admin Mode or not.
	for _, mode := range modes {
		if ok, _ := sees(f.gran, mode); ok {
			t.Fatalf("Gran still has it after being taken off (%q)", mode)
		}
		if st := code("POST", base+"/items"+mode, f.gran, map[string]any{"text": "x"}); st != http.StatusNotFound {
			t.Fatalf("Gran adding after being taken off (%q): %d", mode, st)
		}
	}
	// The note keeps the share by id, readable in Obsidian.
	b, _ := os.ReadFile(filepath.Join(filepath.Dir(e.dataFile()), "vault", "To-dos", "Mom.md"))
	if !strings.Contains(string(b), "share_edit: [") || !strings.Contains(string(b), f.kidID) {
		t.Fatalf("note:\n%s", b)
	}
}
