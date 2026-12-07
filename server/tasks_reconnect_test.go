package main

import (
	"sync"
	"testing"
	"time"
)

// A client that was offline (or whose server restarted) catches up at once on reconnecting,
// and what it sends again after a lost answer, or at the same time as another client, counts
// once: a tick resent, a chore done twice for the same day, a list item ticked from two phones.
func TestTasksReconnect(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "tasks": true}, "setupDone": true})
	e.cookie = nil
	_, first := e.status("GET", "/api/tasks/changes?since=0", f.dad, nil)
	v0 := int64(first["v"].(float64))

	// Offline: the dad's phone isn't waiting. Meanwhile Mom makes a list and a chore.
	_, l := e.status("POST", "/api/lists", f.mom, map[string]any{"title": "Groceries"})
	lid := l["id"].(string)
	_, it := e.status("POST", "/api/lists/"+lid+"/items", f.mom, map[string]any{"text": "Milk"})
	iid := it["items"].([]any)[0].(map[string]any)["id"].(string)
	_, c := e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Bins out", "every": "week", "who": []string{f.teenID}, "stars": 3})
	cid := c["id"].(string)

	// Back online: the version it had is stale, so the answer comes at once (no 25 s wait).
	start := time.Now()
	_, out := e.status("GET", "/api/tasks/changes?since="+itoa(v0), f.dad, nil)
	if int64(out["v"].(float64)) == v0 || time.Since(start) > 2*time.Second {
		t.Fatalf("reconnect: v %v (was %d) after %v", out["v"], v0, time.Since(start))
	}
	// After a server restart the counter starts again elsewhere: a version from before is just
	// different, so the client fetches again at once too.
	if _, out := e.status("GET", "/api/tasks/changes?since=12345", f.dad, nil); int64(out["v"].(float64)) == 12345 {
		t.Fatal("an old version was taken as current")
	}

	// A tick whose answer was lost, sent again: done once.
	for range 2 {
		if st, _ := e.status("POST", "/api/chores/"+cid+"/done", f.teen, map[string]any{}); st != 200 {
			t.Fatalf("done: %d", st)
		}
	}
	ch, _ := e.app.choreByID(cid)
	if len(ch.Done) != 1 {
		t.Fatalf("a resent tick counted twice: %+v", ch.Done)
	}
	// Two phones tick the same item at once (one catching up after being offline): done once,
	// and unticking from one and ticking from the other leaves it as the last one said.
	var wg sync.WaitGroup
	for _, tok := range []string{f.mom, f.dad, f.mom, f.dad} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			e.status("PATCH", "/api/lists/"+lid+"/items/"+iid, tok, map[string]any{"done": true})
		}()
	}
	wg.Wait()
	g, _ := e.app.lists.get(lid, e.app.store.Members())
	if len(g.Items) != 1 || !g.Items[0].Done {
		t.Fatalf("after ticks from two phones: %+v", g.Items)
	}
	e.status("PATCH", "/api/lists/"+lid+"/items/"+iid, f.mom, map[string]any{"done": false})
	e.status("PATCH", "/api/lists/"+lid+"/items/"+iid, f.mom, map[string]any{"done": false}) // resent
	if g, _ := e.app.lists.get(lid, e.app.store.Members()); g.Items[0].Done {
		t.Fatal("untick lost")
	}
	// The same chore done for the same day by two phones at once: once, so stars aren't doubled.
	_, c2 := e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Feed cat", "every": "day", "who": []string{f.teenID}, "stars": 2})
	cid2 := c2["id"].(string)
	for range 4 {
		wg.Add(1)
		go func() { defer wg.Done(); e.status("POST", "/api/chores/"+cid2+"/done", f.teen, map[string]any{}) }()
	}
	wg.Wait()
	if ch, _ := e.app.choreByID(cid2); len(ch.Done) != 1 {
		t.Fatalf("simultaneous ticks: %+v", ch.Done)
	}
}
