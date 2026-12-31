package main

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

// allModulesOn switches every module on, except the ones named.
func allModulesOn(t *testing.T, e *testEnv, except ...string) {
	t.Helper()
	on := map[string]bool{}
	for _, m := range allModules {
		on[m.ID] = true
	}
	for _, id := range except {
		on[id] = false
	}
	if err := e.app.store.SetModules(on, true); err != nil {
		t.Fatal(err)
	}
}

func routeParts(pattern string) (method, path string) {
	method, path, _ = strings.Cut(pattern, " ")
	return method, path
}

// Every route belongs to a module or is core, and nothing in either list is left over.
func TestEveryRouteHasAnOwner(t *testing.T) {
	e := newEnv(t)
	if len(e.app.routes) < 200 {
		t.Fatalf("only %d routes seen", len(e.app.routes))
	}
	for _, p := range e.app.routes {
		if _, path := routeParts(p); path != "" {
			if _, listed := routeOwners(path); !listed {
				t.Errorf("%s belongs to no module: add it to module_registry.go", p)
			}
		}
	}
	prefixes := append([]string{}, coreRoutes...)
	for _, m := range allModules {
		prefixes = append(prefixes, m.Routes...)
	}
	for _, c := range prefixes {
		used := false
		for _, p := range e.app.routes {
			_, path := routeParts(p)
			_, under := pathUnder(path, c)
			used = used || under
		}
		if !used {
			t.Errorf("%s is listed, but no route is under it", c)
		}
	}
}

var pathVar = regexp.MustCompile(`\{\w+\}`)

// With a module off, each of its routes says so, to a parent and to the console; everyone
// else's routes don't. Someone who isn't signed in learns nothing about what's on.
func TestOffModulesRefuseEveryRoute(t *testing.T) {
	// Switched together, or sharing routes: off as one.
	together := [][]string{{"tasks", "todos", "chores", "routines"}, {"garage", "fuel"}, {"homestead", "garage", "maintenance", "fuel"}}
	for _, m := range allModules {
		if len(m.Routes) > 0 {
			together = append(together, []string{m.ID})
		}
	}
	for _, off := range together {
		t.Run(strings.Join(off, "+"), func(t *testing.T) {
			t.Parallel()
			offRefuses(t, off)
		})
	}
}

func offRefuses(t *testing.T, off []string) {
	f := newChatFamily(t)
	e := f.e
	allModulesOn(t, e, off...)
	on := e.app.store.Modules().Enabled
	for _, p := range e.app.routes {
		method, path := routeParts(p)
		owners, _ := routeOwners(path)
		if path == "/mcp" || path == "/api/events/wait" || path == "/api/tasks/changes" || path == "/api/me" || strings.HasPrefix(path, "/api/admin/log") || path == "/api/admin/owner" {
			continue // its own key check (TestAPIModuleSplit); long waits; signing out
		}
		want := len(owners) > 0
		for _, o := range owners {
			want = want && !on[o.ID]
		}
		if !want && method != "GET" {
			continue
		}
		target := pathVar.ReplaceAllString(path, "x")
		token := f.mom
		if strings.HasPrefix(path, "/api/admin/") {
			token, e.cookie = "", f.owner
		}
		st, out := e.status(method, target, token, map[string]any{})
		e.cookie = nil
		if got := st == 403 && out["reason"] == "module_off"; got != want {
			t.Errorf("%v off: %s answered %d %v, want refused: %v", off, p, st, out, want)
		}
		if want && !strings.HasPrefix(path, "/api/chat-media") {
			if st, _ := e.status(method, target, "", map[string]any{}); st != 401 {
				t.Errorf("%v off, not signed in: %s answered %d", off, p, st)
			}
		}
	}
}

// Steward and a display's board go through the same gate.
func TestOffModulesRefuseSteward(t *testing.T) {
	f := newChatFamily(t)
	allModulesOn(t, f.e, "profiles")
	mom, _ := f.e.app.store.MemberByID(f.momID)
	out, _ := f.e.app.callAs(mom, f.e.app.handleProfiles, "GET", "/api/profiles", nil, nil).(map[string]any)
	if out["status"] != 403 {
		t.Fatalf("Steward read an off module: %v", out)
	}
}

