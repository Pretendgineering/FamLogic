package main

import "testing"

// The family display (a TV) ticks the family's chores for whoever did them, and can take a tick back.
func TestDisplayTicksChores(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.do("POST", "/api/admin/login", "", map[string]string{"password": "correct horse"})
	_, ms := e.status("GET", "/api/admin/members", "", nil)
	circle := ms["circles"].([]any)[0].(map[string]any)["id"].(string)
	_, inv := e.status("POST", "/api/admin/invites", "", map[string]any{"name": "Living room", "circleId": circle, "access": "display"})
	_, joined := e.status("POST", "/api/join", "", map[string]any{"code": inv["code"]})
	tv, _ := joined["token"].(string)
	if tv == "" {
		t.Fatalf("pairing: %v", joined)
	}
	// The family's chore: a display shows and ticks only those.
	_, ch := e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Feed the cat", "every": "day", "due": today()})
	id := ch["id"].(string)
	if st, got := e.status("POST", "/api/chores/"+id+"/done", tv, map[string]any{"by": f.teenID}); st != 200 {
		t.Fatalf("display ticking for the teen: %d %v", st, got)
	}
	_, list := e.status("GET", "/api/chores", f.mom, nil)
	for _, x := range list["chores"].([]any) {
		c := x.(map[string]any)
		if c["id"] == id {
			done := c["done"].([]any)
			if len(done) == 0 || done[0].(map[string]any)["by"] != f.teenID {
				t.Fatalf("done by: %v", c["done"])
			}
		}
	}
	if st, _ := e.status("POST", "/api/chores/"+id+"/undo", tv, map[string]any{"date": today()}); st != 200 {
		t.Fatalf("display taking it back: %d", st)
	}
	// A child still can't tick for someone else.
	if st, _ := e.status("POST", "/api/chores/"+id+"/done", f.kid, map[string]any{"by": f.teenID}); st != 403 {
		t.Fatalf("kid ticking for the teen: %d", st)
	}
}

// A display is a screen, not a person: no points for it.
func TestDisplayEarnsNoPoints(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.do("POST", "/api/admin/login", "", map[string]string{"password": "correct horse"})
	_, ms := e.status("GET", "/api/admin/members", "", nil)
	circle := ms["circles"].([]any)[0].(map[string]any)["id"].(string)
	_, inv := e.status("POST", "/api/admin/invites", "", map[string]any{"name": "Living room", "circleId": circle, "access": "display"})
	e.status("POST", "/api/join", "", map[string]any{"code": inv["code"]})
	_, ms = e.status("GET", "/api/admin/members", "", nil)
	tvID := ""
	for _, x := range ms["members"].([]any) {
		if m := x.(map[string]any); m["access"] == "display" {
			tvID, _ = m["id"].(string)
		}
	}
	if tvID == "" {
		t.Fatalf("no display in %v", ms["members"])
	}
	if st, _ := e.status("POST", "/api/members/"+tvID+"/stars", f.mom, map[string]any{"add": 5}); st != 400 {
		t.Fatalf("points for a display: %d", st)
	}
	if st, _ := e.status("POST", "/api/members/"+f.kidID+"/stars", f.mom, map[string]any{"add": 5}); st != 204 && st != 200 {
		t.Fatalf("points for a child: %d", st)
	}
}
