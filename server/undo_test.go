package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type undoFamily struct{ *snoozeFamily }

func newUndoFamily(t *testing.T) *undoFamily {
	f := &undoFamily{newSnoozeFamily(t)}
	f.modules(map[string]bool{"todos": true, "chores": true, "calendar": true, "routines": true})
	return f
}

// does sends a request and returns the answer with what it says can be undone.
func (f *undoFamily) does(method, path, token string, body any) (out map[string]any, undo, what string) {
	f.t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, f.e.srv.URL+path, bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := f.e.srv.Client().Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		f.t.Fatalf("%s %s: %d", method, path, res.StatusCode)
	}
	_ = json.NewDecoder(res.Body).Decode(&out)
	what, _ = url.PathUnescape(res.Header.Get("X-Undo-Said"))
	return out, res.Header.Get("X-Undo"), what
}

func (f *undoFamily) undo(token, undo string) int {
	st, _ := f.e.status("POST", "/api/undo/"+undo, token, nil)
	return st
}

// notes is every note in the vault, and everyone's points.
func (f *undoFamily) notes() map[string]string {
	out := map[string]string{}
	_ = filepath.WalkDir(filepath.Join(filepath.Dir(f.e.dataFile()), "vault"), func(p string, d os.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(p, ".md") {
			b, _ := os.ReadFile(p)
			out[filepath.Base(p)] = string(b)
		}
		return nil
	})
	for _, m := range f.e.app.store.Members() {
		out["points of "+m.Name] = itoa(int64(m.Stars))
	}
	return out
}

func (f *undoFamily) same(what string, a, b map[string]string) {
	f.t.Helper()
	for k := range a {
		if b[k] != a[k] {
			f.t.Errorf("%s: %s was\n%s\nnow\n%s", what, k, a[k], b[k])
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			f.t.Errorf("%s: %s is new", what, k)
		}
	}
}

