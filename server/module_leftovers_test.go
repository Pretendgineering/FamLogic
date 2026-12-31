package main

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// What an off module leaves behind elsewhere: alerts, the timeline, Steward, and other modules
// that hand it things.

// Every kind of event belongs to a module or is core, and so does every Steward action.
func TestEveryEventAndActionHasAnOwner(t *testing.T) {
	files, _ := os.ReadDir(".")
	kind := regexp.MustCompile(`\bEvent[A-Z]\w* *= *"([a-z_]+)"`)
	n := 0
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".go") || strings.HasSuffix(f.Name(), "_test.go") {
			continue
		}
		b, _ := os.ReadFile(f.Name())
		for _, m := range kind.FindAllStringSubmatch(string(b), -1) {
			n++
			if _, owned := eventModules[m[1]]; owned == slices.Contains(coreEvents, m[1]) {
				t.Errorf("event %q (%s) should be in one place in module_registry.go: a module's Events or coreEvents", m[1], f.Name())
			}
		}
	}
	if n < 30 {
		t.Fatalf("only %d kinds of event seen", n)
	}
	for _, tool := range assistantTools {
		if _, owned := toolModules[tool.name]; owned == slices.Contains(coreTools, tool.name) {
			t.Errorf("Steward's %q should be in one place in module_registry.go: a module's Tools or coreTools", tool.name)
		}
	}
	for name := range toolModules {
		if toolByName(name) == nil {
			t.Errorf("%q is listed, but Steward has no such action", name)
		}
	}
}

func TestOffModulesAlertsAreNotDelivered(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	allModulesOn(t, e)
	if bad := moduleUse(f, onNow(e)); len(bad) > 0 {
		t.Fatal(bad)
	}
	kinds := func(token string) map[string]bool {
		out := map[string]bool{}
		_, m := e.do("GET", "/api/members?since=0", token, nil)
		for _, ev := range m["events"].([]any) {
			out[ev.(map[string]any)["type"].(string)] = true
		}
		return out
	}
	if k := kinds(f.teen); !k[EventChore] || !k[EventChat] || !k[EventCheckIn] {
		t.Fatalf("expected alerts: %v", k)
	}
	allModulesOn(t, e, "tasks", "todos", "chores", "routines", "chat")
	if k := kinds(f.teen); k[EventChore] || k[EventChat] || !k[EventCheckIn] {
		t.Fatalf("with Tasks and Chat off: %v", k)
	}
	_, feed := e.do("GET", "/api/feed", f.mom, nil)
	for _, it := range feed["items"].([]any) {
		if ty := it.(map[string]any)["type"]; ty == EventChoreDone {
			t.Fatalf("a chore on the timeline with Tasks off: %v", it)
		}
	}
}

func TestStewardOffersOnlyWhatsOn(t *testing.T) {
	f := newChatFamily(t)
	s := f.e.app
	mom, _ := s.store.MemberByID(f.momID)
	offered := func(action, skill string) (tool, inIndex bool) {
		names := s.skillTools()[1]["function"].(map[string]any)["parameters"].(map[string]any)["properties"].(map[string]any)["action"].(map[string]any)["enum"].([]string)
		return slices.Contains(names, action), strings.Contains(s.assistantCore(false), "- "+skill+":") && strings.Contains(s.skillIndex([]string{"meals", "chores"}), "- "+skill+":")
	}
	allModulesOn(t, f.e)
	if a, b := offered("plan_meal", "meals"); !a || !b {
		t.Fatalf("Meals on: %v %v", a, b)
	}
	allModulesOn(t, f.e, "meals")
	if a, b := offered("plan_meal", "meals"); a || b {
		t.Fatalf("Meals off: %v %v", a, b)
	}
	if len(s.fullTools()) >= len(assistantTools) {
		t.Fatal("the full list still has Meals' actions")
	}
	if slices.Contains(s.guessSkills("add a recipe for tacos", "meals"), "meals") {
		t.Fatal("guessed an off skill")
	}
	for _, call := range [][2]string{{"act", `{"action":"list_meals"}`}, {"list_meals", `{}`}, {"open_skill", `{"name":"meals"}`}} {
		out, _ := s.runCall(mom, call[0], call[1])
		if m, _ := out.(map[string]any); m == nil || m["error"] == nil {
			t.Errorf("%v with Meals off: %v", call, out)
		}
	}
}

// Ending a meeting with Tasks off: its jobs and points wait on the slides instead of vanishing.
func TestMeetingJobsWaitForTasks(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	allModulesOn(t, e, "tasks", "todos", "chores", "routines")
	_, m := e.status("POST", "/api/meetings", f.mom, map[string]any{"title": "Sunday", "slides": []map[string]any{{"title": "Jobs"}}})
	at := "/api/meetings/" + m["meeting"].(map[string]any)["id"].(string)
	if st, out := e.status("POST", at+"/slides/0/jobs", f.mom, map[string]any{"text": "Rake leaves", "who": f.teenID}); st >= 300 {
		t.Fatalf("job: %d %v", st, out)
	}
	if st, out := e.status("POST", at+"/slides/0/stars", f.mom, map[string]any{"who": f.teenID, "stars": 3}); st >= 300 {
		t.Fatalf("stars: %d %v", st, out)
	}
	_, out := e.status("POST", at+"/end", f.mom, nil)
	if a := out["applied"].(map[string]any); a["jobs"].(float64) != 0 || a["stars"].(float64) != 0 || len(out["waiting"].([]any)) == 0 {
		t.Fatalf("with Tasks off: %v", out)
	}
	allModulesOn(t, e)
	_, out = e.status("POST", at+"/end", f.mom, nil)
	if a := out["applied"].(map[string]any); a["jobs"].(float64) != 1 || a["stars"].(float64) != 3 {
		t.Fatalf("with Tasks on again: %v", out)
	}
}

