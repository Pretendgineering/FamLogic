package main

import (
	"fmt"
	"sync"
	"testing"
)

// Phones that were offline send their changes when they reconnect, often several at once and
// sometimes twice (a retry after a dropped reply). Nothing is lost, nothing counts twice, and
// nobody is told twice.
func TestOfflineChangesAndRetries(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "tasks": true, "chores": true}, "setupDone": true})
	e.cookie = nil

	// Two grown-ups' phones reconnect at once, each with 15 items added offline: all 30 arrive.
	_, l := e.status("POST", "/api/lists", f.mom, map[string]any{"title": "Test shopping"})
	list := l["id"].(string)
	var wg sync.WaitGroup
	for _, tok := range []string{f.mom, f.dad} {
		for i := range 15 {
			wg.Add(1)
			go func(tok string, i int) {
				defer wg.Done()
				e.do("POST", "/api/lists/"+list+"/items", tok, map[string]any{"text": fmt.Sprintf("Test item %s %d", tok[:4], i)})
			}(tok, i)
		}
	}
	wg.Wait()
	_, got := e.status("GET", "/api/lists", f.mom, nil)
	n := 0
	for _, x := range got["lists"].([]any) {
		if x.(map[string]any)["id"] == list {
			n = len(x.(map[string]any)["items"].([]any))
		}
	}
	if n != 30 {
		t.Fatalf("items after both phones reconnected: %d, want 30", n)
	}

	// A list each person does: two children tick every item at once, each tick sent twice.
	_, l = e.status("POST", "/api/lists", f.mom, map[string]any{"title": "Test camp", "who": []string{f.kidID, f.teenID}})
	camp := l["id"].(string)
	var items []string
	for i := range 6 {
		_, l = e.status("POST", "/api/lists/"+camp+"/items", f.mom, map[string]any{"text": fmt.Sprintf("Test pack %d", i), "points": 2})
	}
	for _, x := range l["items"].([]any) {
		items = append(items, x.(map[string]any)["id"].(string))
	}
	e.status("PUT", "/api/lists/"+camp+"/each", f.mom, map[string]any{"each": true})
	stars := func(id string) int {
		e.app.store.mu.RLock()
		defer e.app.store.mu.RUnlock()
		return e.app.store.d.Members[id].Stars
	}
	k0, t0 := stars(f.kidID), stars(f.teenID)
	for _, tok := range []string{f.kid, f.teen} {
		for _, it := range items {
			for range 2 {
				wg.Add(1)
				go func(tok, it string) {
					defer wg.Done()
					e.do("PATCH", "/api/lists/"+camp+"/items/"+it, tok, map[string]any{"done": true})
				}(tok, it)
			}
		}
	}
	wg.Wait()
	if k, tn := stars(f.kidID)-k0, stars(f.teenID)-t0; k != 12 || tn != 12 {
		t.Fatalf("points after doubled ticks: kid %d teen %d, want 12 each", k, tn)
	}
	for _, tok := range []string{f.kid, f.teen} {
		_, out := e.status("GET", "/api/lists", tok, nil)
		for _, x := range out["lists"].([]any) {
			if x.(map[string]any)["id"] != camp {
				continue
			}
			for _, it := range x.(map[string]any)["items"].([]any) {
				if it.(map[string]any)["done"] != true {
					t.Fatalf("an item not ticked for one child: %v", it)
				}
			}
		}
	}

	// A chore ticked offline, sent five times as the phone reconnects: one tick, one set of
	// stars, and the other parent is told once.
	_, ch := e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Test bins", "every": "day", "due": today(), "who": []string{f.teenID}, "stars": 2})
	chore := ch["id"].(string)
	_, before := e.do("GET", "/api/members?since=0", f.dad, nil)
	since := itoa(int64(before["cursor"].(float64)))
	s0 := stars(f.teenID)
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			e.do("POST", "/api/chores/"+chore+"/done", f.teen, map[string]any{})
		}()
	}
	wg.Wait()
	if got := stars(f.teenID) - s0; got != 2 {
		t.Fatalf("stars after five sends: %d, want 2", got)
	}
	_, after := e.do("GET", "/api/members?since="+since, f.dad, nil)
	told := 0
	for _, ev := range after["events"].([]any) {
		if m := ev.(map[string]any); m["type"] == EventChore && m["kind"] == "done" {
			told++
		}
	}
	if told != 1 {
		t.Fatalf("dad told %d times, want once", told)
	}
}
