package main

import (
	"testing"
	"time"
)

// A repeating chore with a cutoff is missed (not done) once the cutoff passes, catching up days
// that went by; done late, the missed day turns done without skipping the next; one that ends
// on leaving a place is missed when someone it's for leaves; a one-off can't have an end.
func TestChoreEnds(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "chores": true}, "setupDone": true})
	_, adm := e.do("GET", "/api/admin/members", "", nil)
	family := adm["circles"].([]any)[0].(map[string]any)["id"].(string)
	e.cookie = nil
	e.status("POST", "/api/places", f.mom, map[string]any{"circleId": family, "name": "School", "lat": homeLat, "lon": homeLon, "radius": 100})

	day := familyDay(time.Now())
	ymd := func(d int) string { return day.AddDate(0, 0, d).Format("2006-01-02") }
	if st, _ := e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Once", "ends": "20:00"}); st != 400 {
		t.Fatalf("a one-off with an end: %d", st)
	}
	if st, _ := e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Bad", "every": "day", "ends": "8pm"}); st != 400 {
		t.Fatalf("a bad cutoff: %d", st)
	}
	if st, _ := e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Bad", "every": "day", "endLeave": []string{"Nowhere"}}); st != 400 {
		t.Fatalf("an unknown place: %d", st)
	}
	st, c := e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Feed the fish", "every": "day", "due": ymd(-2), "ends": "20:00", "who": []string{f.teenID}})
	if st != 200 || c["ends"] != "20:00" {
		t.Fatalf("create: %d %v", st, c)
	}
	id := c["id"].(string)
	get := func() Chore {
		ch, ok := e.app.choreByID(id)
		if !ok {
			t.Fatal("gone")
		}
		return ch
	}
	// Morning: the two days before are missed, today is still to do.
	e.app.choreEndsAt(day.Add(9 * time.Hour))
	ch := get()
	if ch.Due != ymd(0) || len(ch.Missed) != 2 || ch.Missed[0].Date != ymd(-1) || ch.Missed[0].Why != "20:00" || len(ch.Done) != 0 {
		t.Fatalf("morning: %+v", ch)
	}
	e.app.choreEndsAt(day.Add(9 * time.Hour)) // again: nothing more
	if got := get(); len(got.Missed) != 2 {
		t.Fatalf("missed twice: %+v", got)
	}
	// After the cutoff: today too, and it's due tomorrow.
	e.app.choreEndsAt(day.Add(20*time.Hour + time.Minute))
	ch = get()
	if ch.Due != ymd(1) || len(ch.Missed) != 3 || ch.Missed[0].Date != ymd(0) {
		t.Fatalf("evening: %+v", ch)
	}
	// Done late after all: today turns done, tomorrow stays next.
	if st, _ := e.status("POST", "/api/chores/"+id+"/done", f.teen, map[string]any{"date": ymd(0)}); st != 200 {
		t.Fatalf("done late: %d", st)
	}
	ch = get()
	if ch.Due != ymd(1) || len(ch.Missed) != 2 || len(ch.Done) != 1 || ch.Done[0].Date != ymd(0) {
		t.Fatalf("after done late: %+v", ch)
	}

	// Ends on leaving School: Dad leaving (not his) does nothing; the teen leaving misses today.
	st, c = e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Bring lunchbox home", "every": "weekdays", "due": ymd(0), "endLeave": []string{"school"}, "who": []string{f.teenID}})
	if st != 200 || asJSON(c["endLeave"]) != `["School"]` {
		t.Fatalf("create leave: %d %v", st, c)
	}
	id = c["id"].(string)
	e.app.choresLeave(f.dadID, "School")
	if got := get(); len(got.Missed) != 0 {
		t.Fatalf("Dad's leaving: %+v", got)
	}
	e.app.choresLeave(f.teenID, "School")
	ch = get()
	if len(ch.Missed) != 1 || ch.Missed[0].Why != "left School" || ch.Due <= ymd(0) {
		t.Fatalf("teen left: %+v", ch)
	}
	// A cutoff-less chore isn't touched by the sweep.
	_, c = e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Water plants", "every": "day", "due": ymd(-3)})
	id = c["id"].(string)
	e.app.choreEndsAt(day.Add(23 * time.Hour))
	if got := get(); len(got.Missed) != 0 || got.Due != ymd(-3) {
		t.Fatalf("no end: %+v", got)
	}
	// Edits: the cutoff can be cleared.
	_, c = e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Dishes", "every": "day", "ends": "21:00"})
	if st, got := e.status("PATCH", "/api/chores/"+c["id"].(string), f.mom, map[string]any{"ends": ""}); st != 200 || got["ends"] != nil {
		t.Fatalf("clear: %d %v", st, got)
	}
}