// Each kind of thing that can be undone goes back exactly: the notes and the points.
func TestUndoPutsEverythingBack(t *testing.T) {
	f := newUndoFamily(t)
	_ = f.e.app.store.SetStars(f.teenID, 10)
	once := f.ok("POST", "/api/chores", f.mom, map[string]any{"title": "Wash the car", "who": []string{f.teenID}, "stars": 3})["id"].(string)
	daily := f.ok("POST", "/api/chores", f.mom, map[string]any{"title": "Feed the fish", "who": []string{f.teenID}, "every": "day", "stars": 2})["id"].(string)
	list := f.ok("POST", "/api/lists", f.mom, map[string]any{"title": "Shopping", "kind": "list"})["id"].(string)
	item := "/api/lists/" + list + "/items"
	ids := map[string]string{}
	add := func(text string, more map[string]any) {
		more["text"] = text
		for _, it := range f.ok("POST", item, f.mom, more)["items"].([]any) {
			ids[it.(map[string]any)["text"].(string)] = it.(map[string]any)["id"].(string)
		}
	}
	add("Milk", map[string]any{"due": "2031-02-03", "points": 4})
	add("Bread", map[string]any{})
	add("Eggs", map[string]any{"fence": "Main Street"})
	f.ok("PUT", "/api/lists/"+list+"/points", f.mom, map[string]any{"points": 5})
	each := f.ok("POST", "/api/lists", f.mom, map[string]any{"title": "Pack your bag", "kind": "list", "who": []string{f.teenID, f.kidID}})["id"].(string)
	sock := f.ok("POST", "/api/lists/"+each+"/items", f.mom, map[string]any{"text": "Socks"})["items"].([]any)[0].(map[string]any)["id"].(string)
	f.ok("PUT", "/api/lists/"+each+"/each", f.mom, map[string]any{"each": true})
	ev := f.ok("POST", "/api/events", f.mom, map[string]any{"title": "Swimming", "start": "2031-03-04T16:00", "rrule": "FREQ=WEEKLY"})["id"].(string)
	at, _ := time.ParseInLocation("2006-01-02T15:04", "2031-03-11T16:00", time.Local)

	for _, c := range []struct {
		what, method, path, token string
		body                      any
		said                      string
	}{
		{"tick a chore", "POST", "/api/chores/" + once + "/done", f.teen, nil, "Ticked off “Wash the car”  +3 ★"},
		{"tick a repeating chore", "POST", "/api/chores/" + daily + "/done", f.mom, map[string]any{"by": f.teenID}, "Ticked off “Feed the fish”  +2 ★"},
		{"change a chore", "PATCH", "/api/chores/" + daily, f.mom, map[string]any{"title": "Feed the cat", "stars": 9, "notes": "Half a cup"}, "Changed “Feed the cat”"},
		{"remove a chore", "DELETE", "/api/chores/" + once, f.mom, nil, "Removed “Wash the car”"},
		{"tick an item", "POST", item + "/" + ids["Milk"], f.teen, map[string]any{"done": true}, "Ticked off “Milk”  +4 ★"},
		{"tick for yourself", "POST", "/api/lists/" + each + "/items/" + sock, f.teen, map[string]any{"done": true}, "Ticked off “Socks”"},
		{"change an item", "PATCH", item + "/" + ids["Milk"], f.mom, map[string]any{"text": "Oat milk", "due": ""}, "Changed “Milk”"},
		{"remove an item", "DELETE", item + "/" + ids["Bread"], f.mom, nil, "Removed “Bread”"},
		{"remove a list", "DELETE", "/api/lists/" + list, f.mom, nil, "Removed “Shopping”"},
		{"change an event", "PATCH", "/api/events/" + ev, f.mom, map[string]any{"title": "Diving"}, "Changed “Diving”"},
		{"remove an event", "DELETE", "/api/events/" + ev, f.mom, nil, "Removed “Swimming”"},
		{"remove one showing", "POST", "/api/events/" + ev + "/delete?scope=one&at=" + itoa(at.UnixMilli()), f.mom, nil, "Removed “Swimming”"},
		{"remove the rest", "POST", "/api/events/" + ev + "/delete?scope=after&at=" + itoa(at.UnixMilli()), f.mom, nil, "Removed “Swimming”"},
	} {
		was := f.notes()
		_, undo, what := f.does(c.method, c.path, c.token, c.body)
		if undo == "" || what != c.said {
			t.Errorf("%s: offered %q, %q", c.what, undo, what)
			continue
		}
		if now := f.notes(); mapsSame(was, now) {
			t.Errorf("%s changed nothing", c.what)
		}
		if st := f.undo(c.token, undo); st != 200 {
			t.Errorf("%s: undo: %d", c.what, st)
		}
		got := f.notes()
		if c.what == "remove a chore" || c.what == "remove a list" || c.what == "tick an item" || c.what == "tick for yourself" {
			// "archived: false", or the order of a line's hidden marks: the same to the family.
			for k := range got {
				got[k], was[k] = strings.ReplaceAll(got[k], "archived: false\n", ""), strings.ReplaceAll(was[k], "archived: false\n", "")
				got[k], was[k] = strings.ReplaceAll(got[k], "points_to: \n", ""), strings.ReplaceAll(was[k], "points_to: \n", "")
			}
		}
		f.same(c.what, was, got)
		if st := f.undo(c.token, undo); st != 404 {
			t.Errorf("%s: undone twice: %d", c.what, st)
		}
	}

	// Ticking everything off pays the list's bonus too, and clearing takes them all away.
	for _, n := range []string{"Bread", "Eggs"} {
		f.ok("POST", item+"/"+ids[n], f.teen, map[string]any{"done": true})
	}
	was := f.notes()
	_, undo, _ := f.does("POST", item+"/"+ids["Milk"], f.teen, map[string]any{"done": true})
	if s := f.notes()["points of Teen"]; s != "19" {
		t.Errorf("ticked them all: %s points", s)
	}
	f.undo(f.teen, undo)
	if got := f.notes(); got["points of Teen"] != was["points of Teen"] {
		t.Errorf("undone: %s points", got["points of Teen"])
	}
	was = f.notes()
	_, undo, what := f.does("POST", "/api/lists/"+list+"/clear", f.mom, nil)
	if what != "Cleared the ticked items" || strings.Contains(f.notes()["Shopping.md"], "Eggs") {
		t.Errorf("clear: %q", what)
	}
	f.undo(f.mom, undo)
	f.same("clear", was, f.notes())
}

