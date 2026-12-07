package main

import (
	"strings"
	"sync"
	"testing"
)

// Ticking off a vehicle's or thing's upkeep chore puts the job in its service history: once,
// however often the tick is sent, not again when the job was logged by hand that day, and
// taken back with the tick. Several ticks at once lose nothing.
func TestUpkeepChoreLogsService(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "tasks": true, "homestead": true, "garage": true, "maintenance": true}, "setupDone": true})
	e.cookie = nil
	st, a := e.status("POST", "/api/assets", f.mom, map[string]any{"name": "Dishwasher", "kind": "appliance"})
	if st != 200 {
		t.Fatalf("add asset: %d %v", st, a)
	}
	aid := a["id"].(string)
	if st, out := e.status("POST", "/api/assets/"+aid+"/service", f.mom, map[string]any{"date": "2026-06-01", "what": "Clean filter", "cost": 0, "every": "month"}); st != 200 {
		t.Fatalf("service: %d %v", st, out)
	}
	st, v := e.status("POST", "/api/vehicles", f.mom, map[string]any{"name": "Van", "kind": "car"})
	if st != 200 {
		t.Fatalf("add vehicle: %d %v", st, v)
	}
	vid := v["id"].(string)
	if st, out := e.status("POST", "/api/vehicles/"+vid+"/service", f.mom, map[string]any{"date": "2026-06-01", "what": "Rotate tyres", "cost": 40, "every": "6 months"}); st != 200 {
		t.Fatalf("vehicle service: %d %v", st, out)
	}
	choreFor := func(prefix string) Chore {
		all, _ := e.app.chores.list(e.app.store.Members(), false)
		for _, c := range all {
			if strings.HasPrefix(c.Source, prefix) {
				return c
			}
		}
		t.Fatalf("no chore for %s", prefix)
		return Chore{}
	}
	count := func(list []ServiceEntry, date, what string) int {
		n := 0
		for _, s := range list {
			if s.Date == date && s.What == what {
				n++
			}
		}
		return n
	}
	ac := choreFor("asset/" + aid + ":")
	// Ticked twice (a retry): one entry.
	for range 2 {
		if st, out := e.status("POST", "/api/chores/"+ac.ID+"/done", f.dad, map[string]any{"date": "2026-07-01"}); st != 200 {
			t.Fatalf("tick: %d %v", st, out)
		}
	}
	got, _ := e.app.findAsset(aid)
	if n := count(got.Service, "2026-07-01", "Clean filter"); n != 1 {
		t.Fatalf("%d entries after two ticks: %+v", n, got.Service)
	}
	if count(got.Service, "2026-06-01", "Clean filter") != 1 {
		t.Fatalf("the earlier entry went: %+v", got.Service)
	}
	// Taken back: gone again; the hand-logged one stays.
	if st, out := e.status("POST", "/api/chores/"+ac.ID+"/undo", f.mom, map[string]any{"date": "2026-07-01"}); st != 200 {
		t.Fatalf("undo: %d %v", st, out)
	}
	got, _ = e.app.findAsset(aid)
	if count(got.Service, "2026-07-01", "Clean filter") != 0 || count(got.Service, "2026-06-01", "Clean filter") != 1 {
		t.Fatalf("after undo: %+v", got.Service)
	}
	// Logged by hand with its cost, then ticked the same day: still one, the cost kept,
	// and taking the tick back doesn't take the hand-logged entry.
	vc := choreFor("vehicle/" + vid + ":")
	if st, _ := e.status("POST", "/api/vehicles/"+vid+"/service", f.mom, map[string]any{"date": "2026-12-01", "what": "Rotate tyres", "cost": 45}); st != 200 {
		t.Fatal("second vehicle service")
	}
	if st, out := e.status("POST", "/api/chores/"+vc.ID+"/done", f.mom, map[string]any{"date": "2026-12-01"}); st != 200 {
		t.Fatalf("tick vehicle chore: %d %v", st, out)
	}
	e.status("POST", "/api/chores/"+vc.ID+"/undo", f.mom, map[string]any{"date": "2026-12-01"})
	gv, _ := e.app.findVehicle(vid)
	kept := false
	for _, x := range gv.Service {
		kept = kept || (x.Date == "2026-12-01" && x.Cost == 45)
	}
	if count(gv.Service, "2026-12-01", "Rotate tyres") != 1 || !kept {
		t.Fatalf("vehicle history: %+v", gv.Service)
	}
	// Ticks and hand-logging at once: every one lands.
	var wg sync.WaitGroup
	days := []string{"2026-08-01", "2026-09-01", "2026-10-01"}
	for _, d := range days {
		wg.Add(2)
		go func() {
			defer wg.Done()
			e.status("POST", "/api/chores/"+ac.ID+"/done", f.mom, map[string]any{"date": d})
		}()
		go func() {
			defer wg.Done()
			e.status("POST", "/api/assets/"+aid+"/service", f.dad, map[string]any{"date": d, "what": "Descale " + d})
		}()
	}
	wg.Wait()
	got, _ = e.app.findAsset(aid)
	for _, d := range days {
		if count(got.Service, d, "Clean filter") != 1 || count(got.Service, d, "Descale "+d) != 1 {
			t.Fatalf("lost a write on %s: %+v", d, got.Service)
		}
	}
	for i := 1; i < len(got.Service); i++ {
		if got.Service[i].Date < got.Service[i-1].Date {
			t.Fatalf("history out of order: %+v", got.Service)
		}
	}
}

