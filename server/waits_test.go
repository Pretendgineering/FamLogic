package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type waitFamily struct{ *undoFamily }

func newWaitFamily(t *testing.T) *waitFamily { return &waitFamily{newUndoFamily(t)} }

func (f *waitFamily) list(title string, more map[string]any, items ...string) (string, map[string]string) {
	f.t.Helper()
	body := map[string]any{"title": title, "kind": "list"}
	for k, v := range more {
		body[k] = v
	}
	id := f.ok("POST", "/api/lists", f.mom, body)["id"].(string)
	for _, it := range items {
		f.ok("POST", "/api/lists/"+id+"/items", f.mom, map[string]any{"text": it})
	}
	return id, f.items(f.mom, id, "id")
}

// items: one field of each item on a list as someone sees it, by its words.
func (f *waitFamily) items(token, list, field string) map[string]string {
	f.t.Helper()
	out := map[string]string{}
	for _, l := range f.ok("GET", "/api/lists", token, nil)["lists"].([]any) {
		if l := l.(map[string]any); l["id"] == list {
			for _, it := range l["items"].([]any) {
				it := it.(map[string]any)
				v, _ := it[field].(string)
				if b, ok := it[field].(bool); ok && b {
					v = "yes"
				}
				out[it["text"].(string)] = v
			}
		}
	}
	return out
}

func (f *waitFamily) chore(token, id string) map[string]any {
	f.t.Helper()
	for _, c := range f.ok("GET", "/api/chores", token, nil)["chores"].([]any) {
		if c := c.(map[string]any); c["id"] == id {
			return c
		}
	}
	return nil
}

func TestAnItemWaitsForAnother(t *testing.T) {
	f := newWaitFamily(t)
	id, ids := f.list("Washing", nil, "Run the machine", "Hang it out", "Iron")
	path := "/api/lists/" + id + "/items/"
	wait := func(item string, on ...string) int {
		st, _ := f.e.status("PATCH", path+ids[item], f.mom, map[string]any{"after": append([]string{}, on...)})
		return st
	}
	waiting := func(want string) {
		t.Helper()
		got := ""
		w, n := f.items(f.mom, id, "waiting"), f.items(f.mom, id, "notYet")
		for _, x := range []string{"Run the machine", "Hang it out", "Iron"} {
			if w[x] == "yes" && n[x] != "yes" {
				t.Errorf("%s: waiting %q, not yet %q", x, w[x], n[x])
			}
			if w[x] == "yes" {
				got += x[:1]
			}
		}
		if got != want {
			t.Errorf("waiting: %q, want %q", got, want)
		}
	}
	if wait("Hang it out", ids["Run the machine"]) != 200 || wait("Iron", ids["Hang it out"]) != 200 {
		t.Fatal("couldn't set it")
	}
	if now := f.items(f.mom, id, "id"); !mapsSame(now, ids) {
		t.Errorf("their ids changed: %v, %v", ids, now)
	}
	waiting("HI")
	// Not in a circle, for itself, or for something that isn't there.
	for _, on := range []string{ids["Iron"], ids["Hang it out"], ids["Run the machine"], "gone"} {
		if st := wait("Run the machine", on); st != 400 {
			t.Errorf("waits for %s: %d", on, st)
		}
	}
	tick := func(item string, done bool) {
		t.Helper()
		f.ok("POST", path+ids[item], f.mom, map[string]any{"done": done})
	}
	tick("Run the machine", true)
	waiting("I")
	tick("Run the machine", false)
	waiting("HI")
	// Changing something else about either keeps it, and its words can change.
	ids["Run the machine"] = f.ok("PATCH", path+ids["Run the machine"], f.mom, map[string]any{"text": "Run the machine", "due": "2031-01-01"})["items"].([]any)[0].(map[string]any)["id"].(string)
	f.ok("PATCH", path+ids["Iron"], f.mom, map[string]any{"fence": ""})
	waiting("HI")
	// One that's removed, or that ended without being done, holds nothing up.
	f.ok("PATCH", path+ids["Run the machine"], f.mom, map[string]any{"endsAt": "2020-01-01"})
	ids = f.items(f.mom, id, "id")
	waiting("HI")
	f.e.app.taskEndsAt(time.Now())
	waiting("I")
	all := ""
	for p, n := range f.notes() {
		if strings.Contains(p, "Washing") {
			all += n
		}
	}
	if strings.Count(all, "🆔") != 2 || strings.Count(all, "⛔") != 2 {
		t.Errorf("ending lost what waits for what: %s", all)
	}
	f.ok("DELETE", path+ids["Hang it out"], f.mom, nil)
	waiting("")
	ids = f.items(f.mom, id, "id")
	// Setting it can be undone, and it can be taken off.
	was := f.notes()
	_, undo, _ := f.does("PATCH", path+ids["Iron"], f.mom, map[string]any{"after": []string{ids["Run the machine"]}})
	if st := f.undo(f.mom, undo); st != 200 {
		t.Errorf("undo: %d", st)
	}
	f.same("undo", was, f.notes())
	// A new one can wait from the start.
	f.ok("POST", "/api/lists/"+id+"/items", f.mom, map[string]any{"text": "Fold", "after": []string{ids["Iron"]}})
	if f.items(f.mom, id, "waiting")["Fold"] != "yes" {
		t.Error("a new one doesn't wait")
	}
	if wait("Iron"); len(f.items(f.mom, id, "waiting")) != 3 {
		t.Error("items went missing")
	}
}

