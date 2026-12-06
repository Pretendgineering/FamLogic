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

// Routine ends survive a restart: what was on is kept on disk, so a routine that went off while
// the server was down is still noticed (once) when it's back. Two noticing the same end at once
// keep it once, and the feed hears of it once. The history keeps more than today and yesterday,
// and shows each person only what they may see.
func TestRoutineEndsRestartAndHistory(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "tasks": true}, "setupDone": true})
	e.cookie = nil
	_, r := e.status("POST", "/api/routines", f.mom, map[string]any{"title": "After school", "who": []string{f.kidID}, "allDay": true,
		"startArrive": []string{"Home"}, "items": []string{"Snack", "Homework"}})
	id := r["id"].(string)
	s := e.app
	s.routinePlace(f.kidID, "Home", false)
	now := time.Now()
	on := s.noticeRoutineEnds(map[string]map[string]time.Time{}, now)
	if _, ok := on[f.kidID][id]; !ok {
		t.Fatalf("not on after arriving: %v", on)
	}
	s.store.SetRoutinesOn(on)

	// The server stops. While it's down the day turns over (the arrival is from yesterday).
	s.store.mu.Lock()
	for i := range s.store.d.RoutineStarts {
		s.store.d.RoutineStarts[i].At -= int64(26 * time.Hour / time.Millisecond)
	}
	_ = s.store.saveLocked()
	s.store.mu.Unlock()
	back, err := OpenStore(e.dataFile())
	if err != nil {
		t.Fatal(err)
	}
	prev := back.RoutinesOn()
	if _, ok := prev[f.kidID][id]; !ok {
		t.Fatalf("what was on wasn't kept: %v", prev)
	}
	s.store.mu.Lock()
	s.store.d.RoutineStarts = nil // as the day's turning over lets yesterday's go
	s.store.mu.Unlock()
	count := func() int {
		n := 0
		s.store.mu.RLock()
		for _, x := range s.store.d.RoutineEnds {
			if x.RoutineID == id && x.Who == f.kidID {
				n++
			}
		}
		s.store.mu.RUnlock()
		return n
	}
	// The first look after the restart notices it ended; two at once (the ticker and a fence)
	// keep it once.
	done := make(chan bool)
	for range 2 {
		go func() { s.noticeRoutineEnds(prev, now.Add(time.Minute)); done <- true }()
	}
	<-done
	<-done
	if n := count(); n != 1 {
		t.Fatalf("%d ends kept, want 1", n)
	}
	feedEnds := func(tok string) int {
		_, out := e.status("GET", "/api/feed", tok, nil)
		n := 0
		for _, x := range out["items"].([]any) {
			if x.(map[string]any)["type"] == EventRoutineEnd {
				n++
			}
		}
		return n
	}
	if n := feedEnds(f.mom); n != 1 {
		t.Fatalf("feed told %d times", n)
	}
	// Looking again changes nothing.
	s.noticeRoutineEnds(prev, now.Add(2*time.Minute))
	if count() != 1 || feedEnds(f.mom) != 1 {
		t.Fatal("noticed twice")
	}

	// Older ends stay in the history (a week ago here); past 60 days they go.
	s.store.mu.Lock()
	s.store.d.RoutineEnds = append([]RoutineEnd{
		{RoutineID: id, Who: f.kidID, At: now.AddDate(0, 0, -90).UnixMilli(), Why: "its time ended"},
		{RoutineID: id, Who: f.kidID, At: now.AddDate(0, 0, -7).UnixMilli(), Why: "its time ended", Left: 2},
	}, s.store.d.RoutineEnds...)
	s.store.mu.Unlock()
	_, r2 := e.status("POST", "/api/routines", f.mom, map[string]any{"title": "Tidy", "who": []string{f.teenID}, "allDay": true, "endDone": true, "items": []string{"Bed"}})
	step := r2["items"].([]any)[0].(map[string]any)["id"].(string)
	e.status("POST", "/api/routines/"+r2["id"].(string)+"/items/"+step, f.teen, map[string]any{"done": true})
	s.store.mu.RLock()
	for _, x := range s.store.d.RoutineEnds {
		if time.UnixMilli(x.At).Before(now.AddDate(0, 0, -61)) {
			t.Errorf("a 90-day-old end was kept")
		}
	}
	s.store.mu.RUnlock()
	hist := func(tok, q string) []any {
		st, out := e.status("GET", "/api/routines/ends"+q, tok, nil)
		if st != 200 {
			t.Fatalf("ends: %d %v", st, out)
		}
		return out["ends"].([]any)
	}
	if h := hist(f.mom, "?days=30"); len(h) != 3 { // the kid's two and the teen's one
		t.Fatalf("mom's history: %v", h)
	}
	if h := hist(f.mom, "?days=3"); len(h) != 2 {
		t.Fatalf("mom's last 3 days: %v", h)
	}
	for _, x := range hist(f.teen, "?days=30") {
		if x.(map[string]any)["who"] != f.teenID {
			t.Fatalf("the teen sees someone else's end: %v", x)
		}
	}
}