// Removing a vehicle puts it away with its fill-ups and services; a parent brings it back
// with its reminders. Renaming one onto another's name is refused, not written over.
func TestVehiclePutAwayAndBack(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "tasks": true, "garage": true}, "setupDone": true})
	e.cookie = nil
	_, v := e.status("POST", "/api/vehicles", f.mom, map[string]any{"name": "Van"})
	vid := v["id"].(string)
	_, other := e.status("POST", "/api/vehicles", f.mom, map[string]any{"name": "Truck"})
	e.status("POST", "/api/vehicles/"+vid+"/service", f.mom, map[string]any{"date": "2026-06-01", "what": "Oil", "cost": 50, "every": "6 months"})
	e.status("POST", "/api/vehicles/"+vid+"/fuel", f.mom, map[string]any{"odometer": 1000, "amount": 10, "cost": 30, "full": true})
	if st, _ := e.status("PUT", "/api/vehicles/"+other["id"].(string), f.mom, map[string]any{"name": "Van"}); st != 409 {
		t.Fatalf("renamed onto another vehicle: %d", st)
	}
	if st, _ := e.status("DELETE", "/api/vehicles/"+vid, f.kid, nil); st != 403 {
		t.Fatalf("a child removed it: %d", st)
	}
	if st, _ := e.status("DELETE", "/api/vehicles/"+vid, f.mom, nil); st != 204 {
		t.Fatalf("remove: %d", st)
	}
	st, list := e.status("GET", "/api/vehicles", f.mom, nil)
	if st != 200 || len(list["vehicles"].([]any)) != 1 || len(list["putAway"].([]any)) != 1 {
		t.Fatalf("after removing: %d %v", st, list)
	}
	all, _ := e.app.chores.list(e.app.store.Members(), false)
	for _, c := range all {
		if strings.HasPrefix(c.Source, "vehicle/"+vid+":") {
			t.Fatal("its reminder carried on")
		}
	}
	if st, _ := e.status("POST", "/api/vehicles", f.mom, map[string]any{"name": "Van"}); st != 409 {
		t.Fatalf("a new vehicle took a put-away one's name: %d", st)
	}
	if st, _ := e.status("POST", "/api/vehicles/"+vid+"/restore", f.kid, nil); st != 403 {
		t.Fatalf("a child brought it back: %d", st)
	}
	st, back := e.status("POST", "/api/vehicles/"+vid+"/restore", f.dad, nil)
	if st != 200 || len(back["service"].([]any)) != 1 || len(back["fuel"].([]any)) != 1 || len(back["reminders"].([]any)) != 1 {
		t.Fatalf("restore: %d %v", st, back)
	}
	if st, _ := e.status("POST", "/api/vehicles/"+vid+"/restore", f.dad, nil); st != 404 {
		t.Fatalf("restored twice: %d", st)
	}
}
