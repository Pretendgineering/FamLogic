package main

import (
	"fmt"
	"strings"
	"testing"
)

// Steward can change an event it (or anyone) made: an all-day event given a time and a place
// keeps its name and people; it asks when two events fit; someone who can only look can't.
func TestStewardEditEvent(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "calendar": true, "tasks": true, "agents": true}, "setupDone": true})
	e.cookie = nil
	mom := memberByID(e.app, f.momID)
	run := func(m *Member, name, args string) map[string]any {
		out, _ := e.app.runCall(m, name, args)
		got, _ := out.(map[string]any)
		return got
	}
	made := run(mom, "add_event", `{"title":"Dentist (Kid)","start":"2026-12-10","who":["Kid"]}`)
	id, _ := made["id"].(string)
	if id == "" || made["allDay"] != true {
		t.Fatalf("add: %v", made)
	}
	got := run(mom, "edit_event", `{"find":"dentist","start":"15:00","end":"16:00","where":"Smile Clinic"}`)
	if got["start"] != "2026-12-10T15:00" || got["end"] != "2026-12-10T16:00" || got["where"] != "Smile Clinic" || got["allDay"] == true {
		t.Fatalf("edit: %v", got)
	}
	if got["title"] != "Dentist (Kid)" || len(asSlice(got["who"])) != 1 {
		t.Fatalf("kept fields lost: %v", got)
	}
	// Moving the start keeps its length.
	got = run(mom, "edit_event", `{"event_id":"`+id+`","start":"2026-12-11T09:30"}`)
	if got["start"] != "2026-12-11T09:30" || got["end"] != "2026-12-11T10:30" {
		t.Fatalf("move: %v", got)
	}
	// Back to all day: no time left on its end.
	got = run(mom, "edit_event", `{"event_id":"`+id+`","start":"2026-12-11"}`)
	if got["allDay"] != true || got["end"] != nil && got["end"] != "" {
		t.Fatalf("all day: %v", got)
	}
	// Two that fit: it asks.
	run(mom, "add_event", `{"title":"Dentist (Mom)","start":"2026-12-12"}`)
	if got := run(mom, "edit_event", `{"find":"dentist","start":"10:00"}`); got["ask"] == nil || !strings.Contains(fmt.Sprint(got["matches"]), "Dentist (Mom)") || !strings.Contains(fmt.Sprint(got["matches"]), "Dentist (Kid)") {
		t.Fatalf("ambiguous: %v", got)
	}
	if got := run(mom, "edit_event", `{"find":"dentist","on":"2026-12-12","where":"Town"}`); got["where"] != "Town" {
		t.Fatalf("by day: %v", got)
	}
	// The younger child only looks at the calendar.
	kid := memberByID(e.app, f.kidID)
	if got := run(kid, "edit_event", `{"event_id":"`+id+`","title":"Mine now"}`); got["error"] == nil {
		t.Fatalf("a child changed it: %v", got)
	}
	// Deleting follows the creator rule: Dad didn't add Mom's event.
	dad := memberByID(e.app, f.dadID)
	if got := run(dad, "delete_event", `{"event_id":"`+id+`"}`); got["error"] == nil {
		t.Fatalf("dad deleted mom's event: %v", got)
	}
	if got := run(mom, "delete_event", `{"event_id":"`+id+`"}`); got["error"] != nil {
		t.Fatalf("mom delete: %v", got)
	}
}

// Steward changes items, chores and routines through the same rules as the apps.
func TestStewardEditTasks(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "tasks": true, "agents": true}, "setupDone": true})
	e.cookie = nil
	mom, kid := memberByID(e.app, f.momID), memberByID(e.app, f.kidID)
	run := func(m *Member, name, args string) map[string]any {
		out, _ := e.app.runCall(m, name, args)
		got, _ := out.(map[string]any)
		return got
	}
	l := run(mom, "add_to_list", `{"text":"Call the plumber"}`)
	saved := l["saved"].(map[string]any)
	lid, item := saved["listId"].(string), saved["itemId"].(string)
	got := run(mom, "edit_list_item", `{"list_id":"`+lid+`","item_id":"`+item+`","text":"Call the plumber about the sink","due":"2026-12-09"}`)
	var it map[string]any
	for _, x := range asSlice(got["items"]) {
		if x.(map[string]any)["id"] != nil && strings.HasPrefix(x.(map[string]any)["text"].(string), "Call the plumber") {
			it = x.(map[string]any)
		}
	}
	if it == nil || it["text"] != "Call the plumber about the sink" || it["due"] != "2026-12-09" {
		t.Fatalf("edit item: %v", got)
	}
	ch := run(mom, "add_chore", `{"title":"Feed the fish","who":["Kid"],"every":"day"}`)
	cid := ch["id"].(string)
	if got := run(mom, "update_chore", `{"chore_id":"`+cid+`","every":"weekdays","when":"17:00"}`); got["every"] != "weekdays" || got["title"] != "Feed the fish" {
		t.Fatalf("update chore: %v", got)
	}
	if got := run(kid, "update_chore", `{"chore_id":"`+cid+`","every":"month"}`); got["error"] == nil {
		t.Fatalf("a child changed a chore: %v", got)
	}
	r := run(mom, "add_routine", `{"title":"Bedtime","items":["Bath","Teeth"],"who":["Kid"],"allDay":true,"days":["mon"]}`)
	rid := r["id"].(string)
	got = run(mom, "update_routine", `{"routine_id":"`+rid+`","items":["Bath","Teeth","Story"],"endWhenDone":true}`)
	if len(asSlice(got["items"])) != 3 || got["endDone"] != true || got["allDay"] != true {
		t.Fatalf("update routine: %v", got)
	}
	// An item's id follows its words: the edited one has a new id.
	if got := run(mom, "remove_list_item", `{"list_id":"`+lid+`","item_id":"`+it["id"].(string)+`"}`); got["error"] != nil {
		t.Fatalf("remove: %v", got)
	}
	for _, sk := range assistantSkills {
		if sk.Name == "calendar" && !strings.Contains(strings.Join(sk.Actions, ","), "edit_event") {
			t.Fatalf("calendar skill lacks edit_event")
		}
	}
}

func memberByID(s *Server, id string) *Member {
	for _, m := range s.store.Members() {
		if m.ID == id {
			return &m
		}
	}
	return nil
}
