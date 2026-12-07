package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Maintenance gathers the family's homes (Home care), vehicles and other things in one list,
// with what's coming up and what's been spent; existing records stay where they are, and a job
// that comes round is one chore however often it's logged.
func TestMaintenance(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	// A family from before Maintenance, with Home care and Vehicles on: Maintenance is on too.
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "tasks": true, "homestead": true, "garage": true}, "setupDone": true})
	e.cookie = nil
	if !e.app.store.Modules().Enabled["maintenance"] {
		t.Fatal("Maintenance should be on with Home care and Vehicles")
	}
	vault := filepath.Join(filepath.Dir(e.dataFile()), "vault")
	// What was there before: a vehicle note written by hand, and a home with a filter.
	os.MkdirAll(filepath.Join(vault, "Vehicles"), 0o755)
	os.WriteFile(filepath.Join(vault, "Vehicles", "Sienna.md"), []byte("---\ntype: vehicle\nkind: car\n---\n# Sienna\n\nNotes by hand.\n\n## Service\n| Date | Odometer | What | Cost |\n|---|---|---|---|\n| 2026-06-01 | 40000 | Oil change | 60.00 |\n"), 0o644)
	before, _ := os.ReadFile(filepath.Join(vault, "Vehicles", "Sienna.md"))
	if st, out := e.status("PUT", "/api/home", f.mom, map[string]any{"tenure": "own", "features": []string{"furnace"}}); st != 200 {
		t.Fatalf("home: %d %v", st, out)
	}
	// A new kind of thing: the furnace's neighbour, a server in the closet.
	st, a := e.status("POST", "/api/assets", f.mom, map[string]any{"name": "Basement server", "kind": "server", "make": "Acme", "where": "Basement", "warranty": "2027-01-01"})
	if st != 200 {
		t.Fatalf("add asset: %d %v", st, a)
	}
	id := a["id"].(string)
	if st, _ := e.status("POST", "/api/assets", f.kid, map[string]any{"name": "Kid's thing"}); st != 403 {
		t.Fatalf("a child added an asset: %d", st)
	}
	if st, _ := e.status("POST", "/api/assets", f.dad, map[string]any{"name": "basement SERVER"}); st != 409 {
		t.Fatalf("same name: %d", st)
	}
	// Work done, that comes round every 6 months; logged twice, it's still one chore.
	for _, d := range []string{"2026-01-10", "2026-07-10"} {
		if st, out := e.status("POST", "/api/assets/"+id+"/service", f.mom, map[string]any{"date": d, "what": "Replace backup drive", "cost": 80, "every": "6 months"}); st != 200 {
			t.Fatalf("service: %d %v", st, out)
		}
	}
	jobs := 0
	all, _ := e.app.chores.list(e.app.store.Members(), false)
	for _, c := range all {
		if strings.HasPrefix(c.Source, "asset/"+id+":") {
			jobs++
			if c.Due != "2027-01-10" {
				t.Errorf("next due %s, want 2027-01-10", c.Due)
			}
		}
	}
	if jobs != 1 {
		t.Fatalf("%d chores for the job, want 1", jobs)
	}
	// The whole picture.
	st, m := e.status("GET", "/api/maintenance", f.mom, nil)
	if st != 200 {
		t.Fatalf("maintenance: %d %v", st, m)
	}
	kinds := map[string]string{}
	for _, x := range m["assets"].([]any) {
		r := x.(map[string]any)
		kinds[r["name"].(string)] = r["kind"].(string) + "/" + r["area"].(string)
	}
	if kinds["Sienna"] != "car/vehicles" || kinds["Basement server"] != "server/assets" || !strings.HasSuffix(kinds["Home"], "/home") {
		t.Fatalf("assets: %v", kinds)
	}
	up := m["upcoming"].([]any)
	seen := map[string]int{}
	last := ""
	for _, x := range up {
		j := x.(map[string]any)
		seen[j["title"].(string)]++
		if d := j["due"].(string); d < last {
			t.Fatalf("not soonest first: %v", up)
		} else {
			last = d
		}
	}
	for title, n := range seen {
		if n > 1 {
			t.Fatalf("%q is upcoming %d times", title, n)
		}
	}
	if seen["Replace backup drive (Basement server)"] != 1 {
		t.Fatalf("upcoming: %v", seen)
	}
	// The vehicle's note wasn't changed by looking (beyond the id Vehicles always gives a note
	// on first sight, as before Maintenance).
	after, _ := os.ReadFile(filepath.Join(vault, "Vehicles", "Sienna.md"))
	if strings.Join(withoutPrefix(strings.Split(string(after), "\n"), "famlogic_id: "), "\n") != string(before) {
		t.Fatalf("Sienna's note changed:\n%s", after)
	}
	// Changing it keeps its history; renaming moves its note.
	if st, out := e.status("PUT", "/api/assets/"+id, f.dad, map[string]any{"name": "Closet server", "serial": "SN-1"}); st != 200 || len(out["service"].([]any)) != 2 {
		t.Fatalf("change: %d %v", st, out)
	}
	if _, err := os.Stat(filepath.Join(vault, "Assets", "Closet server.md")); err != nil {
		t.Fatal("the note wasn't renamed")
	}
	// Removing it takes its chore off too, and puts it away (it can be brought back).
	if st, _ := e.status("DELETE", "/api/assets/"+id, f.kid, nil); st != 403 {
		t.Fatalf("a child removed it: %d", st)
	}
	if st, _ := e.status("DELETE", "/api/assets/"+id, f.mom, nil); st != 200 {
		t.Fatalf("remove: %d", st)
	}
	all, _ = e.app.chores.list(e.app.store.Members(), false)
	for _, c := range all {
		if strings.HasPrefix(c.Source, "asset/"+id+":") {
			t.Fatal("its chore is still there")
		}
	}
	// Put away, not lost: gone from Maintenance, listed as put away, history and note kept.
	if _, ok := e.app.findAsset(id); ok {
		t.Fatal("still in Maintenance after removing")
	}
	if _, err := os.Stat(filepath.Join(vault, "Assets", "Closet server.md")); err != nil {
		t.Fatal("its note was deleted")
	}
	st, pa := e.status("GET", "/api/assets?putAway=1", f.mom, nil)
	if st != 200 || len(pa["assets"].([]any)) != 1 || len(pa["assets"].([]any)[0].(map[string]any)["service"].([]any)) != 2 {
		t.Fatalf("put away: %d %v", st, pa)
	}
	// Its name stays taken while it's put away (the note keeps the name).
	if st, _ := e.status("POST", "/api/assets", f.mom, map[string]any{"name": "Closet server"}); st != 409 {
		t.Fatalf("a new one took a put-away thing's name: %d", st)
	}
	// Can't be changed or logged while put away; only a parent brings it back.
	if st, _ := e.status("POST", "/api/assets/"+id+"/service", f.mom, map[string]any{"what": "x"}); st != 404 {
		t.Fatalf("logged on a put-away thing: %d", st)
	}
	if st, _ := e.status("POST", "/api/assets/"+id+"/restore", f.kid, nil); st != 403 {
		t.Fatalf("a child brought it back: %d", st)
	}
	if st, out := e.status("POST", "/api/assets/"+id+"/restore", f.dad, nil); st != 200 || len(out["service"].([]any)) != 2 || len(out["reminders"].([]any)) != 1 {
		t.Fatalf("restore: %d %v", st, out)
	}
	if st, _ := e.status("POST", "/api/assets/"+id+"/restore", f.dad, nil); st != 404 {
		t.Fatalf("restored twice: %d", st)
	}
	jobs = 0
	all, _ = e.app.chores.list(e.app.store.Members(), false)
	for _, c := range all {
		if strings.HasPrefix(c.Source, "asset/"+id+":") {
			jobs++
		}
	}
	if jobs != 1 {
		t.Fatalf("%d upkeep chores after bringing it back, want 1", jobs)
	}
	if st, _ := e.status("DELETE", "/api/assets/"+id, f.mom, nil); st != 200 {
		t.Fatal("remove again")
	}
	// Switched off: not there.
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true}, "setupDone": true})
	e.cookie = nil
	if st, _ := e.status("GET", "/api/maintenance", f.mom, nil); st != 403 {
		t.Fatalf("off: %d", st)
	}
}

