package main

import "testing"

// Each display has its own access: a grown-up sets View or Off per part, the server holds
// the line for the display's own requests and for Steward on it, and other displays keep theirs.
func TestDisplayAccessPerDisplay(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	pair := func(name string) (string, string) {
		e.do("POST", "/api/admin/login", "", map[string]string{"password": "correct horse"})
		_, ms := e.status("GET", "/api/admin/members", "", nil)
		circle := ms["circles"].([]any)[0].(map[string]any)["id"].(string)
		_, inv := e.status("POST", "/api/admin/invites", "", map[string]any{"name": name, "circleId": circle, "access": "display"})
		_, joined := e.status("POST", "/api/join", "", map[string]any{"code": inv["code"]})
		return joined["token"].(string), joined["member"].(map[string]any)["id"].(string)
	}
	den, denID := pair("Den")
	hall, _ := pair("Hall")
	_, ch := e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Feed the cat", "every": "day", "due": today()})
	chore := ch["id"].(string)

	// Only grown-ups set it; a child and a display can't.
	for _, who := range []string{f.kid, f.teen, den} {
		if st, _ := e.status("GET", "/api/display/access", who, nil); st != 403 {
			t.Fatalf("non-grown-up reading display access: %d", st)
		}
	}
	if st, _ := e.status("PUT", "/api/display/access/"+denID, f.mom, map[string]any{"levels": map[string]string{"chores": "nope"}}); st != 400 {
		t.Fatalf("bad level: %d", st)
	}
	if st, _ := e.status("PUT", "/api/display/access/"+f.dadID, f.mom, map[string]any{"levels": map[string]string{"chores": "view"}}); st != 404 {
		t.Fatalf("a person is not a display: %d", st)
	}
	if st, got := e.status("PUT", "/api/display/access/"+denID, f.mom, map[string]any{"levels": map[string]string{"chores": "view", "calendar": "off"}}); st != 200 {
		t.Fatalf("setting the den's access: %d %v", st, got)
	}

	// The den shows chores but can't tick them; the hall still can.
	if st, _ := e.status("GET", "/api/chores", den, nil); st != 200 {
		t.Fatalf("den reading chores: %d", st)
	}
	if st, _ := e.status("POST", "/api/chores/"+chore+"/done", den, map[string]any{"by": f.kidID}); st != 403 {
		t.Fatalf("view-only den ticking: %d", st)
	}
	if st, _ := e.status("POST", "/api/chores/"+chore+"/done", hall, map[string]any{"by": f.kidID}); st != 200 {
		t.Fatalf("hall ticking: %d", st)
	}
	// The calendar is off for the den: not read, and not on its board.
	if st, _ := e.status("GET", "/api/events?from=0&to=1", den, nil); st != 403 {
		t.Fatalf("den reading the calendar: %d", st)
	}
	_, b := e.status("GET", "/api/display/board", den, nil)
	if _, has := b["events"]; has {
		t.Fatal("events on the den's board")
	}
	if acc, _ := b["access"].(map[string]any); acc["chores"] != "view" || acc["calendar"] != "off" || acc["meals"] != "edit" {
		t.Fatalf("board access: %v", b["access"])
	}
	_, hb := e.status("GET", "/api/display/board", hall, nil)
	if _, has := hb["events"]; !has {
		t.Fatal("hall lost its calendar")
	}

	// Steward on the den acts only as far as the den may.
	var tv *Member
	for _, m := range e.app.store.Members() {
		if m.ID == denID {
			mm := m
			tv = &mm
		}
	}
	out, _ := e.app.callAs(tv, e.app.handleChoreDone, "POST", "/api/chores/"+chore+"/done", map[string]string{"id": chore}, map[string]any{"by": f.teenID}).(map[string]any)
	if out["status"] != 403 {
		t.Fatalf("Steward on the den ticking: %v", out)
	}

	// Putting it back to Edit gives the den its ticks again.
	e.status("PUT", "/api/display/access/"+denID, f.dad, map[string]any{"levels": map[string]string{"chores": "edit", "calendar": "edit"}})
	if st, _ := e.status("POST", "/api/chores/"+chore+"/undo", den, map[string]any{"date": today()}); st != 200 {
		t.Fatalf("den after Edit again: %d", st)
	}
	_, list := e.status("GET", "/api/display/access", f.mom, nil)
	if n := len(list["displays"].([]any)); n != 2 {
		t.Fatalf("displays listed: %d", n)
	}
}