// On a list each person does, mine wait for what I've done, not what others have.
func TestEachPersonsItemsWaitForTheirOwn(t *testing.T) {
	f := newWaitFamily(t)
	id, ids := f.list("Pack", map[string]any{"who": []string{f.teenID, f.dadID}}, "Wash clothes", "Fill the bag")
	f.ok("PUT", "/api/lists/"+id+"/each", f.mom, map[string]any{"each": true})
	f.ok("PATCH", "/api/lists/"+id+"/items/"+ids["Fill the bag"], f.mom, map[string]any{"after": []string{ids["Wash clothes"]}})
	f.ok("POST", "/api/lists/"+id+"/items/"+ids["Wash clothes"], f.teen, map[string]any{"done": true})
	if a, b := f.items(f.teen, id, "notYet")["Fill the bag"], f.items(f.dad, id, "notYet")["Fill the bag"]; a != "" || b != "yes" {
		t.Errorf("Teen %q, Dad %q", a, b)
	}
}

// Marks written by hand, as Obsidian's Tasks plugin does: a circle holds nothing up.
func TestWaitMarksByHand(t *testing.T) {
	members := []Member{}
	l := &lists{folders: map[string]string{"list": "Lists"}}
	got := ""
	for _, it := range l.parse(&note{path: "x.md", body: "- [ ] One 🆔 a1 ⛔ b2\n- [ ] Two 🆔 b2 ⛔ a1\n- [ ] Three ⛔ c3, d4\n- [x] Four 🆔 c3 ✅ 2026-01-01\n- [ ] Five 🆔 d4 📅 2031-01-01\n- [ ] Six ⛔ zz\n"}, "l1", "list", members).Items {
		if strings.ContainsAny(it.Text, "🆔⛔") {
			t.Errorf("%q", it.Text)
		}
		if it.Waiting {
			got += it.Text + " "
		}
	}
	if got != "Three " {
		t.Errorf("waiting: %s", got)
	}
}

