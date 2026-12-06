package main

import (
	"strings"
	"testing"
	"time"
)

// A routine that starts on arriving somewhere and ends on leaving, or once it's all done. Its
// end is kept with why; the feed tells the grown-ups (not other children); the steps that
// weren't done are marked as missed next time round.
func TestRoutineConditions(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "tasks": true}, "setupDone": true})
	e.cookie = nil
	st, r := e.status("POST", "/api/routines", f.mom, map[string]any{"title": "After school", "who": []string{f.kidID}, "allDay": true,
		"startArrive": []string{"Home"}, "endLeave": []string{"Home"}, "items": []string{"Snack", "Homework"}})
	if st != 200 {
		t.Fatalf("make: %d %v", st, r)
	}
	id := r["id"].(string)
	if sa := asSlice(r["startArrive"]); len(sa) != 1 || sa[0] != "Home" || len(asSlice(r["endLeave"])) != 1 {
		t.Fatalf("conditions not kept: %v", r)
	}
	on := func() (bool, map[string]any) {
		_, out := e.status("GET", "/api/routines", f.mom, nil)
		var l map[string]any
		for _, x := range out["routines"].([]any) {
			if x.(map[string]any)["id"] == id {
				l = x.(map[string]any)
			}
		}
		act, _ := out["active"].(map[string]any)
		for _, a := range asSlice(act[f.kidID]) {
			if a == id {
				return true, l
			}
		}
		return false, l
	}
	if yes, _ := on(); yes {
		t.Fatalf("on before arriving")
	}
	e.app.routinePlace(f.kidID, "home", false)
	if yes, _ := on(); !yes {
		t.Fatalf("not on after arriving")
	}
	step := r["items"].([]any)[0].(map[string]any)["id"].(string)
	if st, _ := e.status("POST", "/api/routines/"+id+"/items/"+step, f.kid, map[string]any{"done": true}); st != 200 {
		t.Fatalf("tick: %d", st)
	}
	e.app.routinePlace(f.kidID, "Home", true)
	yes, l := on()
	if yes {
		t.Fatalf("still on after leaving")
	}
	if w, _ := l["ended"].(map[string]any)[f.kidID].(string); !strings.Contains(w, "left Home") || !strings.Contains(w, "1 step not done") {
		t.Fatalf("why it ended: %v", l["ended"])
	}
	// Arriving again the same day doesn't start it again.
	e.app.routinePlace(f.kidID, "Home", false)
	if yes, _ := on(); yes {
		t.Fatalf("came back on after it ended")
	}
	feed := func(tok string) bool {
		_, out := e.status("GET", "/api/feed", tok, nil)
		for _, x := range out["items"].([]any) {
			if x.(map[string]any)["type"] == EventRoutineEnd {
				return true
			}
		}
		return false
	}
	if !feed(f.mom) || feed(f.teen) {
		t.Fatalf("feed: mom %v teen %v", feed(f.mom), feed(f.teen))
	}

	// Ends once done.
	_, r2 := e.status("POST", "/api/routines", f.mom, map[string]any{"title": "Tidy", "who": []string{f.teenID}, "allDay": true, "endDone": true, "items": []string{"Bed"}})
	id2 := r2["id"].(string)
	step2 := r2["items"].([]any)[0].(map[string]any)["id"].(string)
	isOn := func() bool {
		_, out := e.status("GET", "/api/routines", f.teen, nil)
		for _, a := range asSlice(out["active"].(map[string]any)[f.teenID]) {
			if a == id2 {
				return true
			}
		}
		return false
	}
	if !isOn() {
		t.Fatalf("all-day routine not on")
	}
	e.status("POST", "/api/routines/"+id2+"/items/"+step2, f.teen, map[string]any{"done": true})
	if isOn() {
		t.Fatalf("still on once all done")
	}
	if !e.app.routineEndedNow(id2, f.teenID) {
		t.Fatalf("no end kept")
	}
	// Changing the conditions; clearing them.
	if st, out := e.status("PUT", "/api/routines/"+id, f.mom, map[string]any{"startArrive": []string{}, "endDone": true}); st != 200 || out["startArrive"] != nil || out["endDone"] != true {
		t.Fatalf("update: %d %v", st, out)
	}
}

func (s *Server) routineEndedNow(id, who string) bool {
	_, ok := s.routineEnded(id, who, time.Now().Add(-time.Hour))
	return ok
}

// What wasn't done is marked as missed when a routine comes round again; on one for several
// people, whose.
func TestClearTicksMarksMissed(t *testing.T) {
	body := "# Bed\n\n- [x] Bath ✅ 2026-12-01\n- [ ] Teeth %%missed%%\n- [ ] Story\n"
	got := clearTicks(body, []string{"a"}, true)
	if !strings.Contains(got, "- [ ] Bath\n") || !strings.Contains(got, "- [ ] Teeth %%missed%%") || !strings.Contains(got, "- [ ] Story %%missed%%") {
		t.Fatalf("one person:\n%s", got)
	}
	if got := clearTicks(body, []string{"a"}, false); strings.Contains(got, "missed") {
		t.Fatalf("first time round:\n%s", got)
	}
	shared := "- [ ] Teeth %%done:a%%\n- [x] Bath ✅ 2026-12-01 %%done:a,b%%\n"
	got = clearTicks(shared, []string{"a", "b"}, true)
	if !strings.Contains(got, "- [ ] Teeth %%missed:b%%") || !strings.Contains(got, "- [ ] Bath\n") {
		t.Fatalf("shared:\n%s", got)
	}
	// The item's id doesn't change with the mark.
	if itemID("Teeth %%missed:b%%", map[string]int{}) != itemID("Teeth", map[string]int{}) {
		t.Fatalf("the mark changes the id")
	}
}