// The Fuel & Mileage tool opens the same vehicles, with Vehicles itself off.
func TestFuelToolUsesTheVehicles(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "fuel": true}, "setupDone": true})
	e.cookie = nil
	st, v := e.status("POST", "/api/vehicles", f.mom, map[string]any{"name": "Van", "kind": "van"})
	if st != 200 {
		t.Fatalf("add: %d %v", st, v)
	}
	if st, out := e.status("POST", "/api/vehicles/"+v["id"].(string)+"/fuel", f.mom, map[string]any{"date": "2026-12-01", "odometer": 1000, "amount": 10, "cost": 40, "full": true}); st != 200 {
		t.Fatalf("fill: %d %v", st, out)
	}
	if e.app.store.Modules().Enabled["maintenance"] {
		t.Fatal("the fuel tool alone doesn't switch on Maintenance")
	}
}

// Progress trackers: the family's for everyone; someone's own for them alone (an admin in
// Admin Mode reaches a child's, never another grown-up's); totals and goals worked out.
func TestProgressTracker(t *testing.T) {
	f := newDeleteFamily(t) // Gran is an admin
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "progress": true}, "setupDone": true})
	e.cookie = nil
	st, fam := e.status("POST", "/api/progress", f.mom, map[string]any{"title": "Holiday fund", "unit": "$", "goal": 500})
	if st != 200 {
		t.Fatalf("add: %d %v", st, fam)
	}
	fid := fam["id"].(string)
	for _, v := range []float64{100, 50.5} {
		if st, out := e.status("POST", "/api/progress/"+fid+"/entries", f.dad, map[string]any{"value": v, "note": "saved"}); st != 200 {
			t.Fatalf("entry: %d %v", st, out)
		}
	}
	_, got := e.status("GET", "/api/progress", f.teen, nil)
	var h map[string]any
	for _, x := range got["trackers"].([]any) {
		if x.(map[string]any)["id"] == fid {
			h = x.(map[string]any)
		}
	}
	if h == nil || h["current"] != 150.5 || h["percent"] != 30.1 {
		t.Fatalf("the teen sees: %v", got)
	}
	// Mom's own weight: hers alone.
	_, mine := e.status("POST", "/api/progress", f.mom, map[string]any{"title": "Mom weight", "unit": "kg", "count": "latest", "mine": true})
	mid := mine["id"].(string)
	e.status("POST", "/api/progress/"+mid+"/entries", f.mom, map[string]any{"value": 70, "date": "2026-11-01"})
	_, out := e.status("POST", "/api/progress/"+mid+"/entries", f.mom, map[string]any{"value": 68.5, "date": "2026-12-01"})
	if out["current"] != 68.5 {
		t.Fatalf("latest: %v", out)
	}
	sees := func(tok, id string) bool {
		_, got := e.status("GET", "/api/progress", tok, nil)
		for _, x := range got["trackers"].([]any) {
			if x.(map[string]any)["id"] == id {
				return true
			}
		}
		return false
	}
	if sees(f.dad, mid) || sees(f.gran, mid) {
		t.Fatal("another grown-up sees Mom's own")
	}
	if st, _ := e.status("POST", "/api/progress/"+mid+"/entries", f.dad, map[string]any{"value": 1}); st != 404 {
		t.Fatalf("Dad added to Mom's own: %d", st)
	}
	// Admin Mode: Gran starts one for the teen, and reaches it; not Mom's.
	_, granTeen := e.status("POST", "/api/progress?adminMode=1", f.gran, map[string]any{"title": "Teen reading", "unit": "minutes", "goal": 600, "for": f.teenID})
	if granTeen["who"] != f.teenID {
		t.Fatalf("for the teen: %v", granTeen)
	}
	tid := granTeen["id"].(string)
	if !sees(f.teen, tid) || sees(f.mom, tid) {
		t.Fatal("the teen's own should be theirs (and Gran's in Admin Mode), not Mom's")
	}
	if sees(f.gran, tid) {
		t.Fatal("Gran sees it without Admin Mode")
	}
	_, inMode := e.status("GET", "/api/progress?adminMode=1", f.gran, nil)
	found := false
	for _, x := range inMode["trackers"].([]any) {
		found = found || x.(map[string]any)["id"] == tid
		if x.(map[string]any)["id"] == mid {
			t.Fatal("Admin Mode reaches Mom's own")
		}
	}
	if !found {
		t.Fatal("Gran in Admin Mode doesn't see the teen's")
	}
	// Deleting goes by who made it.
	if st, _ := e.status("DELETE", "/api/progress/"+fid, f.dad, nil); st != 403 {
		t.Fatalf("Dad deleted Mom's family tracker: %d", st)
	}
	if st, _ := e.status("DELETE", "/api/progress/"+fid, f.mom, nil); st != 200 {
		t.Fatalf("Mom deletes hers: %d", st)
	}
	// Removing puts it away: gone from the list, kept with its entries, and back again (by whoever
	// could remove it). Its name stays taken meanwhile.
	if sees(f.teen, fid) {
		t.Fatal("a removed tracker is still listed")
	}
	if st, _ := e.status("POST", "/api/progress", f.mom, map[string]any{"title": "Holiday fund"}); st != 409 {
		t.Fatalf("a second Holiday fund while one is put away: %d", st)
	}
	_, away := e.status("GET", "/api/progress?putAway=1", f.mom, nil)
	if !strings.Contains(asJSON(away), fid) {
		t.Fatalf("not among the put away: %v", away)
	}
	if st, _ := e.status("POST", "/api/progress/"+fid+"/restore", f.dad, nil); st != 403 {
		t.Fatalf("Dad brought back Mom's: %d", st)
	}
	mom, _ := e.app.store.MemberByID(f.momID)
	if r, _ := e.app.runCall(mom, "progress", `{"op":"restore","tracker":"holiday"}`); !strings.Contains(asJSON(r), `"current":150.5`) {
		got := asJSON(r)
		t.Fatalf("Steward restore (entries kept): %s", got)
	}
	if !sees(f.teen, fid) {
		t.Fatal("not back")
	}
	if r, _ := e.app.runCall(mom, "progress", `{"op":"remove","tracker":"Holiday fund"}`); !strings.Contains(asJSON(r), "putAway") {
		got := asJSON(r)
		t.Fatalf("Steward remove: %s", got)
	}
	// The kid (younger) looks but doesn't start one for the family.
	if st, _ := e.status("POST", "/api/progress", f.kid, map[string]any{"title": "Kid fund"}); st != 403 {
		t.Fatalf("a younger child started a family tracker: %d", st)
	}
	// Steward's notes can't read Mom's own either.
	vaultRel := "Trackers/Mom weight.md"
	dad, _ := e.app.store.MemberByID(f.dadID)
	if res := asJSON(stewardTool("read_note")(e.app, dad, map[string]any{"path": vaultRel})); !strings.Contains(res, "someone else's own tracker") {
		t.Fatalf("Steward read Mom's own tracker for Dad: %s", res)
	}
}

// withoutPrefix: lines without those starting with prefix.
func withoutPrefix(lines []string, prefix string) []string {
	out := []string{}
	for _, l := range lines {
		if !strings.HasPrefix(l, prefix) {
			out = append(out, l)
		}
	}
	return out
}