func TestAChoreWaitsForAnother(t *testing.T) {
	f := newWaitFamily(t)
	add := func(title string, more map[string]any) string {
		more["title"] = title
		return f.ok("POST", "/api/chores", f.mom, more)["id"].(string)
	}
	wash := add("Run the machine", map[string]any{"every": "day", "who": []string{f.momID}})
	hang := add("Hang it out", map[string]any{"every": "day", "who": []string{f.teenID}, "after": []string{wash}})
	waits := func(id string) bool {
		c := f.chore(f.mom, id)
		if (c["waiting"] == true) != (c["notYet"] == true) {
			t.Errorf("%v", c)
		}
		return c["waiting"] == true
	}
	if !waits(hang) || waits(wash) {
		t.Error("it isn't waiting")
	}
	f.ok("POST", "/api/chores/"+wash+"/done", f.mom, nil)
	if waits(hang) {
		t.Error("still waiting once it's done for today")
	}
	f.ok("POST", "/api/chores/"+wash+"/undo", f.mom, map[string]any{})
	if !waits(hang) {
		t.Error("not waiting again once it's unticked")
	}
	for _, c := range []struct{ id, on string }{{wash, hang}, {wash, wash}, {hang, "cnope"}} {
		if st, _ := f.e.status("PATCH", "/api/chores/"+c.id, f.mom, map[string]any{"after": []string{c.on}}); st != 400 {
			t.Errorf("%v: %d", c, st)
		}
	}
	// Other changes keep it; the answer says how it stands.
	if out := f.ok("PATCH", "/api/chores/"+hang, f.mom, map[string]any{"notes": "Pegs are in the shed"}); out["waiting"] != true {
		t.Errorf("%v", out)
	}
	// A one-off due later still holds it up; retiring it lets go.
	pegs := add("Buy pegs", map[string]any{"due": "2031-01-01"})
	f.ok("PATCH", "/api/chores/"+hang, f.mom, map[string]any{"after": []string{pegs}})
	if !waits(hang) {
		t.Error("not waiting for a one-off")
	}
	f.ok("DELETE", "/api/chores/"+pegs, f.mom, nil)
	if waits(hang) {
		t.Error("waiting for a retired chore")
	}
	for _, c := range f.ok("GET", "/api/chores?archived=1", f.mom, nil)["chores"].([]any) {
		if c.(map[string]any)["waiting"] == true {
			t.Errorf("waiting for a retired chore, with those shown: %v", c)
		}
	}
	f.ok("PATCH", "/api/chores/"+hang, f.mom, map[string]any{"after": []string{wash}})
	f.ok("PATCH", "/api/chores/"+hang, f.mom, map[string]any{"after": []string{}})
	if waits(hang) {
		t.Error("taken off, still waiting")
	}
	// By its name, in a note written by hand.
	p := filepath.Join(filepath.Dir(f.e.dataFile()), "vault", "Chores", "Hang it out.md")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(p, []byte(strings.Replace(string(b), "after: []", `after: ["[[Run the Machine]]"]`, 1)), 0o600)
	if !waits(hang) {
		t.Errorf("by name: %s", b)
	}
}

// Someone can't make a chore wait for one they can't see, and isn't told its name.
func TestWaitingKeepsOthersChoresPrivate(t *testing.T) {
	f := newWaitFamily(t)
	secret := f.ok("POST", "/api/chores", f.mom, map[string]any{"title": "Wrap the present", "who": []string{f.dadID}})["id"].(string)
	mine := f.ok("POST", "/api/chores", f.mom, map[string]any{"title": "Tidy up", "who": []string{f.kidID}, "after": []string{secret}})["id"].(string)
	c := f.chore(f.kid, mine)
	if c == nil || c["waiting"] != true || f.chore(f.kid, secret) != nil {
		t.Errorf("%v", c)
	}
	kid, _ := f.e.app.store.MemberByID(f.kidID)
	if msg := f.e.app.checkChoreAfter(kid, "", &[]string{secret}); msg == "" {
		t.Error("a younger child chose a chore they can't see")
	}
}

// A chore whose time comes while it's waiting is reminded about once the other is done, and once.
func TestReminderWaitsToo(t *testing.T) {
	f := newWaitFamily(t)
	wash := f.ok("POST", "/api/chores", f.mom, map[string]any{"title": "Run the machine"})["id"].(string)
	f.ok("POST", "/api/chores", f.mom, map[string]any{"title": "Hang it out", "who": []string{f.teenID}, "when": "10:00", "after": []string{wash}})
	cr := &choreReminders{sent: map[string]bool{}}
	n := func(clock string) (n int) {
		f.e.app.remindChores(cr, todayAt(clock))
		evs, _ := f.e.app.store.EventsFor(f.teenID, 0)
		for _, e := range evs {
			if e.Type == EventChore && e.Kind == "due" {
				n++
			}
		}
		return n
	}
	if a, b := n("10:00"), n("10:31"); a != 0 || b != 0 {
		t.Errorf("reminded while waiting: %d, %d", a, b)
	}
	f.ok("POST", "/api/chores/"+wash+"/done", f.mom, nil)
	if a, b := n("14:00"), n("14:01"); a != 1 || b != 1 {
		t.Errorf("once it's done: %d, then %d", a, b)
	}
}
