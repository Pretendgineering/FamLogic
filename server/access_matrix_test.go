package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// What the real routes answer to each kind of person, kept as a table in testdata/access. A
// module's table was recorded before it moved to Decide, so the move can't change who may do
// what unnoticed. A change that's wanted shows as a change to the table: run the test with
// RECORD_ACCESS=1 and read the difference.

// accessActor is someone asking, in a made-up family of their own.
type accessActor struct {
	*chatFamily
	name  string
	id    string // "" for the console and an agent
	token string // "" uses the console's cookie
}

// ask makes a request as them and says what came back: 200, or "no" and the code.
func (a *accessActor) ask(method, path string, body any) (string, map[string]any) {
	a.e.cookie = nil
	if a.token == "" {
		a.e.cookie = a.owner
	}
	st, out := a.e.status(method, path, a.token, body)
	a.e.cookie = nil
	if st < 300 {
		return "yes", out
	}
	return fmt.Sprint("no:", st), out
}

// asMom sets something up. It must work.
func (a *accessActor) asMom(method, path string, body any) map[string]any {
	a.e.t.Helper()
	a.e.cookie = nil
	st, out := a.e.status(method, path, a.mom, body)
	if st >= 300 {
		a.e.t.Fatalf("setting up: %s %s: %d %v", method, path, st, out)
	}
	return out
}

// accessActors: one of each kind the server knows, children also with module at each level.
func accessActors(module string) []func(t *testing.T) *accessActor {
	family := func(t *testing.T) *accessActor {
		f := newChatFamily(t)
		allModulesOn(t, f.e)
		return &accessActor{chatFamily: f}
	}
	joined := func(name, access string) func(t *testing.T) *accessActor {
		return func(t *testing.T) *accessActor {
			a := family(t)
			inv, err := a.e.app.store.CreateInvite(name, "", time.Hour, access)
			if err != nil {
				t.Fatal(err)
			}
			m, token, err := a.e.app.store.Join(inv.Code, "", "", "")
			if err != nil {
				t.Fatal(err)
			}
			a.name, a.id, a.token = name, m.ID, token
			return a
		}
	}
	out := []func(t *testing.T) *accessActor{
		joined("parent", ""), joined("grandparent", AccessGrandparent), joined("display", AccessDisplay),
		func(t *testing.T) *accessActor {
			a := joined("admin", "")(t)
			if err := a.e.app.store.SetAccess(a.id, AccessAdmin, true); err != nil {
				t.Fatal(err)
			}
			return a
		},
		func(t *testing.T) *accessActor {
			a := family(t)
			a.name = "console"
			return a
		},
		func(t *testing.T) *accessActor {
			a := family(t)
			a.e.cookie = a.owner
			scopes := []string{}
			for _, sc := range keyScopes {
				if sc.ID != "chat" { // only for a key that's someone's own
					scopes = append(scopes, sc.ID)
				}
			}
			st, k := a.e.status("POST", "/api/admin/keys", "", map[string]any{"name": "Agent", "scopes": scopes})
			if st != 200 {
				t.Fatalf("key: %d %v", st, k)
			}
			a.name, a.token = "agent", k["key"].(string)
			return a
		},
	}
	for _, c := range []struct{ name, access, preset string }{{"younger", AccessYoungerChild, ""}, {"older", AccessOlderChild, ""}, {"teenager", AccessOlderChild, "teen"}} {
		for _, level := range append([]string{""}, levels...) {
			out = append(out, func(t *testing.T) *accessActor {
				a := joined(c.name, c.access)(t)
				var mods map[string]string
				if level != "" {
					mods = map[string]string{module: level}
					a.name += " " + level
				}
				if _, err := a.e.app.store.SetKidSettings(a.id, c.preset, mods, nil, nil); err != nil {
					t.Fatal(err)
				}
				return a
			})
		}
	}
	return out
}

