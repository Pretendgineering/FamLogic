package main

import "testing"

// A younger child ticks off their own chores and routine steps, and nothing of anyone else's,
// nor the family's unless an admin allows it; ticking never lets them change, add or remove anything.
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

	// Things for nobody in particular, or for the whole family by name, aren't theirs to tick
	// just because they're there: they need to be given to the child by name.
	_, anyone := e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Empty the bins", "every": "week", "due": today()})
	_, family := e.status("POST", "/api/routines", f.mom, map[string]any{"title": "Tidy up", "items": []string{"Toys away"}})
	_, all := e.status("POST", "/api/routines", f.mom, map[string]any{"title": "Morning", "who": []string{"everyone"}, "items": []string{"Teeth"}})
	if st, _ := e.status("POST", "/api/chores/"+anyone["id"].(string)+"/done", f.kid, nil); st != 403 {
		t.Fatalf("a chore for nobody in particular: %d", st)
	}
	for _, r := range []map[string]any{family, all} {
		if st, _ := e.status("POST", "/api/routines/"+r["id"].(string)+"/items/"+step(r), f.kid, map[string]any{"done": true}); st != 404 {
			t.Fatalf("family routine %v: %d", r["title"], st)
		}
	}
	_, seen := e.status("GET", "/api/routines", f.kid, nil)
	if got := len(seen["routines"].([]any)); got != 1 {
		t.Fatalf("the kid sees %d routines, want only their own", got)
	}
	// The teen (an older child) and grown-ups are as before.
	if st, _ := e.status("POST", "/api/chores/"+anyone["id"].(string)+"/done", f.teen, nil); st != 200 {
		t.Fatalf("teen, a chore for anyone: %d", st)
	}
	if st, _ := e.status("POST", "/api/routines/"+family["id"].(string)+"/items/"+step(family), f.dad, map[string]any{"done": true}); st != 200 {
		t.Fatalf("Dad, the family routine: %d", st)
	}
	// An admin can give the child more: Chores and Routines in full.
	if _, err := e.app.store.SetKidSettings(f.kidID, "younger", map[string]string{"chores": LevelFull, "routines": LevelFull}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.status("POST", "/api/chores/"+anyone["id"].(string)+"/done", f.kid, map[string]any{"date": today()}); st != 200 {
		t.Fatalf("granted, a chore for anyone: %d", st)
	}
	if st, _ := e.status("POST", "/api/routines/"+all["id"].(string)+"/items/"+step(all), f.kid, map[string]any{"done": true}); st != 200 {
		t.Fatalf("granted, the family routine: %d", st)
	}
}