func mapsSame(a, b map[string]string) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// A tick that settled a trade: the points, the trade and whose chore it is all go back, and the
// feed and the parents' alerts forget it.
func TestUndoATickThatSettledATrade(t *testing.T) {
	f := newUndoFamily(t)
	_ = f.e.app.store.SetStars(f.kidID, 10)
	id := f.ok("POST", "/api/chores", f.mom, map[string]any{"title": "Dishes", "who": []string{f.teenID}, "every": "day", "stars": 2})["id"].(string)
	s := f.e.app.store
	s.mu.Lock()
	s.d.Barters = append(s.d.Barters, &Barter{ID: "trade1", ChoreID: id, ChoreTitle: "Dishes", From: f.kidID, To: f.teenID, Points: 4, Status: "accepted"})
	s.mu.Unlock()
	was := f.notes()
	feed := func() (n int) {
		for _, e := range s.Timeline(f.momID, 0, time.Now().Add(time.Hour).UnixMilli()) {
			if e.Type == EventChoreDone {
				n++
			}
		}
		for _, e := range s.d.Events {
			if e.Type == EventChore && e.Kind == "done" {
				n++
			}
		}
		return n
	}
	_, undo, _ := f.does("POST", "/api/chores/"+id+"/done", f.teen, nil)
	if f.notes()["points of Kid"] != "6" || feed() != 3 { // the feed, Mom and Dad
		t.Fatalf("not settled: %v, %d", f.notes(), feed())
	}
	if st := f.undo(f.teen, undo); st != 200 {
		t.Fatal(st)
	}
	f.same("trade", was, f.notes())
	if b := s.Barters()[0]; b.Status != "accepted" || b.Settled != 0 || feed() != 0 {
		t.Errorf("%+v, %d left on the feed", b, feed())
	}
}

// Only whoever did it, only for a while, and only while it's still as they left it.
func TestUndoIsYoursAndSoon(t *testing.T) {
	f := newUndoFamily(t)
	id := f.ok("POST", "/api/chores", f.mom, map[string]any{"title": "Dishes", "who": []string{f.teenID}})["id"].(string)
	_, undo, _ := f.does("POST", "/api/chores/"+id+"/done", f.teen, nil)
	for who, token := range map[string]string{"Mom": f.mom, "Kid": f.kid} {
		if st := f.undo(token, undo); st != 404 {
			t.Errorf("%s undid Teen's tick: %d", who, st)
		}
	}
	if st := f.undo("", undo); st != 401 {
		t.Errorf("signed out: %d", st)
	}
	// Too late.
	b := &f.e.app.undos
	old := b.steps[undo]
	old.at = old.at.Add(-undoFor - time.Second)
	b.steps[undo] = old
	if st := f.undo(f.teen, undo); st != 404 {
		t.Errorf("too late: %d", st)
	}
	// Changed since, by someone else.
	_, undo, _ = f.does("PATCH", "/api/chores/"+id, f.mom, map[string]any{"title": "Dry the dishes"})
	f.ok("PATCH", "/api/chores/"+id, f.dad, map[string]any{"notes": "The pans too"})
	was := f.notes()
	if st := f.undo(f.mom, undo); st != 409 {
		t.Errorf("changed since: %d", st)
	}
	f.same("changed since", was, f.notes())
	// Chores switched off.
	_, undo, _ = f.does("PATCH", "/api/chores/"+id, f.mom, map[string]any{"title": "Dishes"})
	f.modules(map[string]bool{"chores": false})
	if st := f.undo(f.mom, undo); st != 403 {
		t.Errorf("Chores off: %d", st)
	}
	f.modules(map[string]bool{"chores": true})
	// Nothing changed, nothing to undo. Nor for a routine's steps.
	if _, undo, _ = f.does("PATCH", "/api/chores/"+id, f.mom, map[string]any{"title": "Dishes"}); undo != "" {
		t.Error("offered to undo nothing")
	}
}

func TestLinesBack(t *testing.T) {
	for _, c := range []struct{ what, before, after, now, want string }{
		{"as it was left", "a b c", "a c", "a c", "a b c"},
		{"one added since", "a b c", "a c", "a c d", "a b c d"},
		{"its neighbour went too", "a b c", "a c", "c", "b c"},
		{"several", "a b c d", "b", "b x", "a b c d x"},
		{"the first", "a b", "b", "b c", "a b c"},
		{"changed, and another since", "a b c", "a B c", "x a B", "x a b"},
		{"changed again", "a b c", "a B c", "a BB c", ""},
	} {
		got, err := linesBack(strings.Fields(c.before), strings.Fields(c.after), strings.Fields(c.now))
		if strings.Join(got, " ") != c.want || (err != nil) != (c.want == "") {
			t.Errorf("%s: %v %v, want %s", c.what, got, err, c.want)
		}
	}
}