// checkAccess compares what try reports for everyone with the module's table.
func checkAccess(t *testing.T, module string, try func(a *accessActor) []string) {
	actors := accessActors(module)
	got := make([]string, len(actors))
	t.Run("ask", func(t *testing.T) {
		for i, make := range actors {
			t.Run(fmt.Sprint(i), func(t *testing.T) {
				t.Parallel()
				a := make(t)
				got[i] = a.name + "\n  " + strings.Join(try(a), "\n  ") + "\n"
			})
		}
	})
	file := filepath.Join("testdata", "access", module+".txt")
	now := strings.Join(got, "")
	if os.Getenv("RECORD_ACCESS") != "" {
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(now), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(string(b), "\n")
	who := ""
	for i, line := range strings.Split(now, "\n") {
		if !strings.HasPrefix(line, " ") {
			who = line
		}
		if i >= len(want) || want[i] != line {
			w := "nothing"
			if i < len(want) {
				w = want[i]
			}
			t.Errorf("%s: now %q, the table has %q", who, strings.TrimSpace(line), strings.TrimSpace(w))
		}
	}
	if n := len(strings.Split(now, "\n")); n != len(want) {
		t.Errorf("%d lines, the table has %d", n, len(want))
	}
}

func TestChoresAccess(t *testing.T) {
	checkAccess(t, "chores", func(a *accessActor) (out []string) {
		note := func(what, answer string) { out = append(out, what+": "+answer) }
		s := a.e.app
		try := func(what, method, path string, body any) map[string]any {
			st, got := a.ask(method, path, body)
			note(what, st)
			return got
		}
		me := a.id
		if me == "" {
			me = a.momID
		}
		chore := func(title string, who ...string) string {
			return a.asMom("POST", "/api/chores", map[string]any{"title": title, "who": who, "stars": 2, "every": "day"})["id"].(string)
		}
		mine, teens, anyones := chore("Mine", me), chore("Teen's", a.teenID), chore("Anyone's")
		for _, id := range []string{a.teenID, a.kidID, me} {
			if err := s.store.SetStars(id, 10); err != nil {
				a.e.t.Fatal(err)
			}
		}
		rewardFor := func(title string, who ...string) string {
			return a.asMom("POST", "/api/rewards", map[string]any{"title": title, "cost": 1, "who": who})["id"].(string)
		}
		film, _ := rewardFor("Film"), rewardFor("Teen's treat", a.teenID)
		habit := a.asMom("POST", "/api/habits", map[string]any{"title": "Toys out", "points": 1, "who": []string{a.teenID}})["id"].(string)
		asked, err := s.store.AskReward(film, a.teenID)
		if err != nil {
			a.e.t.Fatal(err)
		}

		got := try("see chores", "GET", "/api/chores", nil)
		if list, ok := got["chores"].([]any); ok {
			titles := []string{}
			for _, c := range list {
				titles = append(titles, c.(map[string]any)["title"].(string))
			}
			note("  sees", fmt.Sprint(len(titles), " canEdit ", got["canEdit"], " level ", got["level"]))
		}
		got = try("see rewards", "GET", "/api/rewards", nil)
		if list, ok := got["rewards"].([]any); ok {
			note("  sees", fmt.Sprint(len(list), " asks ", len(got["asks"].([]any)), " deductions ", len(got["habits"].([]any)), " canEdit ", got["canEdit"], " canDeduct ", got["canDeduct"]))
		}
		try("see trades", "GET", "/api/barters", nil)
		points := func(c map[string]any) {
			if c["id"] != nil {
				note("  points", fmt.Sprint(c["stars"]))
			}
		}
		points(try("add for themselves", "POST", "/api/chores", map[string]any{"title": "New", "who": []string{me}, "stars": 3}))
		points(try("add for someone else", "POST", "/api/chores", map[string]any{"title": "New 2", "who": []string{a.kidID}, "stars": 3}))
		try("add for anyone", "POST", "/api/chores", map[string]any{"title": "New 3"})
		try("change", "PATCH", "/api/chores/"+teens, map[string]any{"notes": "Hot water"})
		for _, c := range [][2]string{{"their own", mine}, {"someone else's", teens}, {"anyone's", anyones}} {
			try("tick "+c[0], "POST", "/api/chores/"+c[1]+"/done", nil)
		}
		try("take back their own tick", "POST", "/api/chores/"+mine+"/undo", nil)
		given := chore("Ticked by the teen", a.teenID)
		if st, _ := a.e.status("POST", "/api/chores/"+given+"/done", a.teen, nil); st != 200 {
			a.e.t.Fatal(st)
		}
		try("take back someone else's tick", "POST", "/api/chores/"+given+"/undo", nil)
		try("tick for someone else", "POST", "/api/chores/"+given+"/done", map[string]any{"by": a.teenID})
		shared := chore("Shared", me, a.teenID)
		try("tick their own in someone else's name", "POST", "/api/chores/"+shared+"/done", map[string]any{"by": a.teenID})
		try("retire", "DELETE", "/api/chores/"+given, nil)

		try("add a reward", "POST", "/api/rewards", map[string]any{"title": "Park", "cost": 2})
		try("change a reward", "PATCH", "/api/rewards/"+film, map[string]any{"title": "Film", "cost": 2})
		try("ask for a reward", "POST", "/api/rewards/"+film+"/ask", nil)
		try("answer an ask", "POST", "/api/rewards/asks/"+asked.ID+"/decline", nil)
		try("remove a reward", "DELETE", "/api/rewards/"+film, nil)
		try("add a deduction", "POST", "/api/habits", map[string]any{"title": "Late", "points": 1})
		try("take points off", "POST", "/api/habits/"+habit+"/apply", map[string]any{"memberId": a.teenID})
		try("remove a deduction", "DELETE", "/api/habits/"+habit, nil)
		try("give points", "POST", "/api/members/"+a.teenID+"/stars", map[string]any{"add": 1})

		traded := chore("Traded", me)
		try("offer a trade", "POST", "/api/barters", map[string]any{"choreId": traded, "to": a.kidID, "points": 1})
		offer := func(title string) *Barter {
			b := &Barter{ID: randomString(9), ChoreID: chore(title, a.teenID), ChoreTitle: title, From: a.teenID, To: me, Points: 1, Status: "offered", Created: time.Now().UnixMilli()}
			if err := s.store.addBarter(b); err != nil {
				a.e.t.Fatal(err)
			}
			return b
		}
		if a.id != "" {
			try("accept a trade", "POST", "/api/barters/"+offer("Swap").ID+"/accept", nil)
			try("decline a trade", "POST", "/api/barters/"+offer("Swap 2").ID+"/decline", nil)
		}
		b := offer("Swap 3")
		b.Status = "accepted"
		try("undo a trade", "POST", "/api/barters/"+b.ID+"/undo", nil)
		return out
	})
}

func TestRoutinesAccess(t *testing.T) {
	checkAccess(t, "routines", func(a *accessActor) (out []string) {
		note := func(what, answer string) { out = append(out, what+": "+answer) }
		try := func(what, method, path string, body any) map[string]any {
			st, got := a.ask(method, path, body)
			note(what, st)
			return got
		}
		me := a.id
		if me == "" {
			me = a.momID
		}
		routine := func(title string, who ...string) (path, step string) {
			r := a.asMom("POST", "/api/routines", map[string]any{"title": title, "who": who, "items": []string{"Teeth"}})
			return "/api/routines/" + r["id"].(string), r["items"].([]any)[0].(map[string]any)["id"].(string)
		}
		mine, mineStep := routine("Mine", me)
		teens, teensStep := routine("Teen's", a.teenID)
		anyones, anyonesStep := routine("Anyone's")
		shared, sharedStep := routine("Shared", me, a.teenID)
		now := time.Now()
		for _, who := range []string{me, a.teenID} {
			a.e.app.endRoutine(List{ID: strings.TrimPrefix(shared, "/api/routines/"), Title: "Shared"}, who, "done", now)
		}

		got := try("see routines", "GET", "/api/routines", nil)
		if list, ok := got["routines"].([]any); ok {
			titles, ends := []string{}, 0
			for _, r := range list {
				titles = append(titles, r.(map[string]any)["title"].(string))
				if m, ok := r.(map[string]any)["ended"].(map[string]any); ok {
					ends += len(m)
				}
			}
			slices.Sort(titles)
			note("  sees", fmt.Sprint(strings.Join(titles, ", "), "; canEdit ", got["canEdit"], "; ended for ", ends))
		}
		got = try("see how they ended", "GET", "/api/routines/ends", nil)
		if list, ok := got["ends"].([]any); ok {
			note("  sees", fmt.Sprint(len(list)))
		}
		tick := map[string]any{"done": true}
		try("tick their own", "POST", mine+"/items/"+mineStep, tick)
		try("tick someone else's", "POST", teens+"/items/"+teensStep, tick)
		try("tick anyone's", "POST", anyones+"/items/"+anyonesStep, tick)
		try("tick a shared one for themselves", "POST", shared+"/items/"+sharedStep, tick)
		try("tick a shared one for someone else", "POST", shared+"/items/"+sharedStep, map[string]any{"done": true, "for": a.teenID})
		for _, do := range []string{"start", "stop"} {
			try(do+" their own", "POST", mine+"/"+do, nil)
			try(do+" someone else's for themselves", "POST", teens+"/"+do, nil)
			try(do+" one for someone else", "POST", teens+"/"+do, map[string]any{"who": []string{a.teenID}})
		}
		try("add", "POST", "/api/routines", map[string]any{"title": "New", "who": []string{me}, "items": []string{"Bath"}})
		try("change", "PUT", mine, map[string]any{"title": "Mine too"})
		try("remove", "POST", mine+"/delete", nil)
		return out
	})
}

// What's set for one person decides, whatever their role: the routes ask nothing else.
func TestOverridesReachTheRoutes(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	allModulesOn(t, e)
	set := func(id string, o map[string]string) {
		e.app.store.mu.Lock()
		defer e.app.store.mu.Unlock()
		e.app.store.d.Members[id].Overrides = o
	}
	add := func(token string) int {
		st, _ := e.status("POST", "/api/chores", token, map[string]any{"title": "Sweep", "who": []string{f.dadID}})
		return st
	}
	if a, b := add(f.mom), add(f.kid); a != 200 || b != 403 {
		t.Fatalf("to start with: a parent %d, a younger child %d", a, b)
	}
	set(f.momID, map[string]string{"chores/create_shared": OverrideDeny, "chores/create_own": OverrideDeny})
	set(f.kidID, map[string]string{"chores/create_shared": OverrideAllow})
	if a, b := add(f.mom), add(f.kid); a != 403 || b != 200 {
		t.Fatalf("with overrides: a parent %d, a younger child %d", a, b)
	}
}
