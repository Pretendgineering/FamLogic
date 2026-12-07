package main

import (
	"testing"
	"time"
)

// Starts and ends for to-dos, lists and chores. Arriving starts what waits for it; leaving, or
// an end time, ends what's still to do without doing it (kept with why, out of Mine for every
// app, the item's id unchanged); doing it later is still done; a list's end ends its items; a
// chore due today waits for its start time or for someone to arrive. Places must be ones the
// person can see, and times well formed.
func TestTaskStartsAndEnds(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "tasks": true}, "setupDone": true})
	_, adm := e.do("GET", "/api/admin/members", "", nil)
	family := adm["circles"].([]any)[0].(map[string]any)["id"].(string)
	e.cookie = nil
	for _, p := range []string{"School", "Shops"} {
		e.status("POST", "/api/places", f.mom, map[string]any{"circleId": family, "name": p, "lat": homeLat, "lon": homeLon, "radius": 100})
	}
	_, l := e.status("POST", "/api/lists", f.mom, map[string]any{"title": "Errands", "who": []string{f.momID, f.teenID}})
	lid := l["id"].(string)
	members := func() []Member { return e.app.store.Members() }
	item := func(text string) ListItem {
		g, _ := e.app.lists.get(lid, members())
		for _, it := range g.Items {
			if it.Text == text {
				return it
			}
		}
		t.Fatalf("no item %q", text)
		return ListItem{}
	}

	// Bad input.
	for _, bad := range []map[string]any{{"text": "x", "startArrive": "Nowhere"}, {"text": "x", "endsAt": "tonight"}, {"text": "x", "startTime": "3pm"}} {
		if st, _ := e.status("POST", "/api/lists/"+lid+"/items", f.mom, bad); st != 400 {
			t.Fatalf("%v: %d", bad, st)
		}
	}

	// Starts at a time: later today waits; a start time alone means today.
	later := time.Now().Add(2 * time.Hour)
	if later.Day() != time.Now().Day() || familyDay(later) != familyDay(time.Now()) {
		later = time.Now() // (near midnight: skip the "later today" half)
	}
	if st, got := e.status("POST", "/api/lists/"+lid+"/items", f.mom, map[string]any{"text": "Call the bank", "startTime": later.Format("15:04")}); st != 200 {
		t.Fatalf("start time: %d %v", st, got)
	}
	if it := item("Call the bank"); it.Starts != today() || it.StartTime == "" || it.NotYet != later.After(time.Now().Add(time.Minute)) {
		t.Fatalf("start time: %+v", it)
	}

	// Starts on arriving at school: waits; the teen arriving starts it, its id unchanged.
	e.status("POST", "/api/lists/"+lid+"/items", f.mom, map[string]any{"text": "Hand in the form", "who": f.teenID, "startArrive": "school", "endLeave": "School"})
	before := item("Hand in the form")
	if !before.NotYet || before.StartArrive != "School" || before.EndLeave != "School" {
		t.Fatalf("waiting: %+v", before)
	}
	e.app.itemsPlace(f.momID, "School", false) // not hers
	if !item("Hand in the form").NotYet {
		t.Fatal("Mom's arrival started the teen's to-do")
	}
	e.app.itemsPlace(f.teenID, "School", false)
	started := item("Hand in the form")
	if started.NotYet || started.ID != before.ID {
		t.Fatalf("after arriving: %+v (id was %s)", started, before.ID)
	}
	// Leaving school ends it, not done, with why; once.
	e.app.itemsPlace(f.teenID, "School", true)
	ended := item("Hand in the form")
	if ended.Done || ended.Ended != "left School" || !ended.NotYet || ended.ID != before.ID {
		t.Fatalf("after leaving: %+v", ended)
	}
	// Done later after all: done, no longer ended.
	if st, _ := e.status("PATCH", "/api/lists/"+lid+"/items/"+ended.ID, f.teen, map[string]any{"done": true}); st != 200 {
		t.Fatalf("tick: %d", st)
	}
	if it := item("Hand in the form"); !it.Done || it.Ended != "" {
		t.Fatalf("done late: %+v", it)
	}

	// Ends at a time that's gone by: ended by the minute's look, once.
	e.status("POST", "/api/lists/"+lid+"/items", f.mom, map[string]any{"text": "Return the library book", "endsAt": familyDay(time.Now()).AddDate(0, 0, -1).Format("2006-01-02") + " 18:00"})
	if !e.app.taskEndsAt(time.Now()) || item("Return the library book").Ended != "its time ended" {
		t.Fatalf("ends at: %+v", item("Return the library book"))
	}
	if e.app.taskEndsAt(time.Now()) {
		t.Fatal("ended twice")
	}
	// Changing its end opens it again.
	id := item("Return the library book").ID
	e.status("PATCH", "/api/lists/"+lid+"/items/"+id, f.mom, map[string]any{"endsAt": familyDay(time.Now()).AddDate(0, 0, 2).Format("2006-01-02")})
	if it := item("Return the library book"); it.Ended != "" || it.NotYet {
		t.Fatalf("reopened: %+v", it)
	}

	// A list that ends on leaving the shops: its items not done end with it.
	_, sl := e.status("POST", "/api/lists", f.mom, map[string]any{"title": "Shopping", "who": []string{f.momID}})
	sid := sl["id"].(string)
	e.status("POST", "/api/lists/"+sid+"/items", f.mom, map[string]any{"text": "Milk"})
	if st, _ := e.status("PUT", "/api/lists/"+sid+"/start", f.mom, map[string]any{"endLeave": []string{"Nowhere"}}); st != 400 {
		t.Fatalf("unknown place: %d", st)
	}
	if st, got := e.status("PUT", "/api/lists/"+sid+"/start", f.mom, map[string]any{"endLeave": []string{"shops"}, "ends": "soon"}); st != 400 {
		t.Fatalf("bad ends: %d %v", st, got)
	}
	e.status("PUT", "/api/lists/"+sid+"/start", f.mom, map[string]any{"endLeave": []string{"shops"}})
	e.app.itemsPlace(f.momID, "Shops", true)
	g, _ := e.app.lists.get(sid, members())
	if g.EndedWhy != "left Shops" || g.Items[0].Ended != "left Shops" || !g.Items[0].NotYet || g.Items[0].Done {
		t.Fatalf("list ended: %+v", g)
	}
	// Setting its end again opens it.
	_, got := e.status("PUT", "/api/lists/"+sid+"/start", f.mom, map[string]any{"endLeave": []string{}})
	if got["endedWhy"] != nil {
		t.Fatalf("reopened list: %v", got)
	}

	// Steward sets them too, as the asker.
	mom, _ := e.app.store.MemberByID(f.momID)
	milkID := item("Call the bank").ID
	if r, _ := e.app.runCall(mom, "edit_list_item", `{"list_id":"`+lid+`","item_id":"`+milkID+`","endLeave":"shops"}`); item("Call the bank").EndLeave != "Shops" {
		t.Fatalf("Steward: %s", asJSON(r))
	}

	// Chores: due today, waiting for a time, or for someone to arrive.
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "tasks": true, "chores": true}, "setupDone": true})
	e.cookie = nil
	if st, _ := e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Bad", "every": "day", "starts": "3pm"}); st != 400 {
		t.Fatalf("bad start: %d", st)
	}
	if st, _ := e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Bad", "every": "day", "starts": "21:00", "ends": "20:00"}); st != 400 {
		t.Fatalf("starts after it ends: %d", st)
	}
	_, c := e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Unpack the bag", "every": "day", "due": today(), "who": []string{f.teenID}, "startArrive": []string{"school"}})
	cid := c["id"].(string)
	if c["notYet"] != true || asSlice(c["startArrive"])[0] != "School" {
		t.Fatalf("chore waiting: %v", c)
	}
	e.app.choresArrive(f.momID, "School")
	if ch, _ := e.app.choreByID(cid); !ch.NotYet {
		t.Fatal("Mom's arrival started the teen's chore")
	}
	e.app.choresArrive(f.teenID, "School")
	if ch, _ := e.app.choreByID(cid); ch.NotYet || ch.Started != today() {
		t.Fatalf("chore after arriving: %+v", ch)
	}
	// A start time: before it, not yet; after it, on. (Pure: the clock is given.)
	day := familyDay(time.Now())
	ch := Chore{Every: "day", Due: day.Format("2006-01-02"), Starts: "15:00"}
	if !choreNotYet(ch, day.Add(14*time.Hour)) || choreNotYet(ch, day.Add(16*time.Hour)) {
		t.Fatal("start time")
	}
	if choreNotYet(Chore{Every: "day", Due: day.AddDate(0, 0, -1).Format("2006-01-02"), Starts: "15:00"}, day.Add(14*time.Hour)) {
		t.Fatal("an overdue chore isn't waiting to start")
	}
}