func TestRecipeDoesNotShopWithTasksOff(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	allModulesOn(t, e, "tasks", "todos", "chores", "routines")
	_, rc := e.status("POST", "/api/recipes", f.mom, map[string]any{"title": "Lasagne", "ingredients": []string{"Pasta sheets"}, "method": "Bake."})
	if st, out := e.status("POST", "/api/recipes/"+rc["id"].(string)+"/shop", f.mom, nil); st != 403 || out["reason"] != "module_off" {
		t.Fatalf("shopping with nowhere to put it: %d %v", st, out)
	}
	if l := e.app.lists.all(e.app.store.Members()); len(l) != 0 {
		t.Fatalf("made a list: %v", l)
	}
}

// Chores off for a week: a daily chore with a cutoff isn't marked missed for the days nobody
// could do it.
func TestTimeOffIsNotMissed(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	allModulesOn(t, e)
	_, c := e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Dishes", "who": []string{f.teenID}, "every": "day", "ends": "18:00"})
	id := c["id"].(string)
	allModulesOn(t, e, "tasks", "todos", "chores", "routines")
	old := familyDay(time.Now()).AddDate(0, 0, -7).Format(dayLayout)
	if _, err := e.app.chores.update(id, ChoreInput{Due: &old}, e.app.store.Members()); err != nil {
		t.Fatal(err)
	}
	e.cookie = f.owner
	if st, _ := e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"tasks": true}}); st != 200 {
		t.Fatalf("on again: %d", st)
	}
	e.cookie = nil
	e.app.choreEndsAt(time.Now())
	list, _ := e.app.chores.list(e.app.store.Members(), false)
	if len(list) != 1 || len(list[0].Missed) != 0 || list[0].Due < today() {
		t.Fatalf("after a week off: %+v", list)
	}
}

// Home care, Vehicles and Maintenance keep their upkeep as chores and calendar events. With Tasks
// and Calendar off they write neither, still save their own things, and catch up when back on.
func TestUpkeepLeavesOffModulesAlone(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	tasks := []string{"tasks", "todos", "chores", "routines"}
	allModulesOn(t, e, append(tasks, "calendar")...)
	if bad := moduleUse(f, onNow(e)); len(bad) > 0 {
		t.Fatal(bad)
	}
	members := e.app.store.Members()
	count := func() (int, int) {
		all, _ := e.app.chores.list(members, false)
		return len(all), len(e.app.cal.all(members))
	}
	if c, ev := count(); c != 0 || ev != 0 {
		t.Fatalf("with Tasks and Calendar off: %d chores and %d events were made", c, ev)
	}
	allModulesOn(t, e, tasks...)
	e.app.modulesBack()
	if c, ev := count(); c != 0 || ev == 0 {
		t.Fatalf("Calendar on again: %d chores, %d events", c, ev)
	}
	allModulesOn(t, e)
	e.app.modulesBack()
	c, _ := count()
	if c < 4 { // smoke alarms, trash day, the van's oil and the fridge's coils
		t.Fatalf("Tasks on again: %d chores", c)
	}
	e.app.modulesBack()
	if again, _ := count(); again != c {
		t.Fatalf("made twice: %d then %d", c, again)
	}
}

// Dates given, and a property removed, while Tasks is off count once it's on again.
func TestHomeChangesWaitForTasks(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	tasks := []string{"tasks", "todos", "chores", "routines"}
	due := func() map[string]string {
		out := map[string]string{}
		all, _ := e.app.chores.list(e.app.store.Members(), false)
		for _, c := range all {
			out[c.Source] = c.Due
		}
		return out
	}
	allModulesOn(t, e)
	_, cabin := e.status("POST", "/api/home/properties", f.mom, map[string]any{"name": "Cabin", "kind": "cabin"})
	id := cabin["id"].(string)
	if st, out := e.status("PUT", "/api/home?property="+id, f.mom, map[string]any{"features": []string{"smoke"}}); st != 200 {
		t.Fatalf("cabin: %d %v", st, out)
	}
	if len(due()) == 0 {
		t.Fatal("the cabin has no chores")
	}
	allModulesOn(t, e, tasks...)
	start := familyDay(time.Now()).AddDate(0, 0, 40).Format(dayLayout)
	if st, out := e.status("PUT", "/api/home", f.mom, map[string]any{"features": []string{"smoke"}, "startOn": map[string]string{"smoke-test": start}}); st != 200 {
		t.Fatalf("home: %d %v", st, out)
	}
	if st, _ := e.status("DELETE", "/api/home/properties/"+id, f.mom, nil); st != 204 {
		t.Fatalf("remove the cabin: %d", st)
	}
	allModulesOn(t, e)
	e.app.modulesBack()
	got := due()
	if got[homeSource(mainHome)+"smoke-test"] != start {
		t.Errorf("the start date given was lost: %v", got)
	}
	for src := range got {
		if strings.HasPrefix(src, homeSource(id)) {
			t.Errorf("a chore for the removed cabin: %s", src)
		}
	}
}
