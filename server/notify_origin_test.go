package main

import "testing"

// Nobody is told about what they did themselves, on any of their devices; everyone else who
// would be told still is. A chore ticked by one parent for a child: the child and that parent
// hear nothing, the other parent does. A routine started for someone: whoever started it
// hears nothing. A family display ticking for a child: both parents hear (the TV is no one).
func TestNoNotificationForWhatYouDid(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "tasks": true, "chores": true, "routines": true}, "setupDone": true})
	_, ms := e.status("GET", "/api/admin/members", "", nil)
	circle := ms["circles"].([]any)[0].(map[string]any)["id"].(string)
	_, inv := e.do("POST", "/api/admin/invites", "", map[string]string{"name": "Test TV", "access": "display", "circleId": circle})
	e.cookie = nil
	_, tvOut := e.do("POST", "/api/join", "", map[string]string{"code": inv["code"].(string), "name": "Test TV"})
	tv := tvOut["token"].(string)
	cursor := func(tok string) string {
		_, out := e.do("GET", "/api/members?since=0", tok, nil)
		return itoa(int64(out["cursor"].(float64)))
	}
	told := func(tok, since, typ, kind string) bool {
		_, out := e.do("GET", "/api/members?since="+since, tok, nil)
		for _, ev := range out["events"].([]any) {
			if m := ev.(map[string]any); m["type"] == typ && (kind == "" || m["kind"] == kind) {
				return true
			}
		}
		return false
	}
	_, ch := e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Test feed the fish", "every": "day", "due": today(), "who": []string{f.teenID}})
	chore := ch["id"].(string)
	m0, d0, t0 := cursor(f.mom), cursor(f.dad), cursor(f.teen)
	if st, _ := e.status("POST", "/api/chores/"+chore+"/done", f.mom, map[string]any{"by": f.teenID}); st != 200 {
		t.Fatalf("mom ticking for the teen: %d", st)
	}
	if told(f.mom, m0, EventChore, "done") || told(f.teen, t0, EventChore, "done") {
		t.Fatal("told the one who ticked it, or the one it was ticked for")
	}
	if !told(f.dad, d0, EventChore, "done") {
		t.Fatal("dad wasn't told")
	}
	// The TV ticks it: it's no one, so both parents hear.
	_, ch2 := e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Test water the plants", "every": "day", "due": today()})
	m0, d0 = cursor(f.mom), cursor(f.dad)
	if st, _ := e.status("POST", "/api/chores/"+ch2["id"].(string)+"/done", tv, map[string]any{"by": f.teenID}); st != 200 {
		t.Fatalf("tv ticking: %d", st)
	}
	if !told(f.mom, m0, EventChore, "done") || !told(f.dad, d0, EventChore, "done") {
		t.Fatal("a parent wasn't told about the TV's tick")
	}
	// A routine started for mom and the teen by mom: mom hears nothing, the teen does.
	_, rt := e.status("POST", "/api/routines", f.mom, map[string]any{"title": "Test bedtime", "items": []string{"Teeth"}, "who": []string{f.momID, f.teenID}})
	id, _ := rt["id"].(string)
	if id == "" {
		t.Fatalf("routine: %v", rt)
	}
	m0, t0 = cursor(f.mom), cursor(f.teen)
	if st, got := e.status("POST", "/api/routines/"+id+"/start", f.mom, map[string]any{"who": []string{f.momID, f.teenID}}); st != 200 {
		t.Fatalf("start: %d %v", st, got)
	}
	if told(f.mom, m0, EventRoutineStart, "") {
		t.Fatal("mom told about the routine she started")
	}
	if !told(f.teen, t0, EventRoutineStart, "") {
		t.Fatal("the teen wasn't told")
	}
}
