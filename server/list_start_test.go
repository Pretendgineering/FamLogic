package main

import (
	"strings"
	"testing"
	"time"
)

// A list that starts on arriving: waits (its items out of Mine, their own place reminders quiet)
// until someone it's for gets there, then starts once; someone it isn't for doesn't start it;
// a place you can't see can't be chosen; setting it while someone's there starts it now.
func TestListStartsOnArrival(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "tasks": true}, "setupDone": true})
	_, adm := e.do("GET", "/api/admin/members", "", nil)
	family := adm["circles"].([]any)[0].(map[string]any)["id"].(string)
	e.cookie = nil
	e.status("POST", "/api/places", f.mom, map[string]any{"circleId": family, "name": "Cabin", "lat": homeLat, "lon": homeLon, "radius": 100})
	_, l := e.status("POST", "/api/lists", f.mom, map[string]any{"title": "Cabin opening", "who": []string{f.momID}})
	id := l["id"].(string)
	e.status("POST", "/api/lists/"+id+"/items", f.mom, map[string]any{"text": "Turn the water on", "fence": "Cabin"})
	if st, _ := e.status("PUT", "/api/lists/"+id+"/start", f.mom, map[string]any{"arrive": []string{"Nowhere"}}); st != 400 {
		t.Fatalf("an unknown place: %d", st)
	}
	st, got := e.status("PUT", "/api/lists/"+id+"/start", f.mom, map[string]any{"arrive": []string{"cabin"}})
	if st != 200 || got["waiting"] != true || asSlice(got["startArrive"])[0] != "Cabin" {
		t.Fatalf("set: %d %v", st, got)
	}
	if it := got["items"].([]any)[0].(map[string]any); it["notYet"] != true {
		t.Fatalf("item should wait: %v", it)
	}
	// A list (not a routine) waiting: arriving with Mom away does nothing for Dad (not his).
	e.app.listsArrive(f.dadID, "Cabin")
	if g, _ := e.app.lists.get(id, e.app.store.Members()); !g.Waiting {
		t.Fatal("Dad's arrival started Mom's list")
	}
	// Mom arrives: started, and her item's own place reminder goes off now it's on.
	s := e.app.store
	at(t, s, f.momID, 2000, 10)
	_, cur := s.EventsFor(f.momID, -1)
	at(t, s, f.momID, 10, 10)
	for i := 0; i < 100; i++ {
		if strings.Contains(strings.Join(typesFor(s, f.momID, cur), ","), "Turn the water on") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	g, _ := e.app.lists.get(id, e.app.store.Members())
	if g.Waiting || g.Started == "" || g.Items[0].NotYet {
		t.Fatalf("after arriving: %+v", g)
	}
	if !strings.Contains(strings.Join(typesFor(s, f.momID, cur), ","), "reminder:Mom:arrive:Turn the water on") {
		t.Fatalf("the item's reminder didn't go off once started: %v", typesFor(s, f.momID, cur))
	}
	// It starts once: the day is kept.
	started := g.Started
	e.app.listsArrive(f.momID, "Cabin")
	if g, _ := e.app.lists.get(id, e.app.store.Members()); g.Started != started {
		t.Fatal("started again")
	}
	// Set again while Mom is there: it starts at once.
	st, got = e.status("PUT", "/api/lists/"+id+"/start", f.mom, map[string]any{"arrive": []string{"Cabin"}})
	if st != 200 || got["waiting"] == true {
		t.Fatalf("set while there: %d %v", st, got)
	}
	// Cleared: not waiting.
	if st, got := e.status("PUT", "/api/lists/"+id+"/start", f.mom, map[string]any{"arrive": []string{}}); st != 200 || got["waiting"] == true || len(asSlice(got["startArrive"])) != 0 {
		t.Fatalf("clear: %d %v", st, got)
	}
	// A younger child can't set it.
	_, kl := e.status("POST", "/api/lists", f.mom, map[string]any{"title": "Kid stuff", "who": []string{f.kidID}})
	if st, _ := e.status("PUT", "/api/lists/"+kl["id"].(string)+"/start", f.kid, map[string]any{"arrive": []string{"Cabin"}}); st != 403 {
		t.Fatalf("a younger child set a start: %d", st)
	}
}
