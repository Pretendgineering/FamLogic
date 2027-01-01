package main

import (
	"fmt"
	"net/http"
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

// accessActors: one of each kind the server knows, children and displays (which the server keeps
// as a kind of child) also with module at each level.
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
		joined("parent", ""), joined("grandparent", AccessGrandparent), joined("display", AccessDisplay), joined("friend", AccessFriend),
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
	for _, c := range []struct{ name, access, preset string }{{"display", AccessDisplay, ""}, {"younger", AccessYoungerChild, ""}, {"older", AccessOlderChild, ""}, {"teenager", AccessOlderChild, "teen"}} {
		for _, level := range append([]string{""}, levels...) {
			if c.name == "display" && level == "" {
				continue // above
			}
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

func TestTodosAccess(t *testing.T) {
	checkAccess(t, "todos", func(a *accessActor) (out []string) {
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
		// add puts an item on a list as someone, and says where it is.
		add := func(token, list, text string) string {
			st, l := a.e.status("POST", list+"/items", token, map[string]any{"text": text})
			if st != 200 {
				a.e.t.Fatalf("item on %s: %d %v", list, st, l)
			}
			items := l["items"].([]any)
			return list + "/items/" + items[len(items)-1].(map[string]any)["id"].(string)
		}
		list := func(title, kind string, who ...string) string {
			return "/api/lists/" + a.asMom("POST", "/api/lists", map[string]any{"title": title, "kind": kind, "who": who})["id"].(string)
		}
		own := func(id string) string {
			m, _ := a.e.app.store.MemberByID(id)
			l, err := a.e.app.personalList(m)
			if err != nil {
				return ""
			}
			return "/api/lists/" + l.ID
		}
		family := list("Packing", "list")
		both := list("For both", "todos", me, a.teenID)
		teens := list("For the children", "todos", a.teenID, a.kidID)
		for _, l := range []string{family, both, teens} {
			add(a.mom, l, "First")
		}
		if st, _ := a.e.status("PUT", both+"/each", a.mom, map[string]any{"each": true}); st != 200 {
			a.e.t.Fatal(st)
		}
		own(a.dadID)
		dads, teensOwn := own(a.dadID), own(a.teenID)
		add(a.dad, dads, "Private")
		add(a.teen, teensOwn, "Private")
		// Two more own lists, shared with them to look at and to change.
		look, change := own(a.momID), own(a.kidID)
		shareWith := func(list, how string) {
			id := strings.TrimPrefix(list, "/api/lists/")
			view, edit := []string{me}, []string{}
			if how == "edit" {
				view, edit = edit, view
			}
			if _, err := a.e.app.lists.setShare(id, view, edit, a.e.app.store.Members()); err != nil {
				a.e.t.Fatal(err)
			}
		}
		if a.id != "" {
			shareWith(look, "view")
			shareWith(change, "edit")
		}

		got := try("see lists", "GET", "/api/lists", nil)
		if ls, ok := got["lists"].([]any); ok {
			titles := []string{}
			for _, l := range ls {
				m := l.(map[string]any)
				title := m["title"].(string)
				if m["personal"] == true {
					title += "'s own"
				}
				if how, _ := m["access"].(string); how != "" {
					title += " (" + how + ")"
				}
				if m["canDelete"] == true {
					title += " (can delete)"
				}
				titles = append(titles, title)
			}
			slices.Sort(titles)
			note("  sees", strings.Join(titles, ", "))
			note("  told", fmt.Sprint("level ", got["level"], " canEdit ", got["canEdit"], " canAdd ", got["canAdd"], " canPoints ", got["canPoints"], " canAdminMode ", got["canAdminMode"]))
		}
		tick, words := map[string]any{"done": true}, map[string]any{"text": "Changed"}
		for _, c := range [][2]string{{"the family's list", family}, {"a list for them and someone else", both}, {"a list for other people", teens}, {"a grown-up's own list", dads}, {"a child's own list", teensOwn}, {"a list shared to look at", look}, {"a list shared to change", change}} {
			var item string
			switch c[1] {
			case dads:
				item = add(a.dad, c[1], "To tick")
			case teensOwn:
				item = add(a.teen, c[1], "To tick")
			case change:
				l, err := a.e.app.lists.addItem(strings.TrimPrefix(change, "/api/lists/"), "To tick", "", "", "", a.e.app.store.Members())
				if err != nil {
					a.e.t.Fatal(err)
				}
				item = change + "/items/" + l.Items[len(l.Items)-1].ID
			default:
				item = add(a.mom, c[1], "To tick")
			}
			try("tick on "+c[0], "PATCH", item, tick)
			try("  add to it", "POST", c[1]+"/items", map[string]any{"text": "Mine"})
			try("  change what's on it", "PATCH", item, words)
		}
		item := add(a.mom, both, "Each")
		try("tick for someone else", "PATCH", item, map[string]any{"done": true, "for": a.teenID})
		try("remove what someone else added", "DELETE", add(a.mom, family, "Mom's"), nil)
		if st, l := a.ask("POST", family+"/items", map[string]any{"text": "Their own"}); st == "yes" {
			items := l["items"].([]any)
			try("remove what they added", "DELETE", family+"/items/"+items[len(items)-1].(map[string]any)["id"].(string), nil)
		}
		for _, who := range []string{me, a.teenID} {
			what := "make a list from what they added for " + map[bool]string{true: "themselves", false: "someone else"}[who == me]
			if st, l := a.ask("POST", family+"/items", map[string]any{"text": "Big job", "who": who}); st == "yes" {
				items := l["items"].([]any)
				got := try(what, "POST", family+"/items/"+items[len(items)-1].(map[string]any)["id"].(string)+"/list", nil)
				if made, ok := got["list"].(map[string]any); ok {
					note("  kind", fmt.Sprint(made["kind"]))
				}
			}
		}
		try("clear ticked", "POST", family+"/clear", nil)
		try("put points on an item", "POST", family+"/items", map[string]any{"text": "Paid", "points": 2})
		try("put points on a list", "PUT", family+"/points", map[string]any{"points": 2})
		try("rename a list", "PATCH", family, map[string]any{"title": "Packing now"})
		try("have each person do a list", "PUT", teens+"/each", map[string]any{"each": true})
		try("say when a list ends", "PUT", family+"/start", map[string]any{"ends": "2040-01-01"})
		try("pin a list", "PUT", family+"/pin", map[string]any{"pinned": true})
		if mine := own(me); mine != "" {
			try("share their own list", "PUT", mine+"/sharing", map[string]any{"view": []string{a.dadID}})
			try("share someone else's", "PUT", dads+"/sharing", map[string]any{"view": []string{me}})
		}
		if l := try("make a family list", "POST", "/api/lists", map[string]any{"title": "New", "kind": "list"}); l["id"] != nil {
			try("remove a list they made", "DELETE", "/api/lists/"+l["id"].(string), nil)
		}
		if l := try("make to-dos for someone else", "POST", "/api/lists", map[string]any{"title": "New 2", "kind": "todos", "who": []string{a.kidID}}); l["who"] != nil {
			note("  for", map[bool]string{true: "themselves", false: "who they said"}[fmt.Sprint(l["who"]) == fmt.Sprint([]string{me})])
		}
		try("remove a list someone else made", "DELETE", family, nil)
		return out
	})
}

func TestCalendarAccess(t *testing.T) {
	checkAccess(t, "calendar", func(a *accessActor) (out []string) {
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
		day := time.Now().AddDate(0, 0, 3).Format("2006-01-02")
		// event is one someone added, for these people.
		event := func(token, title string, personal bool, who ...string) string {
			st, ev := a.e.status("POST", "/api/events", token, map[string]any{"title": title, "start": day + "T10:00", "end": day + "T11:00", "who": who, "personal": personal})
			if st != 200 {
				a.e.t.Fatalf("event: %d %v", st, ev)
			}
			return "/api/events/" + ev["id"].(string)
		}
		family := event(a.mom, "Family", false)
		theirs := event(a.mom, "For them", false, me)
		others := event(a.mom, "For Teen", false, a.teenID)
		private := event(a.dad, "Dad's own", true)
		title, start, end, own := "Teen's own", day+"T10:00", day+"T11:00", true
		saved, err := a.e.app.cal.save("", EventInput{Title: &title, Start: &start, End: &end, Personal: &own, By: &a.teenID}, a.e.app.store.Members())
		if err != nil {
			a.e.t.Fatal(err)
		}
		teens := "/api/events/" + saved.ID

		got := try("see events", "GET", "/api/events", nil)
		if list, ok := got["events"].([]any); ok {
			titles := []string{}
			for _, x := range list {
				m := x.(map[string]any)
				title := m["title"].(string)
				if m["canDelete"] == true {
					title += " (can delete)"
				}
				titles = append(titles, title)
			}
			slices.Sort(titles)
			note("  sees", fmt.Sprint(strings.Join(titles, ", "), "; canEdit ", got["canEdit"]))
		}
		for _, c := range [][2]string{{"a family event", family}, {"one for them", theirs}, {"one for someone else", others}, {"a grown-up's own", private}, {"a child's own", teens}} {
			got := try("open "+c[0], "GET", c[1], nil)
			if got["id"] != nil {
				note("  can delete", fmt.Sprint(got["canDelete"] == true))
			}
			try("  change it", "PATCH", c[1], map[string]any{"title": "Changed"})
			try("  delete it", "DELETE", c[1], nil)
		}
		for _, personal := range []bool{false, true} {
			what := map[bool]string{false: "add a family event", true: "add one of their own"}[personal]
			body := map[string]any{"title": "New", "start": day + "T12:00", "end": day + "T13:00"}
			if personal {
				body["personal"] = true
			}
			if ev := try(what, "POST", "/api/events", body); ev["id"] != nil {
				try("  delete it", "DELETE", "/api/events/"+ev["id"].(string), nil)
			}
		}
		got = try("see outside calendars", "GET", "/api/calendar/feeds", nil)
		if got["feeds"] != nil {
			note("  can manage", fmt.Sprint(got["canManage"]))
		}
		try("add an outside calendar (the link is wrong, so 400 is a yes)", "POST", "/api/calendar/feeds", map[string]any{"name": "School", "url": "nonsense"})
		try("refresh an outside calendar", "POST", "/api/calendar/feeds/none/refresh", nil)
		try("remove an outside calendar", "DELETE", "/api/calendar/feeds/none", nil)
		try("say which day the week starts on", "PUT", "/api/calendar/week-start", map[string]any{"weekStart": "mon"})

		// A calendar app, signed in as them.
		if m, ok := a.e.app.store.MemberByID(a.id); ok && !m.Display {
			name := "actor"
			hash, err := HashPassword("testing-only-pass")
			if err != nil {
				a.e.t.Fatal(err)
			}
			if _, err := a.e.app.store.SetCredentials(m.ID, name, hash); err != nil {
				a.e.t.Fatal(err)
			}
			dav := func(what, method, path, body string) {
				req, _ := http.NewRequest(method, a.e.srv.URL+path, strings.NewReader(body))
				req.SetBasicAuth(name, "testing-only-pass")
				if method == "PUT" {
					req.Header.Set("Content-Type", "text/calendar")
				}
				res, err := a.e.srv.Client().Do(req)
				if err != nil {
					a.e.t.Fatal(err)
				}
				defer res.Body.Close()
				if res.StatusCode >= 300 {
					note(what, fmt.Sprint("no:", res.StatusCode))
					return
				}
				note(what, "yes")
			}
			ics := func(uid, title string) string {
				d := strings.ReplaceAll(day, "-", "")
				return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//test//EN\r\nBEGIN:VEVENT\r\nUID:" + uid + "\r\nDTSTAMP:" + d + "T000000Z\r\nDTSTART:" + d + "T150000Z\r\nDTEND:" + d + "T160000Z\r\nSUMMARY:" + title + "\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
			}
			base := "/dav/" + m.ID + "/calendars/"
			againID := strings.TrimPrefix(event(a.mom, "Family again", false), "/api/events/")
			saved, err := a.e.app.cal.event(againID, a.e.app.store.Members())
			if err != nil {
				a.e.t.Fatal(err)
			}
			again := saved.UID
			dav("phone calendar, open", "PROPFIND", base+"family/", "")
			dav("phone calendar, add", "PUT", base+"family/mine.ics", ics("mine", "Mine"))
			dav("phone calendar, add their own", "PUT", base+"personal/own.ics", ics("own", "Own"))
			dav("phone calendar, change one someone else added", "PUT", base+"family/"+again+".ics", ics(again, "Changed"))
			dav("phone calendar, delete one someone else added", "DELETE", base+"family/"+again+".ics", "")
			dav("phone calendar, delete one they added", "DELETE", base+"family/mine.ics", "")
		}
		return out
	})
}

func TestMealsAccess(t *testing.T) {
	checkAccess(t, "meals", func(a *accessActor) (out []string) {
		note := func(what, answer string) { out = append(out, what+": "+answer) }
		try := func(what, method, path string, body any) map[string]any {
			st, got := a.ask(method, path, body)
			note(what, st)
			return got
		}
		recipe := func(title string, locked bool) string {
			p := "/api/recipes/" + a.asMom("POST", "/api/recipes", map[string]any{"title": title, "ingredients": []string{"Flour for " + title}})["id"].(string)
			if locked {
				a.asMom("PUT", p, map[string]any{"locked": true})
			}
			return p
		}
		// theirs is a recipe they added, whatever they may do now.
		theirs := func(title string, locked bool) string {
			p := recipe(title, locked)
			for _, rc := range a.e.app.recipes() {
				if "/api/recipes/"+rc.ID == p {
					n, err := readNote(rc.path)
					if err == nil {
						err = noteWriteFront(n, [][2]string{{"by", a.id}})
					}
					if err != nil {
						a.e.t.Fatal(err)
					}
				}
			}
			return p
		}
		day := time.Now().Format("2006-01-02")
		week := isoWeek(time.Now())

		if got := try("see the week", "GET", "/api/meals", nil); got["days"] != nil {
			note("  can change", fmt.Sprint(got["canEdit"]))
		}
		try("plan a meal", "PUT", "/api/meals/"+week, map[string]any{"date": day, "meal": "Dinner", "dish": "Soup"})
		try("choose which meals show", "PUT", "/api/meals/slots", map[string]any{"slots": []string{"Dinner"}})
		if got := try("add a recipe", "POST", "/api/recipes", map[string]any{"title": "New"}); got["id"] != nil {
			try("  change it", "PUT", "/api/recipes/"+got["id"].(string), map[string]any{"title": "Newer"})
		}
		recipes := [][2]string{{"someone else's recipe", recipe("Theirs", false)}, {"someone else's locked recipe", recipe("Locked", true)}}
		if a.id != "" {
			recipes = append(recipes, [2]string{"a recipe they added", theirs("Own", false)}, [2]string{"a locked recipe they added", theirs("Own locked", true)})
		}
		for _, c := range recipes {
			try("put "+c[0]+" on Shopping", "POST", c[1]+"/shop", nil)
			if got := try("  change it", "PUT", c[1], map[string]any{"serves": "4", "locked": true}); got["id"] != nil {
				note("  lock it", fmt.Sprint(got["locked"] == true))
			}
			try("  remove it", "DELETE", c[1], nil)
		}
		item := "/api/pantry/" + a.asMom("POST", "/api/pantry", map[string]any{"name": "Rice"})["id"].(string)
		if got := try("see the pantry", "GET", "/api/pantry", nil); got["items"] != nil {
			note("  can change", fmt.Sprint(got["canEdit"]))
		}
		try("look up a barcode (not one, so 400 is a yes)", "GET", "/api/pantry/lookup?barcode=x", nil)
		try("add to the pantry", "POST", "/api/pantry", map[string]any{"name": "Beans"})
		try("change the pantry", "PUT", item, map[string]any{"qty": 3})
		try("remove from the pantry", "DELETE", item, nil)
		return out
	})
}

func TestProfilesAccess(t *testing.T) {
	checkAccess(t, "profiles", func(a *accessActor) (out []string) {
		note := func(what, answer string) { out = append(out, what+": "+answer) }
		try := func(what, method, path string, body any) map[string]any {
			st, got := a.ask(method, path, body)
			note(what, st)
			return got
		}
		inv, err := a.e.app.store.CreateInvite("Gran", "", time.Hour, AccessGrandparent)
		if err != nil {
			a.e.t.Fatal(err)
		}
		gran, _, err := a.e.app.store.Join(inv.Code, "", "", "")
		if err != nil {
			a.e.t.Fatal(err)
		}
		pip, err := a.e.app.store.AddDependent("Pip")
		if err != nil {
			a.e.t.Fatal(err)
		}
		people := [][2]string{{"a parent", a.dadID}, {"a grandparent", gran.ID}, {"a teenager", a.teenID}, {"a younger child", a.kidID}, {"someone without the app", pip.ID}}
		if a.id != "" {
			people = append([][2]string{{"themselves", a.id}}, people...)
		}
		got := try("see profiles", "GET", "/api/profiles", nil)
		if list, ok := got["people"].([]any); ok {
			may := []string{}
			for _, c := range people {
				for _, p := range list {
					if m := p.(map[string]any); m["id"] == c[1] && m["canEdit"] == true {
						may = append(may, c[0])
					}
				}
			}
			note("  told they can change", strings.Join(may, ", "))
			note("  and the cards", fmt.Sprint(got["canEditCards"]))
		}
		for _, c := range people {
			try("change "+c[0], "PUT", "/api/profiles/"+c[1], map[string]any{"profile": map[string]string{profileSections[0]: "Made up"}})
		}
		for _, kind := range []string{"pet", "contact"} {
			card := "/api/profiles/cards/" + a.asMom("POST", "/api/profiles/cards", map[string]any{"kind": kind, "name": "Made up " + kind})["id"].(string)
			try("add a "+kind, "POST", "/api/profiles/cards", map[string]any{"kind": kind, "name": "New " + kind})
			try("  change one", "PUT", card, map[string]any{"emoji": "🐈"})
			try("  remove one", "DELETE", card, nil)
		}
		return out
	})
}

func TestHomeAccess(t *testing.T) {
	checkAccess(t, "homestead", func(a *accessActor) (out []string) {
		note := func(what, answer string) { out = append(out, what+": "+answer) }
		try := func(what, method, path string, body any) map[string]any {
			st, got := a.ask(method, path, body)
			note(what, st)
			return got
		}
		a.asMom("POST", "/api/home/properties", map[string]any{"name": "Cabin", "kind": "cabin"})
		cabin := ""
		for _, p := range a.e.app.homeProperties() {
			if p["name"] == "Cabin" {
				cabin = p["id"]
			}
		}
		a.asMom("POST", "/api/vehicles", map[string]any{"name": "Van", "kind": "car"})
		if got := try("see the home", "GET", "/api/home", nil); got["profile"] != nil {
			note("  can change", fmt.Sprint(got["canEdit"]))
		}
		try("set up the home", "PUT", "/api/home", map[string]any{"features": []string{}})
		try("add a property", "POST", "/api/home/properties", map[string]any{"name": "Barn", "kind": "barn"})
		try("remove a property", "DELETE", "/api/home/properties/"+cabin, nil)
		if got := try("see Maintenance", "GET", "/api/maintenance", nil); got["parts"] != nil {
			note("  with the parts", fmt.Sprint(got["parts"]))
			areas := []string{}
			for _, x := range got["assets"].([]any) {
				areas = append(areas, x.(map[string]any)["area"].(string))
			}
			slices.Sort(areas)
			note("  listing", strings.Join(slices.Compact(areas), ", "))
		}
		return out
	})
}

func TestMaintenanceAccess(t *testing.T) {
	checkAccess(t, "maintenance", func(a *accessActor) (out []string) {
		note := func(what, answer string) { out = append(out, what+": "+answer) }
		try := func(what, method, path string, body any) map[string]any {
			st, got := a.ask(method, path, body)
			note(what, st)
			return got
		}
		mower := "/api/assets/" + a.asMom("POST", "/api/assets", map[string]any{"name": "Mower", "kind": "tool"})["id"].(string)
		a.asMom("POST", mower+"/service", map[string]any{"what": "Oil"})
		if got := try("see everything looked after", "GET", "/api/maintenance", nil); got["assets"] != nil {
			note("  can change", fmt.Sprint(got["canEdit"]))
		}
		try("see the things", "GET", "/api/assets", nil)
		try("see what's put away", "GET", "/api/assets?putAway=1", nil)
		try("add a thing", "POST", "/api/assets", map[string]any{"name": "Kayak", "kind": "other"})
		try("change a thing", "PUT", mower, map[string]any{"where": "Shed"})
		try("log a job", "POST", mower+"/service", map[string]any{"what": "Blade"})
		try("take back a job", "DELETE", mower+"/service/0", nil)
		try("put a thing away", "DELETE", mower, nil)
		a.e.status("DELETE", mower, a.mom, nil)
		try("bring it back", "POST", mower+"/restore", nil)
		return out
	})
}

// Vehicles and Fuel & Mileage keep the same vehicles. Children have no level of their own for them.
func TestVehiclesAccess(t *testing.T) {
	checkAccess(t, "garage", func(a *accessActor) (out []string) {
		note := func(what, answer string) { out = append(out, what+": "+answer) }
		try := func(what, method, path string, body any) map[string]any {
			st, got := a.ask(method, path, body)
			note(what, st)
			return got
		}
		for _, on := range []map[string]bool{{"garage": true, "fuel": true}, {"garage": false, "fuel": true}} {
			out = append(out, map[bool]string{true: "with Vehicles on", false: "with only Fuel & Mileage on"}[on["garage"]])
			if !on["garage"] {
				allModulesOn(a.e.t, a.e, "garage")
			}
			car := "/api/vehicles/" + a.asMom("POST", "/api/vehicles", map[string]any{"name": "Van " + fmt.Sprint(on["garage"]), "kind": "car"})["id"].(string)
			a.asMom("POST", car+"/fuel", map[string]any{"amount": 40, "odometer": 1000})
			a.asMom("POST", car+"/service", map[string]any{"what": "Oil"})
			if got := try("see the vehicles", "GET", "/api/vehicles", nil); got["vehicles"] != nil {
				note("  can change", fmt.Sprint(got["canEdit"]))
			}
			try("add a vehicle", "POST", "/api/vehicles", map[string]any{"name": "Bike " + fmt.Sprint(on["garage"]), "kind": "motorcycle"})
			try("change a vehicle", "PUT", car, map[string]any{"year": "2019"})
			try("log a fill-up", "POST", car+"/fuel", map[string]any{"amount": 30, "odometer": 1400})
			try("take back a fill-up", "DELETE", car+"/fuel/0", nil)
			try("log a service", "POST", car+"/service", map[string]any{"what": "Tyres"})
			try("take back a service", "DELETE", car+"/service/0", nil)
			try("put the vehicles in order", "PUT", "/api/vehicles/order", map[string]any{"ids": []string{}})
			try("choose miles or kilometres", "PUT", "/api/vehicles/units", map[string]any{"units": "km"})
			try("put a vehicle away", "DELETE", car, nil)
			a.e.status("DELETE", car, a.mom, nil)
			try("bring it back", "POST", car+"/restore", nil)
		}
		return out
	})
}

func TestMeetingsAccess(t *testing.T) {
	checkAccess(t, "meetings", func(a *accessActor) (out []string) {
		note := func(what, answer string) { out = append(out, what+": "+answer) }
		try := func(what, method, path string, body any) map[string]any {
			st, got := a.ask(method, path, body)
			note(what, st)
			return got
		}
		plan := map[string]any{"title": "Sunday", "slides": []map[string]any{{"title": "Jobs", "kind": "vote", "options": []string{"Zoo", "Beach"}}}}
		m := a.asMom("POST", "/api/meetings", plan)["meeting"].(map[string]any)
		path := "/api/meetings/" + m["id"].(string)
		slide := path + "/slides/0/"
		got := try("see meetings", "GET", "/api/meetings", nil)
		if got["meetings"] != nil {
			note("  told", fmt.Sprint("canEdit ", got["canEdit"], " canRun ", got["canRun"]))
		}
		try("open one", "GET", path, nil)
		try("make one", "POST", "/api/meetings", plan)
		try("change one", "PUT", path, plan)
		try("vote for themselves", "POST", slide+"vote", map[string]any{"option": 0})
		try("vote for someone else", "POST", slide+"vote", map[string]any{"option": 1, "who": a.kidID})
		try("add a job", "POST", slide+"jobs", map[string]any{"text": "Bins", "who": a.teenID})
		a.asMom("POST", slide+"jobs", map[string]any{"text": "Dishes"})
		try("hand out a job", "POST", slide+"jobs/0", map[string]any{"who": a.kidID})
		try("take a note", "POST", slide+"notes", map[string]any{"text": "A note"})
		try("give out points", "POST", slide+"stars", map[string]any{"who": a.kidID, "stars": 2, "for": "Helping"})
		a.asMom("POST", slide+"stars", map[string]any{"who": a.teenID, "stars": 2, "for": "Helping"})
		try("send the jobs", "POST", path+"/send", nil)
		try("end it", "POST", path+"/end", nil)
		a.asMom("POST", path+"/end", nil)
		try("change points already given", "POST", slide+"stars", map[string]any{"who": a.teenID, "stars": 1, "for": "Helping"})
		try("remove it", "POST", path+"/delete", nil)
		return out
	})
}

func TestProgressAccess(t *testing.T) {
	checkAccess(t, "progress", func(a *accessActor) (out []string) {
		note := func(what, answer string) { out = append(out, what+": "+answer) }
		try := func(what, method, path string, body any) map[string]any {
			st, got := a.ask(method, path, body)
			note(what, st)
			return got
		}
		// tracker is one made by and for these people, whatever they may do now.
		tracker := func(title, by, who string) string {
			tr := Tracker{ID: plainID(), Title: title, Count: "total", By: by, Who: who}
			if err := a.e.app.writeTracker(tr); err != nil {
				a.e.t.Fatal(err)
			}
			return "/api/progress/" + tr.ID
		}
		trackers := [][2]string{{"the family's", tracker("Books", a.momID, "")}, {"a grown-up's own", tracker("Dad's", a.dadID, a.dadID)}, {"a child's own", tracker("Teen's", a.teenID, a.teenID)}}
		if a.id != "" {
			trackers = append(trackers, [2]string{"their own", tracker("Own", a.id, a.id)}, [2]string{"one they started for the family", tracker("Started", a.id, "")})
		}
		got := try("see trackers", "GET", "/api/progress", nil)
		if list, ok := got["trackers"].([]any); ok {
			titles := []string{}
			for _, x := range list {
				m := x.(map[string]any)
				title := m["title"].(string)
				if m["canEdit"] == true {
					title += " (can change)"
				}
				if m["canDelete"] == true {
					title += " (can remove)"
				}
				titles = append(titles, title)
			}
			slices.Sort(titles)
			note("  sees", fmt.Sprint(strings.Join(titles, ", "), "; canAdd ", got["canAdd"]))
		}
		for _, c := range trackers {
			try("add to "+c[0], "POST", c[1]+"/entries", map[string]any{"value": 1})
			try("  take back an entry", "DELETE", c[1]+"/entries/0", nil)
			try("  change it", "PUT", c[1], map[string]any{"unit": "pages"})
			try("  put it away", "DELETE", c[1], nil)
			try("  bring it back", "POST", c[1]+"/restore", nil)
		}
		try("start one for the family", "POST", "/api/progress", map[string]any{"title": "New"})
		try("start one of their own", "POST", "/api/progress", map[string]any{"title": "New own", "mine": true})
		try("start one for a child", "POST", "/api/progress", map[string]any{"title": "New child's", "for": a.kidID})
		return out
	})
}

func TestBudgetAccess(t *testing.T) {
	checkAccess(t, "ledger", func(a *accessActor) (out []string) {
		note := func(what, answer string) { out = append(out, what+": "+answer) }
		try := func(what, method, path string, body any) map[string]any {
			st, got := a.ask(method, path, body)
			note(what, st)
			return got
		}
		bill := map[string]any{"name": "Water", "amount": "20.00", "day": 5}
		a.asMom("POST", "/api/budget/bills", bill)
		if a.id != "" {
			m, _ := a.e.app.store.MemberByID(a.id)
			if err := a.e.app.writeBills(billBook{path: a.e.app.personalBillsPath(m)}, []string{"---", "type: bills", "who_id: " + m.ID, "---", "# Bills", "", "- Water: 20.00 on the 5th"}); err != nil {
				a.e.t.Fatal(err)
			}
		}
		for _, c := range [][2]string{{"the family's bills", ""}, {"their own", "?whose=me"}, {"a grown-up's own", "?whose=" + a.dadID}, {"a child's own", "?whose=" + a.teenID}} {
			got := try("see "+c[0], "GET", "/api/budget/bills"+c[1], nil)
			if got["bills"] != nil {
				note("  told", fmt.Sprint(len(got["bills"].([]any)), " bills, canWrite ", got["canWrite"], " canFamily ", got["canFamily"], " canOwn ", got["canOwn"]))
			}
			try("  add a bill", "POST", "/api/budget/bills"+c[1], map[string]any{"name": "Phone", "amount": "9.00", "day": 7})
			try("  change a bill", "PATCH", "/api/budget/bills/phone"+c[1], map[string]any{"amount": "10.00"})
			try("  remove a bill", "DELETE", "/api/budget/bills/phone"+c[1], nil)
			if c[1] == "" {
				try("  remove someone else's", "DELETE", "/api/budget/bills/water", nil)
			}
		}
		return out
	})
}

func TestWeatherAlertsAccess(t *testing.T) {
	checkAccess(t, "weatheralerts", func(a *accessActor) (out []string) {
		try := func(what, method string, body any) {
			st, _ := a.ask(method, "/api/weather/alerts", body)
			out = append(out, what+": "+st)
		}
		try("see their weather alerts", "GET", nil)
		try("set them up", "PUT", map[string]any{"on": false, "level": "watches"})
		return out
	})
}

func TestDisplayAccess(t *testing.T) {
	checkAccess(t, "display", func(a *accessActor) (out []string) {
		note := func(what, answer string) { out = append(out, what+": "+answer) }
		try := func(what, method, path string, body any) map[string]any {
			st, got := a.ask(method, path, body)
			note(what, st)
			return got
		}
		s := a.e.app
		inv, err := s.store.CreateInvite("Kitchen", "", time.Hour, AccessDisplay)
		if err != nil {
			a.e.t.Fatal(err)
		}
		screen, token, err := s.store.Join(inv.Code, "", "", "")
		if err != nil {
			a.e.t.Fatal(err)
		}
		launcher := "/api/launcher/" + screen.ID
		a.asMom("PUT", launcher+"/mode", map[string]any{"mode": ModeKids, "forChildren": []string{a.kidID}})
		msg := a.asMom("POST", "/api/display/messages", map[string]any{"text": "Dinner"})["id"].(string)
		if st, got := a.e.status("PUT", "/api/display/apps", token, map[string]any{"apps": []map[string]any{{"pkg": "com.example.films", "label": "Films"}}}); st != 200 {
			a.e.t.Fatalf("apps: %d %v", st, got)
		}
		_, got := a.e.status("POST", "/api/launcher/ask", token, map[string]any{})
		ask := got["ask"].(map[string]any)["id"].(string)

		got = try("see what screens show", "GET", "/api/display/board", nil)
		if got["modules"] != nil {
			note("  told", fmt.Sprint("canControl ", got["canControl"], " canManage ", got["canManage"], " steward ", got["steward"], " feed ", got["feed"].(map[string]any)["items"] != nil))
		}
		try("send a message", "POST", "/api/display/messages", map[string]any{"text": "Hello"})
		try("take a message down", "DELETE", "/api/display/messages/"+msg, nil)
		try("start quiet time", "POST", "/api/display/quiet", map[string]any{"minutes": 5})
		try("end quiet time", "DELETE", "/api/display/quiet", nil)
		try("say what apps a screen has", "PUT", "/api/display/apps", map[string]any{"apps": []map[string]any{{"pkg": "com.example.tunes", "label": "Tunes"}}})
		try("take an app's picture away", "DELETE", "/api/display/apps/com.example.films/image", nil)
		try("add a photo", "POST", "/api/display/photos", nil)
		try("remove a photo", "DELETE", "/api/display/photos/p0123456789", nil)
		try("set the photo link", "PUT", "/api/display/stream", map[string]any{"url": ""})
		try("see what screens may do", "GET", "/api/display/access", nil)
		try("change what a screen may do", "PUT", "/api/display/access/"+screen.ID, map[string]any{"levels": map[string]string{"meals": "view"}})
		try("see every screen's apps", "GET", "/api/launcher", nil)
		try("see one screen's apps", "GET", launcher+"/apps", nil)
		try("set one screen's apps", "PUT", launcher+"/apps", map[string]any{"places": map[string]string{"com.example.films": PlaceHidden}})
		try("see their own apps", "GET", "/api/launcher/apps", nil)
		try("say what a screen is", "PUT", launcher+"/mode", map[string]any{"mode": ModeKids, "forChildren": []string{a.kidID}})
		try("set screen time", "PUT", launcher+"/screen", map[string]any{"dailyMinutes": 60})
		try("see screen time", "GET", "/api/launcher/screen-report", nil)
		try("answer for more time", "POST", launcher+"/asks/"+ask, map[string]any{"minutes": 15})
		try("reset a screen", "POST", launcher+"/reset", nil)
		return out
	})
}

func TestStewardAndKeysAccess(t *testing.T) {
	checkAccess(t, "agents", func(a *accessActor) (out []string) {
		try := func(what, method, path string, body any) map[string]any {
			st, got := a.ask(method, path, body)
			out = append(out, what+": "+st)
			return got
		}
		steward := func(everyone bool) {
			if err := a.e.app.store.SetAssistant(AssistantConfig{Enabled: true, URL: "http://127.0.0.1:1", Model: "made-up", Everyone: everyone}); err != nil {
				a.e.t.Fatal(err)
			}
		}
		// A child's own switch for Steward, turned each way.
		for _, c := range []struct {
			what     string
			everyone bool
			own      *bool
		}{{"grown-ups only", false, nil}, {"everyone", true, nil}, {"everyone, switched on for them", true, new(bool)}, {"everyone, switched off for them", true, new(bool)}} {
			if c.own != nil {
				m, ok := a.e.app.store.MemberByID(a.id)
				if !ok || m.role() != RoleChild {
					continue
				}
				if _, err := a.e.app.store.SetKidSettings(a.id, "", nil, map[string]bool{"steward": strings.Contains(c.what, "switched on")}, nil); err != nil {
					a.e.t.Fatal(err)
				}
			}
			steward(c.everyone)
			try("see Steward ("+c.what+")", "GET", "/api/steward", nil)
			try("undo its changes ("+c.what+")", "POST", "/api/steward/undo", nil)
		}
		try("see their keys", "GET", "/api/me/keys", nil)
		try("make a key", "POST", "/api/me/keys", map[string]any{"name": "Mine", "scopes": []string{"people"}})
		try("revoke a key", "DELETE", "/api/me/keys/none", nil)
		if a.id != "" {
			a.e.cookie = a.owner
			st, _ := a.e.status("POST", "/api/admin/keys", "", map[string]any{"name": "For them", "scopes": []string{"people"}, "member": a.id})
			out = append(out, fmt.Sprint("the console makes a key for them: ", st))
		}
		return out
	})
}

func TestBoardAndFeedAccess(t *testing.T) {
	checkAccess(t, "board", func(a *accessActor) (out []string) {
		note := func(what, answer string) { out = append(out, what+": "+answer) }
		try := func(what, method, path string, body any) map[string]any {
			st, got := a.ask(method, path, body)
			note(what, st)
			return got
		}
		moms := a.asMom("POST", "/api/board", map[string]any{"text": "Mom's"})["id"].(string)
		posts := [][2]string{{"someone else's", moms}}
		if a.id != "" {
			p := BoardPost{ID: "bown", Text: "Own", By: a.id, ByName: a.name, Time: time.Now().UnixMilli()}
			if err := a.e.app.store.PostBoard(p); err != nil {
				a.e.t.Fatal(err)
			}
			posts = append(posts, [2]string{"their own", p.ID})
		}
		got := try("read the board", "GET", "/api/board", nil)
		if list, ok := got["posts"].([]any); ok {
			note("  told", fmt.Sprint(len(list), " posts, canPost ", got["canPost"], " groups ", got["groups"] != nil))
		}
		try("read the note", "GET", "/api/fridge", nil)
		for _, c := range posts {
			try("take down "+c[0], "DELETE", "/api/board/"+c[1], nil)
			try("  put it back", "POST", "/api/board/"+c[1]+"/restore", nil)
		}
		try("post", "POST", "/api/board", map[string]any{"text": "New"})
		try("change the note", "PUT", "/api/fridge", map[string]any{"text": "A note"})
		try("clear the note", "PUT", "/api/fridge", map[string]any{"text": ""})
		try("see the feed", "GET", "/api/feed", nil)
		m, ok := a.e.app.store.MemberByID(a.id)
		if ok && m.role() == RoleChild {
			for _, on := range []bool{true, false} {
				if _, err := a.e.app.store.SetKidSettings(a.id, "", nil, map[string]bool{"feed": on}, nil); err != nil {
					a.e.t.Fatal(err)
				}
				try(fmt.Sprint("see the feed, switched on ", on), "GET", "/api/feed", nil)
			}
		}
		return out
	})
}

func TestMapAccess(t *testing.T) {
	checkAccess(t, "thereabouts", func(a *accessActor) (out []string) {
		note := func(what, answer string) { out = append(out, what+": "+answer) }
		try := func(what, method, path string, body any) map[string]any {
			st, got := a.ask(method, path, body)
			note(what, st)
			return got
		}
		circles := a.asMom("GET", "/api/members", nil)["circles"].([]any)
		circle := circles[0].(map[string]any)["id"].(string)
		fence := map[string]any{"circleId": circle, "name": "School", "lat": 40.0, "lon": -75.0, "radius": 150}
		place := a.asMom("POST", "/api/places", fence)["id"].(string)
		a.asMom("PATCH", "/api/me", map[string]any{"trailHours": 24, "tripDays": 7})
		// Mom is away, then arrives.
		now := time.Now().UnixMilli()
		for i, lat := range []float64{40.2, 40.1, 40.0} {
			a.asMom("POST", "/api/location", map[string]any{"lat": lat, "lon": -75.0, "accuracy": 10, "time": now - int64(3-i)*600_000})
		}
		mom := "/api/members/" + a.momID
		whereabouts := func() {
			got := try("see the family", "GET", "/api/members?since=0", nil)
			if got["members"] == nil {
				return
			}
			for _, x := range got["members"].([]any) {
				if m := x.(map[string]any); m["id"] == a.momID {
					note("  where Mom is", fmt.Sprint(m["loc"] != nil, ", ", m["place"], ", trail ", m["trail"] == true, ", trips ", m["trips"] == true))
				}
			}
			alerts := []string{}
			events, _ := got["events"].([]any)
			for _, x := range events {
				if e := x.(map[string]any); e["memberId"] == a.momID {
					alerts = append(alerts, e["type"].(string))
				}
			}
			slices.Sort(alerts)
			note("  alerts about Mom", strings.Join(alerts, ", "))
			fences, _ := got["places"].([]any)
			note("  fences", fmt.Sprint(len(fences)))
		}
		whereabouts()
		try("see Mom's trail", "GET", mom+"/trail", nil)
		try("see Mom's trips", "GET", mom+"/trips", nil)
		if a.id != "" {
			try("see their own trail", "GET", "/api/members/"+a.id+"/trail", nil)
			try("see their own trips", "GET", "/api/members/"+a.id+"/trips", nil)
		}
		try("send their location", "POST", "/api/location", map[string]any{"lat": 40.0, "lon": -75.0, "accuracy": 10})
		if a.id != "" {
			for _, x := range a.asMom("GET", "/api/members", nil)["members"].([]any) {
				if m := x.(map[string]any); m["id"] == a.id {
					note("  Mom sees it", fmt.Sprint(m["loc"] != nil))
				}
			}
		}
		fence["name"] = "Park"
		try("add a fence", "POST", "/api/places", fence)
		try("change a fence", "PATCH", "/api/places/"+place, map[string]any{"radius": 200})
		plan := map[string]any{"memberId": a.kidID, "placeId": place, "days": []int{1}, "from": "08:00", "until": "09:00"}
		kids := a.asMom("POST", "/api/checkplans", plan)["id"].(string)
		if got := try("see planned check-ins", "GET", "/api/checkplans", nil); got["plans"] != nil {
			note("  sees", fmt.Sprint(len(got["plans"].([]any))))
		}
		try("plan a check-in", "POST", "/api/checkplans", plan)
		try("remove a planned check-in", "DELETE", "/api/checkplans/"+kids, nil)
		ask := func(kind string) {
			try("ask Mom: "+kind, "POST", "/api/requests", map[string]any{"to": a.momID, "kind": kind})
		}
		sendAll := func(how string) {
			try("check in"+how, "POST", "/api/checkin", map[string]any{})
			for _, kind := range []string{"pickup", "call", "coming", "heart", "coffee"} {
				ask(kind)
			}
			try("send an SOS"+how, "POST", "/api/sos", map[string]any{})
			try("end the SOS"+how, "POST", "/api/sos/end", nil)
		}
		sendAll("")
		a.asMom("POST", "/api/sos", map[string]any{})
		try("say they've seen an SOS", "POST", "/api/sos/"+a.momID+"/seen", nil)
		a.asMom("POST", "/api/sos/end", nil)
		try("pause sharing", "PATCH", "/api/me", map[string]any{"paused": true})
		try("share again", "PATCH", "/api/me", map[string]any{"paused": false})
		if m, ok := a.e.app.store.MemberByID(a.id); ok && m.role() == RoleChild && !m.Display {
			for _, on := range []bool{true, false} {
				all := map[string]bool{}
				for _, sw := range []string{"sos", "checkin", "requests", "nudges", "trips", "pause"} {
					all[sw] = on
				}
				if _, err := a.e.app.store.SetKidSettings(a.id, "", nil, all, nil); err != nil {
					a.e.t.Fatal(err)
				}
				how := fmt.Sprint(", every Map switch ", on)
				sendAll(how)
				try("see Mom's trips"+how, "GET", mom+"/trips", nil)
				try("pause sharing"+how, "PATCH", "/api/me", map[string]any{"paused": true})
				try("share again"+how, "PATCH", "/api/me", map[string]any{"paused": false})
			}
		}
		try("remove a fence", "DELETE", "/api/places/"+place, nil)
		return out
	})
}

func TestChatAccess(t *testing.T) {
	checkAccess(t, "chat", func(a *accessActor) (out []string) {
		note := func(what, answer string) { out = append(out, what+": "+answer) }
		try := func(what, method, path string, body any) map[string]any {
			st, got := a.ask(method, path, body)
			note(what, st)
			return got
		}
		text := func(s string) map[string]any { return map[string]any{"text": s} }
		// Chats they aren't in, one for each of who might be reading.
		store := a.e.app.chat
		others := []struct{ name, id string }{}
		for _, c := range []struct{ name, x, y string }{{"Kid and Mom", a.kidID, a.momID}, {"Teen and Mom", a.teenID, a.momID}, {"Kid and Teen", a.kidID, a.teenID}, {"Mom and Dad", a.momID, a.dadID}} {
			id, err := store.Direct(c.x, c.y)
			if err != nil {
				a.e.t.Fatal(err)
			}
			others = append(others, struct{ name, id string }{c.name, id})
		}
		for _, c := range others {
			path := "/api/chat/" + c.id
			msg, err := store.Post(c.id, a.momID, "hello from "+c.name, "")
			if err != nil {
				a.e.t.Fatal(err)
			}
			listed := "no"
			_, all := a.ask("GET", "/api/chat", nil)
			if all["conversations"] != nil {
				if v := convIDs(all)[c.id]; v != nil {
					listed = fmt.Sprint("yes, last message ", v["last"] != nil)
				}
			}
			note(c.name+": in their list", listed)
			if got := try(c.name+": read", "GET", path+"/messages", nil); got["messages"] != nil {
				note("  messages", fmt.Sprint(len(got["messages"].([]any)), ", can post ", got["canPost"]))
			}
			try(c.name+": post", "POST", path+"/messages", text("hi"))
			try(c.name+": react", "POST", fmt.Sprint(path, "/messages/", msg.ID, "/react"), map[string]any{"kind": "heart"})
			try(c.name+": pause", "POST", path+"/moderate", map[string]any{"action": "pause"})
			try(c.name+": resume", "POST", path+"/moderate", map[string]any{"action": "resume"})
			try(c.name+": delete a message", "DELETE", fmt.Sprint(path, "/messages/", msg.ID), nil)
		}
		if got := try("search", "GET", "/api/chat/search?q=hello", nil); got["messages"] != nil {
			note("  finds", fmt.Sprint(len(got["messages"].([]any))))
		}
		// Their own.
		try("the family chat: read", "GET", "/api/chat/family/messages", nil)
		mine := try("the family chat: post", "POST", "/api/chat/family/messages", text("hi all"))
		if mine["id"] != nil {
			try("delete their own message", "DELETE", fmt.Sprint("/api/chat/family/messages/", int64(mine["id"].(float64))), nil)
		}
		moms := a.asMom("POST", "/api/chat/family/messages", text("dinner"))
		try("delete Mom's message", "DELETE", fmt.Sprint("/api/chat/family/messages/", int64(moms["id"].(float64))), nil)
		try("the family chat's icon", "PATCH", "/api/chat/family", map[string]any{"emoji": "🏡"})
		starts := func(how string) {
			try("chat with Dad"+how, "POST", "/api/chat/direct", map[string]any{"to": a.dadID})
			got := try("group with Dad"+how, "POST", "/api/chat/groups", map[string]any{"name": "Two", "members": []string{a.dadID}})
			if got["id"] != nil {
				note("  waits for a parent", fmt.Sprint(got["status"] == ChatPending))
				try("  take Dad out", "PATCH", "/api/chat/"+got["id"].(string), map[string]any{"remove": []string{a.dadID}})
			}
		}
		starts("")
		if got := try("group with Kid", "POST", "/api/chat/groups", map[string]any{"name": "Club", "members": []string{a.kidID}}); got["id"] != nil {
			note("  waits for a parent", fmt.Sprint(got["status"] == ChatPending))
		}
		if a.id != "" {
			g := a.asMom("POST", "/api/chat/groups", map[string]any{"name": "Trip", "members": []string{a.id, a.dadID}})["id"].(string)
			try("Mom's group: post", "POST", "/api/chat/"+g+"/messages", text("hi"))
			try("Mom's group: rename", "PATCH", "/api/chat/"+g, map[string]any{"name": "Trips"})
			if got := try("Mom's group: add Kid", "PATCH", "/api/chat/"+g, map[string]any{"add": []string{a.kidID}}); got["id"] != nil {
				note("  waits for a parent", fmt.Sprint(got["status"] == ChatPending))
			}
			try("Mom's group: take Dad out", "PATCH", "/api/chat/"+g, map[string]any{"remove": []string{a.dadID}})
			if err := store.SetStatus(g, ChatBlocked); err != nil {
				a.e.t.Fatal(err)
			}
			try("Mom's group, blocked: read", "GET", "/api/chat/"+g+"/messages", nil)
		}
		if m, ok := a.e.app.store.MemberByID(a.id); ok && m.role() == RoleChild && !m.Display {
			for _, on := range []bool{true, false} {
				all := map[string]bool{}
				for _, sw := range []string{"chat_start", "chat_everyone", "chat_photos", "chat_delete"} {
					all[sw] = on
				}
				if _, err := a.e.app.store.SetKidSettings(a.id, "", nil, all, nil); err != nil {
					a.e.t.Fatal(err)
				}
				how := fmt.Sprint(", every Chat switch ", on)
				starts(how)
				if mine := try("post"+how, "POST", "/api/chat/family/messages", text("hi")); mine["id"] != nil {
					try("delete their own message"+how, "DELETE", fmt.Sprint("/api/chat/family/messages/", int64(mine["id"].(float64))), nil)
				}
			}
		}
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
