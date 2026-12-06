package main

import (
	"strings"
	"testing"
	"time"
)

// Fence reminders go off the moment someone comes in (or goes out), not after the two-minute
// stop the family's "arrived" announcement waits for.
func TestFenceRemindersGoOffAtOnce(t *testing.T) {
	s, ms := newStoreWithMembers(t, "Sam", "Mom")
	sam, mom := ms[0].ID, ms[1].ID
	family := s.Circles()[0].ID
	at(t, s, sam, 2000, 20)
	home, _ := s.CreatePlace(mom, Place{CircleID: family, Name: "Home", Lat: homeLat, Lon: homeLon, Radius: 100})
	s.AddReminder(sam, home.ID, "Take the trash out", false)
	s.AddReminder(sam, home.ID, "Lock the door", true)
	_, cs := s.EventsFor(sam, -1)
	_, cm := s.EventsFor(mom, -1)

	// One fix inside, still moving: the reminder now; the announcement not yet.
	tick++
	lat, lon := north(homeLat, homeLon, 10)
	s.UpdateLocation(sam, Location{Lat: lat, Lon: lon, Accuracy: 10, Speed: 8, Time: tick})
	if got := strings.Join(typesFor(s, sam, cs), ","); got != "reminder:Sam:arrive:Take the trash out" {
		t.Fatalf("on coming in: %s", got)
	}
	if strings.Contains(placeEvents(s, mom, cm), "arrived") {
		t.Fatal("arrival announced without the wait")
	}
	// Staying: the announcement comes, the reminder doesn't go again.
	at(t, s, sam, 20, 10)
	stay(s, sam, 3*time.Minute)
	if n := strings.Count(strings.Join(typesFor(s, sam, cs), ","), "reminder"); n != 1 {
		t.Fatalf("reminders after staying: %d", n)
	}
	// A blip at the edge (the fix's accuracy reaches back in): no "leaving" yet.
	at(t, s, sam, 160, 60)
	if n := strings.Count(strings.Join(typesFor(s, sam, cs), ","), "leave"); n != 0 {
		t.Fatal("left on a blip")
	}
	// Clearly out: at once.
	at(t, s, sam, 180, 10)
	if got := typesFor(s, sam, cs); got[len(got)-1] != "reminder:Sam:leave:Lock the door" {
		t.Fatalf("on going out: %v", got)
	}
}

// Someone already inside when FamLogic updates (no Near yet) isn't reminded as if they'd come in.
func TestNoReminderForWhereYouAlreadyAre(t *testing.T) {
	s, ms := newStoreWithMembers(t, "Sam", "Mom")
	sam, mom := ms[0].ID, ms[1].ID
	family := s.Circles()[0].ID
	at(t, s, sam, 10, 10)
	home, _ := s.CreatePlace(mom, Place{CircleID: family, Name: "Home", Lat: homeLat, Lon: homeLon, Radius: 100})
	s.mu.Lock()
	s.d.Members[sam].Presence[home.ID].Near = nil // as saved by an older FamLogic
	s.mu.Unlock()
	s.AddReminder(sam, home.ID, "Take the trash out", false)
	_, cs := s.EventsFor(sam, -1)
	at(t, s, sam, 20, 10)
	if got := typesFor(s, sam, cs); len(got) != 0 {
		t.Fatalf("reminded where they already were: %v", got)
	}
}

// To-dos with a fence: 📍 on coming in, 🚪 on going out, each at once.
func TestToDoFenceArriveAndLeave(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "todos": true}, "setupDone": true})
	_, adm := e.do("GET", "/api/admin/members", "", nil)
	family := adm["circles"].([]any)[0].(map[string]any)["id"].(string)
	e.cookie = nil
	e.status("POST", "/api/places", f.mom, map[string]any{"circleId": family, "name": "Corner Shop", "lat": homeLat, "lon": homeLon, "radius": 100})
	_, l := e.status("POST", "/api/lists", f.mom, map[string]any{"title": "Errands", "kind": "todos", "who": []string{f.momID}})
	id := l["id"].(string)
	e.status("POST", "/api/lists/"+id+"/items", f.mom, map[string]any{"text": "Buy stamps", "fence": "Corner Shop"})
	e.status("POST", "/api/lists/"+id+"/items", f.mom, map[string]any{"text": "Order the cake", "fence": "Corner Shop", "starts": "2999-01-01"}) // not yet
	_, got := e.status("POST", "/api/lists/"+id+"/items", f.mom, map[string]any{"text": "Post the letter", "fence": "Corner Shop", "fenceLeave": true})
	it := got["items"].([]any)[2].(map[string]any)
	if it["fence"] != "Corner Shop" || it["fenceLeave"] != true {
		t.Fatalf("leave item: %v", it)
	}
	s := e.app.store
	at(t, s, f.momID, 2000, 10)
	_, cur := s.EventsFor(f.momID, -1)
	wait := func(want string) {
		t.Helper()
		for i := 0; i < 100; i++ { // fence to-dos are looked up off the location lock
			if strings.Contains(strings.Join(typesFor(s, f.momID, cur), ","), want) {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("no %q in %v", want, typesFor(s, f.momID, cur))
	}
	at(t, s, f.momID, 10, 10)
	wait("reminder:Mom:arrive:Buy stamps")
	if strings.Contains(strings.Join(typesFor(s, f.momID, cur), ","), "Post the letter") {
		t.Fatal("the leaving one went off on arriving")
	}
	if strings.Contains(strings.Join(typesFor(s, f.momID, cur), ","), "Order the cake") {
		t.Fatal("a to-do that hasn't started yet went off")

	}
	at(t, s, f.momID, 400, 10)
	wait("reminder:Mom:leave:Post the letter")
	// Changing it to arriving keeps it.
	_, got = e.status("PATCH", "/api/lists/"+id+"/items/"+it["id"].(string), f.mom, map[string]any{"fence": "Corner Shop", "fenceLeave": false})
	if it := got["items"].([]any)[2].(map[string]any); it["fenceLeave"] != nil || it["fence"] != "Corner Shop" {
		t.Fatalf("changed: %v", it)
	}
}
