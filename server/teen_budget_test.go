package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Teens add to and change the calendar and keep a budget of their own; older children
// look at both; the family's bills stay with the grown-ups; a child's own budget is
// theirs and an admin's in Admin Mode, nobody else's.
func TestTeenPresetAndOwnBudget(t *testing.T) {
	f := newDeleteFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "calendar": true, "todos": true, "ledger": true}, "setupDone": true})
	e.cookie = nil
	mods := func(tok string) map[string]any {
		_, m := e.do("GET", "/api/members", tok, nil)
		return m["settings"].(map[string]any)["kid"].(map[string]any)["modules"].(map[string]any)
	}
	// Older child defaults: calendar and their own budget to look at.
	if m := mods(f.teen); m["calendar"] != "view" || m["ledger"] != "view" {
		t.Fatalf("older child: %v", m)
	}
	if m := mods(f.kid); m["ledger"] != "off" {
		t.Fatalf("younger child: %v", m)
	}
	// The teen defaults are only for older children.
	if st, _ := e.status("PUT", "/api/members/"+f.kidID+"/kid", f.mom, map[string]any{"preset": "teen"}); st != 400 {
		t.Fatalf("teen for a younger child: %d", st)
	}
	st, got := e.status("PUT", "/api/members/"+f.teenID+"/kid", f.mom, map[string]any{"preset": "teen"})
	if st != 200 || got["settings"].(map[string]any)["preset"] != "teen" {
		t.Fatalf("teen: %d %v", st, got)
	}
	if m := mods(f.teen); m["calendar"] != "full" || m["ledger"] != "full" {
		t.Fatalf("teen: %v", m)
	}
	if sum := got["summary"].([]any); !strings.Contains(sum[0].(string), "teen defaults") {
		t.Fatalf("summary: %v", sum)
	}
	if st, _ := e.status("POST", "/api/events", f.teen, map[string]any{"title": "Practice", "start": "2026-12-20T15:00", "end": "2026-12-20T17:00"}); st != 200 && st != 201 {
		t.Fatalf("teen adds an event: %d", st)
	}
	// Setting the role to older child again keeps the teen defaults.
	teen, _ := e.app.store.MemberByID(f.teenID)
	restartKid(teen, "older")
	if teen.Kid.Preset != "teen" {
		t.Fatalf("older again lost the teen defaults: %v", teen.Kid.Preset)
	}

	// The family's bills: grown-ups only.
	if st, _ := e.status("GET", "/api/budget/bills", f.teen, nil); st != 403 {
		t.Fatalf("teen reads the family's bills: %d", st)
	}
	// Their own: the teen keeps one.
	if st, out := e.status("POST", "/api/budget/bills?whose=me", f.teen, map[string]any{"name": "Phone", "amount": "15", "day": 3}); st != 201 || out["whose"] != f.teenID || len(out["bills"].([]any)) != 1 {
		t.Fatalf("teen adds: %d %v", st, out)
	}
	path := e.app.personalBillsPath(teen)
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), "who_id: "+f.teenID) || !strings.Contains(string(b), "- Phone: $15.00, day 3, monthly") || filepath.Base(filepath.Dir(path)) != "People" {
		t.Fatalf("note %s: %s", path, b)
	}
	// Mom's own is separate, and the family's has neither.
	if _, out := e.status("POST", "/api/budget/bills?whose=me", f.mom, map[string]any{"name": "Gym", "amount": "30", "day": 10}); len(out["bills"].([]any)) != 1 {
		t.Fatalf("mom's own: %v", out)
	}
	if _, out := e.status("GET", "/api/budget/bills", f.mom, nil); len(out["bills"].([]any)) != 0 || out["canFamily"] != true {
		t.Fatalf("family: %v", out)
	}
	// Nobody else reads the teen's: not Mom, not Gran out of Admin Mode, not Gran for Mom's.
	if st, _ := e.status("GET", "/api/budget/bills?whose="+f.teenID, f.mom, nil); st != 404 {
		t.Fatalf("mom reads the teen's: %d", st)
	}
	if st, _ := e.status("GET", "/api/budget/bills?whose="+f.teenID, f.gran, nil); st != 404 {
		t.Fatalf("gran out of Admin Mode: %d", st)
	}
	if st, _ := e.status("GET", "/api/budget/bills?whose="+f.momID+"&adminMode=1", f.gran, nil); st != 404 {
		t.Fatalf("an admin reads another grown-up's: %d", st)
	}
	if st, out := e.status("GET", "/api/budget/bills?whose="+f.teenID+"&adminMode=1", f.gran, nil); st != 200 || len(out["bills"].([]any)) != 1 {
		t.Fatalf("admin in Admin Mode reads a child's: %d %v", st, out)
	}
	// Back to the older-child defaults: they look at theirs but can't change it.
	e.status("PUT", "/api/members/"+f.teenID+"/kid", f.mom, map[string]any{"preset": "older"})
	if st, out := e.status("GET", "/api/budget/bills?whose=me", f.teen, nil); st != 200 || out["canWrite"] != false || len(out["bills"].([]any)) != 1 {
		t.Fatalf("older child looks: %d %v", st, out)
	}
	if st, _ := e.status("PATCH", "/api/budget/bills/phone?whose=me", f.teen, map[string]any{"paid": true}); st != 403 {
		t.Fatalf("older child changes: %d", st)
	}
	// The calendar: an older child looks; adding is refused.
	if st, _ := e.status("POST", "/api/events", f.teen, map[string]any{"title": "Party", "start": "2026-12-20T15:00", "end": "2026-12-20T17:00"}); st != 403 {
		t.Fatalf("older child adds an event: %d", st)
	}
}