func seen(t *testing.T, e *testEnv, token, id string) map[string]any {
	t.Helper()
	_, out := e.do("GET", "/api/members", token, nil)
	for _, m := range out["members"].([]any) {
		if m := m.(map[string]any); m["id"] == id {
			return m
		}
	}
	t.Fatalf("%s isn't there", id)
	return nil
}

func hasLoc(m map[string]any) bool { return m["loc"] != nil }

// Map off: nobody's whereabouts are taken in or shown, an SOS still says where, and it's all
// back when Map is.
func TestMapOffAndOnAgain(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	allModulesOn(t, e)
	now := time.Now().UnixMilli()
	fix := func(lat float64, at int64) map[string]any {
		return map[string]any{"lat": lat, "lon": 2.0, "accuracy": 5, "time": at, "battery": 50}
	}
	circle := e.app.store.Circles()[0].ID
	if st, out := e.status("POST", "/api/places", f.mom, map[string]any{"circleId": circle, "name": "Home", "lat": 10.0, "lon": 2.0, "radius": 150}); st >= 300 {
		t.Fatalf("fence: %d %v", st, out)
	}
	if st, _ := e.status("POST", "/api/location", f.dad, fix(10, now-2*3600_000)); st != 204 {
		t.Fatalf("location: %d", st)
	}
	e.status("POST", "/api/checkin", f.dad, map[string]any{"note": "here"})
	if !hasLoc(seen(t, e, f.mom, f.dadID)) {
		t.Fatal("dad should be on the map")
	}
	before := e.app.store.Members()

	allModulesOn(t, e, "thereabouts")
	for _, who := range []string{f.mom, f.dad} {
		if m := seen(t, e, who, f.dadID); hasLoc(m) || m["place"] != nil && m["place"] != "" {
			t.Fatalf("shown with Map off: %v", m)
		}
	}
	e.cookie = f.owner
	_, adm := e.do("GET", "/api/admin/members", "", nil)
	e.cookie = nil
	for _, m := range adm["members"].([]any) {
		if hasLoc(m.(map[string]any)) {
			t.Fatalf("console shows where someone is: %v", m)
		}
	}
	_, feed := e.do("GET", "/api/feed", f.mom, nil)
	if n := len(feed["items"].([]any)); n != 0 {
		t.Fatalf("Map's items on the timeline: %v", feed)
	}
	// Phones that still send aren't refused (the reply carries alerts), but nothing is kept.
	if st, out := e.status("POST", "/api/location?since=0", f.dad, fix(20, now-3600_000)); st != 200 || out["events"] == nil {
		t.Fatalf("a phone sending: %d %v", st, out)
	}
	if dad, _ := e.app.store.MemberByID(f.dadID); dad.Loc.Lat != 10 {
		t.Fatal("a location was taken in with Map off")
	}
	// A pick-up request doesn't give away the last place either.
	e.status("POST", "/api/requests", f.dad, map[string]any{"to": f.momID, "kind": "pickup"})
	evs, _ := e.app.store.EventsFor(f.momID, 0)
	if r := evs[len(evs)-1]; r.Type != EventRequest || r.Lat != 0 || r.Place != "" {
		t.Fatalf("request: %+v", r)
	}

	// SOS without a location: it gets through, and doesn't point at where he was two hours ago.
	if st, _ := e.status("POST", "/api/sos", f.dad, map[string]any{}); st >= 300 {
		t.Fatalf("SOS: %d", st)
	}
	evs, _ = e.app.store.EventsFor(f.momID, 0)
	if s := evs[len(evs)-1]; s.Type != EventSOS || s.Lat != 0 {
		t.Fatalf("SOS event: %+v", s)
	}
	if hasLoc(seen(t, e, f.mom, f.dadID)) {
		t.Fatal("an old location shown during an SOS")
	}
	// Where he is now is shown while it's on, and only then.
	e.status("POST", "/api/location", f.dad, fix(30, now))
	if !hasLoc(seen(t, e, f.mom, f.dadID)) {
		t.Fatal("an SOS should show where he is")
	}
	if hasLoc(seen(t, e, f.dad, f.momID)) {
		t.Fatal("one person's SOS showed someone else")
	}
	e.status("POST", "/api/sos/end", f.dad, nil)
	if hasLoc(seen(t, e, f.mom, f.dadID)) {
		t.Fatal("still shown after the SOS")
	}

	// On again: fences and choices as they were.
	allModulesOn(t, e)
	if _, out := e.do("GET", "/api/members", f.mom, nil); len(out["places"].([]any)) != 1 {
		t.Fatalf("fences: %v", out["places"])
	}
	for i, m := range e.app.store.Members() {
		if m.TrailHours != before[i].TrailHours || m.TripDays != before[i].TripDays || len(m.Presence) != len(before[i].Presence) {
			t.Fatalf("%s changed: %+v", m.Name, m)
		}
	}
	if !hasLoc(seen(t, e, f.mom, f.dadID)) {
		t.Fatal("Map is on again")
	}
	_, feed = e.do("GET", "/api/feed", f.mom, nil)
	if len(feed["items"].([]any)) == 0 {
		t.Fatal("the timeline should have its check-in back")
	}
}

