package main

import (
	"os"
	"strings"
	"testing"
)

// Steward changes Maintenance things, vehicles and trackers through the same handlers as the
// apps: what's not mentioned stays, a name that fits two is asked about, a child can't, a
// removed thing is put away and comes back, and its changes are journalled for Undo.
func TestStewardUpkeepAndProgress(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "tasks": true, "homestead": true, "garage": true, "maintenance": true, "progress": true, "agents": true}, "setupDone": true})
	e.cookie = nil
	mom, kid := memberByID(e.app, f.momID), memberByID(e.app, f.kidID)
	run := func(m *Member, name, args string) map[string]any {
		out, _ := e.app.runCall(m, name, args)
		got, _ := out.(map[string]any)
		return got
	}
	if got := run(mom, "upkeep", `{"op":"add","name":"Office laptop","kind":"computer","make":"Acme","warranty":"2027-03-01"}`); got["id"] == nil {
		t.Fatalf("add: %v", got)
	}
	run(mom, "upkeep", `{"op":"add","name":"Kids laptop","kind":"computer"}`)
	// Two fit "laptop": it asks.
	if got := run(mom, "upkeep", `{"op":"edit","thing":"laptop","where":"Den"}`); got["ask"] == nil || !strings.Contains(asJSON(got["matches"]), "Kids laptop") || !strings.Contains(asJSON(got["matches"]), "Office laptop") {
		t.Fatalf("ambiguous: %v", got)
	}
	// One change; the rest stays.
	got := run(mom, "upkeep", `{"op":"edit","thing":"office laptop","where":"Den"}`)
	if got["where"] != "Den" || got["make"] != "Acme" || got["warranty"] != "2027-03-01" || got["kind"] != "computer" {
		t.Fatalf("edit kept fields: %v", got)
	}
	if got := run(mom, "upkeep", `{"op":"log","thing":"Office laptop","what":"New battery","cost":90,"date":"2026-11-01","every":"12 months"}`); len(asSlice(got["service"])) != 1 || len(asSlice(got["reminders"])) != 1 {
		t.Fatalf("log: %v", got)
	}
	// A younger child can't change Maintenance.
	if got := run(kid, "upkeep", `{"op":"edit","thing":"Office laptop","where":"My room"}`); got["error"] == nil {
		t.Fatalf("a child changed it: %v", got)
	}
	// Vehicles too: through the vehicle's own handlers.
	e.status("POST", "/api/vehicles", f.mom, map[string]any{"name": "Van", "make": "Ford"})
	if got := run(mom, "upkeep", `{"op":"edit","thing":"van","plate":"ABC 123"}`); got["plate"] != "ABC 123" || got["make"] != "Ford" {
		t.Fatalf("vehicle edit: %v", got)
	}
	// Removing puts it away; restore brings it back with its history.
	if got := run(mom, "upkeep", `{"op":"remove","thing":"Office laptop"}`); got["error"] != nil {
		t.Fatalf("remove: %v", got)
	}
	if got := run(mom, "upkeep", `{"op":"list"}`); len(asSlice(got["putAway"])) != 1 {
		t.Fatalf("list after removing: %v", got)
	}
	if got := run(mom, "upkeep", `{"op":"restore","thing":"office laptop"}`); len(asSlice(got["service"])) != 1 {
		t.Fatalf("restore: %v", got)
	}
	// Progress: add, log, edit (goal only), unlog by day; a name that fits two is asked about.
	if got := run(mom, "progress", `{"op":"add","title":"Reading minutes","unit":"minutes","goal":600}`); got["id"] == nil {
		t.Fatalf("tracker add: %v", got)
	}
	run(mom, "progress", `{"op":"add","title":"Reading books","goal":10}`)
	if got := run(mom, "progress", `{"op":"log","tracker":"reading","value":30}`); got["ask"] == nil {
		t.Fatalf("ambiguous tracker: %v", got)
	}
	run(mom, "progress", `{"op":"log","tracker":"reading minutes","value":30,"date":"2026-12-01"}`)
	got = run(mom, "progress", `{"op":"log","tracker":"reading minutes","value":45,"date":"2026-12-02","note":"a long one"}`)
	if got["current"] != float64(75) {
		t.Fatalf("logged: %v", got)
	}
	if got := run(mom, "progress", `{"op":"edit","tracker":"reading minutes","goal":900}`); got["goal"] != float64(900) || got["unit"] != "minutes" || got["current"] != float64(75) {
		t.Fatalf("tracker edit: %v", got)
	}
	if got := run(mom, "progress", `{"op":"unlog","tracker":"reading minutes","date":"2026-12-01"}`); got["current"] != float64(45) {
		t.Fatalf("unlog: %v", got)
	}
	if got := run(mom, "progress", `{"op":"unlog","tracker":"reading minutes","date":"2026-11-01"}`); got["error"] == nil {
		t.Fatalf("unlogged a day with nothing: %v", got)
	}

	// A save that fails says so and changes nothing.
	if got := run(mom, "upkeep", `{"op":"log","thing":"Office laptop","what":"Fan","date":"next tuesday"}`); got["error"] == nil {
		t.Fatalf("bad date accepted: %v", got)
	}
	if got := run(mom, "progress", `{"op":"log","tracker":"reading minutes"}`); got["error"] == nil {
		t.Fatalf("an entry with no number: %v", got)
	}
	for _, x := range e.app.assets() {
		if x.Name == "Office laptop" && len(x.Service) != 1 {
			t.Fatalf("a failed log changed the history: %+v", x.Service)
		}
	}
	// Undo: what Steward changed is journalled, and putting the files back undoes it.
	journalStart("")
	journalLive(true)
	run(mom, "upkeep", `{"op":"edit","thing":"Office laptop","serial":"SN-9"}`)
	run(mom, "progress", `{"op":"log","tracker":"reading minutes","value":5}`)
	journalLive(false)
	old, _ := journalStop()
	if len(old) < 2 {
		t.Fatalf("journalled %d files, want the thing's note and the tracker's", len(old))
	}
	for path, before := range old {
		if before == nil {
			os.Remove(path)
		} else {
			os.WriteFile(path, []byte(*before), 0o644)
		}
	}
	a, _ := e.app.findAsset(func() string {
		for _, x := range e.app.assets() {
			if x.Name == "Office laptop" {
				return x.ID
			}
		}
		return ""
	}())
	if a.Serial != "" || !strings.EqualFold(a.Where, "Den") {
		t.Fatalf("after undo: %+v", a)
	}
	if got := run(mom, "progress", `{"op":"list"}`); !strings.Contains(asJSON(got), `"current":45`) {
		t.Fatalf("tracker after undo: %v", asJSON(got))
	}
}
