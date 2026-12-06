package main

import "testing"

// A younger child ticks off their own chores and routine steps, and nothing of anyone else's;
// ticking never lets them change, add or remove anything.
func TestYoungerChildTicksOnlyTheirOwn(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "chores": true, "routines": true}, "setupDone": true})
	e.cookie = nil
	_, mine := e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Feed the fish", "who": []string{f.kidID}, "every": "day", "due": today()})
	_, theirs := e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Mow the lawn", "who": []string{f.teenID}, "every": "week", "due": today()})
	if st, _ := e.status("POST", "/api/chores/"+mine["id"].(string)+"/done", f.kid, nil); st != 200 {
		t.Fatalf("own chore: %d", st)
	}
	if st, _ := e.status("POST", "/api/chores/"+theirs["id"].(string)+"/done", f.kid, nil); st != 403 {
		t.Fatalf("someone else's chore: %d", st)
	}
	if st, _ := e.status("POST", "/api/chores/"+mine["id"].(string)+"/done", f.kid, map[string]any{"by": f.teenID}); st != 403 {
		t.Fatalf("ticking for someone else: %d", st)
	}
	if st, _ := e.status("PATCH", "/api/chores/"+mine["id"].(string), f.kid, map[string]any{"every": "month"}); st != 403 {
		t.Fatalf("changing their own chore's schedule: %d", st)
	}

	_, own := e.status("POST", "/api/routines", f.mom, map[string]any{"title": "Bedtime", "who": []string{f.kidID}, "items": []string{"Bath"}})
	_, teen := e.status("POST", "/api/routines", f.mom, map[string]any{"title": "Homework", "who": []string{f.teenID}, "items": []string{"Maths"}})
	step := func(r map[string]any) string { return r["items"].([]any)[0].(map[string]any)["id"].(string) }
	if st, _ := e.status("POST", "/api/routines/"+own["id"].(string)+"/items/"+step(own), f.kid, map[string]any{"done": true}); st != 200 {
		t.Fatalf("own routine step: %d", st)
	}
	if st, _ := e.status("POST", "/api/routines/"+teen["id"].(string)+"/items/"+step(teen), f.kid, map[string]any{"done": true}); st != 404 {
		t.Fatalf("someone else's routine step: %d", st)
	}
	if st, _ := e.status("PUT", "/api/routines/"+own["id"].(string), f.kid, map[string]any{"title": "Bed"}); st != 403 {
		t.Fatalf("changing their own routine: %d", st)
	}
}
