package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// Does FamLogic work with each module off? A made-up family uses every module (moduleUse); then
// each module is switched off while the rest are used, is used with nothing else on, and is
// switched off and on again with a while in between.

// use is one thing the family does. It must work whenever its module is on, whatever else is.
type use struct {
	module string
	method string
	path   string
	body   any
}

// moduleUse goes through each module's main things as a parent. on says which modules to use.
// It returns every answer that wasn't a success.
func moduleUse(f *chatFamily, on func(string) bool) (failed []string) {
	e := f.e
	ids := map[string]string{} // "<key>" → id, for the paths below
	do := func(module, key, method, path string, body any) {
		if !on(module) {
			return
		}
		for k, v := range ids {
			path = strings.ReplaceAll(path, "<"+k+">", v)
		}
		st, out := e.status(method, path, f.mom, body)
		if st >= 300 {
			failed = append(failed, fmt.Sprintf("%s: %s %s: %d %v", module, method, path, st, out))
			return
		}
		if id, ok := out["id"].(string); ok && key != "" {
			ids[key] = id
		}
	}
	day := time.Now().Format("2006-01-02")
	circle := e.app.store.Circles()[0].ID
	do("thereabouts", "fence", "POST", "/api/places", map[string]any{"circleId": circle, "name": "Library", "lat": 10.0, "lon": 2.0, "radius": 150})
	do("thereabouts", "", "POST", "/api/checkplans", map[string]any{"memberId": f.kidID, "placeId": ids["fence"], "days": []int{1}, "from": "08:00", "until": "08:45"})
	do("thereabouts", "", "POST", "/api/checkin", map[string]any{"note": "here"})
	do("chat", "", "POST", "/api/chat/family/messages", map[string]any{"text": "Dinner at 6"})
	do("calendar", "event", "POST", "/api/events", map[string]any{"title": "Swimming", "start": day + "T10:00", "end": day + "T11:00"})
	do("todos", "list", "POST", "/api/lists", map[string]any{"title": "Packing"})
	do("todos", "", "POST", "/api/lists/<list>/items", map[string]any{"text": "Towels"})
	do("chores", "chore", "POST", "/api/chores", map[string]any{"title": "Dishes", "who": []string{f.teenID}, "stars": 2, "every": "day"})
	do("chores", "", "POST", "/api/chores/<chore>/done", map[string]any{"by": f.teenID})
	do("chores", "", "POST", "/api/rewards", map[string]any{"title": "Film night", "cost": 5})
	do("routines", "routine", "POST", "/api/routines", map[string]any{"title": "Bedtime", "who": []string{f.kidID}, "items": []string{"Bath", "Teeth"}})
	do("routines", "", "POST", "/api/routines/<routine>/start", map[string]any{"who": []string{f.kidID}})
	do("meals", "recipe", "POST", "/api/recipes", map[string]any{"title": "Lasagne", "ingredients": []string{"Pasta sheets"}, "method": "Layer and bake."})
	do("meals", "", "PUT", "/api/meals/"+isoWeek(time.Now()), map[string]any{"date": day, "meal": "Dinner", "text": "Lasagne", "dish": "Lasagne"})
	do("meals", "", "POST", "/api/pantry", map[string]any{"name": "Rice", "qty": 1})
	do("homestead", "", "PUT", "/api/home", map[string]any{"tenure": "own", "features": []string{"smoke"}, "bins": "thu"})
	do("garage", "van", "POST", "/api/vehicles", map[string]any{"name": "Van", "kind": "van"})
	do("garage", "", "POST", "/api/vehicles/<van>/service", map[string]any{"what": "Oil change", "every": "6 months"})
	do("fuel", "car", "POST", "/api/vehicles", map[string]any{"name": "Car", "kind": "car"})
	do("fuel", "", "POST", "/api/vehicles/<car>/fuel", map[string]any{"amount": 10, "cost": 30, "odometer": 1000})
	do("maintenance", "asset", "POST", "/api/assets", map[string]any{"name": "Fridge", "kind": "appliance"})
	do("maintenance", "", "POST", "/api/assets/<asset>/service", map[string]any{"what": "Clean the coils", "every": "6 months"})
	do("profiles", "", "PUT", "/api/profiles/"+f.kidID, map[string]any{"profile": map[string]string{"Birthday": "2019-04-02"}})
	do("ledger", "", "POST", "/api/budget/bills", map[string]any{"name": "Water", "amount": "20", "day": 5})
	do("progress", "tracker", "POST", "/api/progress", map[string]any{"title": "Holiday savings", "unit": "$", "goal": 100})
	do("progress", "", "POST", "/api/progress/<tracker>/entries", map[string]any{"value": 10})
	do("meetings", "meeting", "POST", "/api/meetings", map[string]any{"title": "Sunday", "slides": []map[string]any{{"title": "Jobs"}}})
	do("weatheralerts", "", "PUT", "/api/weather/alerts", map[string]any{"on": false})
	for _, g := range moduleReads {
		do(g[0], "", "GET", g[1], nil)
	}
	for _, p := range coreReads {
		do("", "", "GET", p, nil)
	}
	return failed
}

