package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func stewardTool(name string) func(s *Server, me *Member, a map[string]any) any {
	for _, t := range assistantTools {
		if t.name == name {
			return t.run
		}
	}
	return nil
}

func remindFamily(t *testing.T) (*chatFamily, *Member, *Member) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "todos": true, "agents": true}, "setupDone": true})
	_, adm := e.do("GET", "/api/admin/members", "", nil)
	family := adm["circles"].([]any)[0].(map[string]any)["id"].(string)
	e.cookie = nil
	for _, n := range []string{"Main Street Co-op", "School", "Swim school", "Swim club"} {
		e.status("POST", "/api/places", f.mom, map[string]any{"circleId": family, "name": n, "lat": homeLat, "lon": homeLon, "radius": 80})
	}
	mom, _ := e.app.store.MemberByID(f.momID)
	teen, _ := e.app.store.MemberByID(f.teenID)
	return f, mom, teen
}

func asJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

// Steward saves fence reminders to To-Do, says where, says what it matched, and asks when unsure.
func TestStewardReminderGoesToToDo(t *testing.T) {
	f, mom, teen := remindFamily(t)
	s := f.e.app
	remind := stewardTool("add_reminder")

	got := asJSON(remind(s, mom, map[string]any{"place": "the coop", "text": "Get milk"}))
	if !strings.Contains(got, `"for":"Mom"`) || !strings.Contains(got, `"list":"Mom"`) || !strings.Contains(got, `"goesOff":"on arriving at Main Street Co-op"`) ||
		!strings.Contains(got, `the Main Street Co-op fence`) {
		t.Fatalf("for Mom: %s", got)
	}
	// It's really there, as Mom's, with the fence.
	l, _ := s.personalList(mom)
	if len(l.Items) != 1 || l.Items[0].Fence != "Main Street Co-op" || l.Items[0].By != mom.ID {
		t.Fatalf("Mom's list: %+v", l.Items)
	}
	// Someone else's To-Do, or everyone's, is an admin's to change: Mom isn't one yet.
	got = asJSON(remind(s, mom, map[string]any{"place": "school", "text": "x", "who": []any{"Teen"}}))
	if !strings.Contains(got, "only an admin") {
		t.Fatalf("non-admin for Teen: %s", got)
	}
	if got = asJSON(remind(s, mom, map[string]any{"place": "school", "text": "x", "who": []any{"everyone"}})); !strings.Contains(got, "only an admin") {
		t.Fatalf("non-admin for everyone: %s", got)
	}
	if err := s.store.SetAccess(mom.ID, AccessAdmin, true); err != nil {
		t.Fatal(err)
	}
	mom, _ = s.store.MemberByID(mom.ID)
	// An admin too needs Admin Mode for it (her Steward goes by whether she's in it).
	if got = asJSON(remind(s, mom, map[string]any{"place": "school", "text": "x", "who": []any{"Teen"}})); !strings.Contains(got, "need Admin Mode") {
		t.Fatalf("admin, mode off, for Teen: %s", got)
	}
	mom.adminMode = true
	// For the teen, by a near name, on leaving (the teen's own list, which Mom's usual view
	// doesn't show).
	got = asJSON(remind(s, mom, map[string]any{"place": "school", "text": "Bring the PE kit home", "when": "leave", "who": []any{"teeen"}}))
	if !strings.Contains(got, `"for":"Teen"`) || !strings.Contains(got, `on leaving School`) || !strings.Contains(got, `\"teeen\" is Teen`) {
		t.Fatalf("for Teen: %s", got)
	}
	// Everyone: the family's shared to-dos.
	got = asJSON(remind(s, mom, map[string]any{"place": "School", "text": "Sign the form", "who": []any{"everyone"}}))
	if !strings.Contains(got, `"for":"everyone","goesOff":"on arriving at School","item":"Sign the form","list":"Family"`) {
		t.Fatalf("everyone: %s", got)
	}
	// Not sure which fence: asks, saves nothing.
	got = asJSON(remind(s, mom, map[string]any{"place": "swim", "text": "Towel"}))
	if !strings.Contains(got, `"ask":"Which place: Swim club or Swim school?"`) || strings.Contains(got, `"saved":`) {
		t.Fatalf("swim: %s", got)
	}
	// Somebody who isn't in the family: says so, with who is.
	got = asJSON(remind(s, mom, map[string]any{"place": "School", "text": "x", "who": []any{"Bob"}}))
	if !strings.Contains(got, "nobody in the family is called Bob") {
		t.Fatalf("Bob: %s", got)
	}
	// A child can't set one for someone else; for themselves, yes.
	if got = asJSON(remind(s, teen, map[string]any{"place": "School", "text": "x", "who": []any{"Mom"}})); !strings.Contains(got, "only an admin") {
		t.Fatalf("teen for Mom: %s", got)
	}
	if got = asJSON(remind(s, teen, map[string]any{"place": "School", "text": "Locker key"})); !strings.Contains(got, `"for":"Teen"`) {
		t.Fatalf("teen for themselves: %s", got)
	}
	for _, l := range s.lists.all(s.store.Members()) {
		for _, it := range l.Items {
			if it.Text == "Towel" || it.Text == "x" {
				t.Fatalf("saved anyway: %s on %s", it.Text, l.Title)
			}
		}
	}
	// The old kind isn't made any more.
	if n := len(s.store.RemindersFor(mom.ID)); n != 0 {
		t.Fatalf("old reminders: %d", n)
	}
}