// Map off: no "hasn't arrived" for a child nobody could see arrive, and no quiet-phone alerts.
func TestMapOffStopsItsAlerts(t *testing.T) {
	f := newChatFamily(t)
	st := f.e.app.store
	allModulesOn(t, f.e)
	p, err := st.CreatePlace("", Place{Name: "School", Lat: 1, Lon: 1, Radius: 100, CircleID: st.Circles()[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddCheckPlan(CheckPlan{MemberID: f.kidID, PlaceID: p.ID, Days: []int{0, 1, 2, 3, 4, 5, 6}, From: "08:00", Until: "08:45", By: f.momID}); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2030, 1, 7, 8, 50, 0, 0, time.Local)
	missed := func() int {
		st.checkPlansAt(&checkWatch{reminded: map[string]bool{}, missed: map[string]bool{}}, at)
		evs, _ := st.EventsFor(f.momID, 0)
		n := 0
		for _, e := range evs {
			if e.Type == EventCheckinMissed {
				n++
			}
		}
		return n
	}
	allModulesOn(t, f.e, "thereabouts")
	if n := missed(); n != 0 {
		t.Fatalf("%d alerts with Map off", n)
	}
	allModulesOn(t, f.e)
	if n := missed(); n != 1 {
		t.Fatalf("%d alerts with Map on", n)
	}
}

// Screen Time off: no minutes kept or questions asked, but the limits a parent set still hold.
func TestScreenTimeOffKeepsLimits(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	allModulesOn(t, e, "screentime", "display")
	e.cookie = f.owner
	_, inv := e.status("POST", "/api/admin/invites", "", map[string]any{"name": "Kid tablet", "access": "display"})
	e.cookie = nil
	_, joined := e.status("POST", "/api/join", "", map[string]any{"code": inv["code"]})
	tab, id := joined["token"].(string), joined["member"].(map[string]any)["id"].(string)
	e.status("PUT", "/api/launcher/"+id+"/mode", f.mom, map[string]any{"mode": "kids", "forChildren": []string{f.kidID}})
	if st, _ := e.status("PUT", "/api/launcher/"+id+"/screen", f.mom, map[string]any{"dailyMinutes": 60}); st != 200 {
		t.Fatalf("setting a limit: %d", st)
	}
	if st, _ := e.status("POST", "/api/launcher/ask", tab, map[string]any{}); st != 403 {
		t.Fatalf("asking: %d", st)
	}
	_, v := e.status("GET", "/api/launcher/apps", tab, nil)
	if v["screen"].(map[string]any)["dailyMinutes"].(float64) != 60 {
		t.Fatalf("the limit was lifted: %v", v["screen"])
	}
}