// What each module shows, and what everyone sees whatever's on.
var moduleReads = [][2]string{
	{"thereabouts", "/api/checkplans"}, {"thereabouts", "/api/reminders"}, {"chat", "/api/chat"}, {"chat", "/api/chat/family/messages"},
	{"calendar", "/api/events"}, {"calendar", "/api/calendar/feeds"}, {"todos", "/api/lists"}, {"chores", "/api/chores"}, {"chores", "/api/rewards"},
	{"chores", "/api/barters"}, {"routines", "/api/routines"}, {"meals", "/api/meals"}, {"meals", "/api/pantry"}, {"homestead", "/api/home"},
	{"garage", "/api/vehicles"}, {"fuel", "/api/vehicles"}, {"maintenance", "/api/maintenance"}, {"maintenance", "/api/assets"}, {"profiles", "/api/profiles"},
	{"ledger", "/api/budget/bills"}, {"progress", "/api/progress"}, {"meetings", "/api/meetings"}, {"weatheralerts", "/api/weather/alerts"}, {"screentime", "/api/launcher/screen-report"},
}

var coreReads = []string{"/api/members", "/api/feed", "/api/display/board", "/api/launcher", "/api/board", "/api/wrapup", "/api/me/access", "/api/modules"}

// offGroups: every module, with those that can only go off together.
func offGroups() [][]string {
	groups := [][]string{{"tasks", "todos", "chores", "routines"}, {"homestead", "garage", "maintenance"}}
	for _, m := range allModules {
		if !slices.Contains(groups[0], m.ID) && m.ID != "maintenance" {
			groups = append(groups, []string{m.ID})
		}
	}
	return groups
}

func onNow(e *testEnv) func(string) bool {
	on := e.app.store.Modules().Enabled
	return func(id string) bool { return id == "" || on[id] }
}

func TestEverythingElseWorksWithAModuleOff(t *testing.T) {
	for _, off := range append(offGroups(), nil) {
		t.Run(strings.Join(off, "+"), func(t *testing.T) {
			t.Parallel()
			f := newChatFamily(t)
			allModulesOn(t, f.e, off...)
			for _, bad := range moduleUse(f, onNow(f.e)) {
				t.Error(bad)
			}
		})
	}
}

func TestEachModuleWorksAlone(t *testing.T) {
	for _, only := range offGroups() {
		t.Run(strings.Join(only, "+"), func(t *testing.T) {
			t.Parallel()
			f := newChatFamily(t)
			on := map[string]bool{}
			for _, id := range only {
				on[id] = true
			}
			if err := f.e.app.store.SetModules(on, true); err != nil {
				t.Fatal(err)
			}
			for _, bad := range moduleUse(f, onNow(f.e)) {
				t.Error(bad)
			}
		})
	}
}

// everyJobOnce runs what the server does by itself each minute.
func everyJobOnce(s *Server, now time.Time) {
	s.remindChores(&choreReminders{sent: map[string]bool{}}, now)
	s.store.SetRoutinesOn(s.noticeRoutineEnds(s.store.RoutinesOn(), now))
	s.choreEndsAt(now)
	s.taskEndsAt(now)
	s.store.checkPlansAt(&checkWatch{reminded: map[string]bool{}, missed: map[string]bool{}}, now)
	s.store.confirmArrivals(now)
	s.sendChatSummaries(now)
	s.store.CheckSilence(time.Hour)
}

// Off, a few minutes' work by the server, and on again: each module shows just what it did.
func TestOffAndOnAgainLosesNothing(t *testing.T) {
	for _, off := range offGroups() {
		t.Run(strings.Join(off, "+"), func(t *testing.T) {
			t.Parallel()
			f := newChatFamily(t)
			e := f.e
			allModulesOn(t, e)
			if bad := moduleUse(f, onNow(e)); len(bad) > 0 {
				t.Fatal(bad)
			}
			shown := func() map[string]string {
				out := map[string]string{}
				for _, g := range moduleReads {
					_, v := e.status("GET", g[1], f.mom, nil)
					b, _ := json.Marshal(v)
					out[g[1]] = string(b)
				}
				return out
			}
			everyJobOnce(e.app, time.Now())
			before := shown()
			allModulesOn(t, e, off...)
			everyJobOnce(e.app, time.Now())
			allModulesOn(t, e)
			everyJobOnce(e.app, time.Now())
			for path, now := range shown() {
				if now != before[path] {
					t.Errorf("%s changed\nbefore %s\nafter  %s", path, before[path], now)
				}
			}
		})
	}
}