// add_to_list: the fence and person by near names, and it says which list it went on.
func TestStewardAddToListConfirms(t *testing.T) {
	f, mom, _ := remindFamily(t)
	s := f.e.app
	l, _ := s.personalList(mom)
	got := asJSON(stewardTool("add_to_list")(s, mom, map[string]any{"list_id": l.ID, "text": "Stamps", "who": "mum", "fence": "coop", "when": "leave"}))
	if !strings.Contains(got, `"list":"Mom"`) || !strings.Contains(got, `"goesOff":"on leaving Main Street Co-op"`) || !strings.Contains(got, `\"mum\" is Mom`) {
		t.Fatalf("add: %s", got)
	}
	got = asJSON(stewardTool("add_to_list")(s, mom, map[string]any{"list_id": "nope", "text": "Stamps"}))
	if !strings.Contains(got, "no such list") {
		t.Fatalf("a list that isn't there: %s", got)
	}
}

// Undo takes back a reminder Steward just saved, list and all.
func TestStewardReminderUndo(t *testing.T) {
	f, _, _ := remindFamily(t)
	e := f.e
	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		json.NewDecoder(r.Body).Decode(&req)
		msgs := req["messages"].([]any)
		if msgs[len(msgs)-1].(map[string]any)["role"] == "tool" {
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"Saved on your To-Do list."}}]}`)
			return
		}
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"","tool_calls":[`+
			`{"id":"1","type":"function","function":{"name":"add_reminder","arguments":"{\"place\":\"coop\",\"text\":\"Get milk\"}"}}]}}]}`)
	}))
	defer llm.Close()
	e.cookie = f.owner
	e.status("PUT", "/api/admin/steward", "", map[string]any{"enabled": true, "url": llm.URL, "model": "test", "key": "k"})
	e.cookie = nil
	st, res := e.status("POST", "/api/steward", f.mom, map[string]any{"text": "remind me to get milk at the coop"})
	if st != 200 || res["canUndo"] != true {
		t.Fatalf("say: %d %v", st, res)
	}
	dir := filepath.Join(filepath.Dir(e.dataFile()), "vault", "To-dos")
	if b, _ := os.ReadFile(filepath.Join(dir, "Mom.md")); !strings.Contains(string(b), "Get milk 📍 Main_Street_Co-op") {
		t.Fatalf("not saved: %s", b)
	}
	if st, res = e.status("POST", "/api/steward/undo", f.mom, nil); st != 200 {
		t.Fatalf("undo: %d %v", st, res)
	}
	if _, err := os.Stat(filepath.Join(dir, "Mom.md")); err == nil {
		t.Fatal("the reminder (and the list made for it) should be gone")
	}
}
