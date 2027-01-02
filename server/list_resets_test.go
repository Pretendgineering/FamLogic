package main

import (
	"strings"
	"testing"
	"time"
)

func (f *waitFamily) listNow(token, id string) map[string]any {
	f.t.Helper()
	for _, l := range f.ok("GET", "/api/lists", token, nil)["lists"].([]any) {
		if l := l.(map[string]any); l["id"] == id {
			return l
		}
	}
	f.t.Fatalf("no list %s", id)
	return nil
}

func (f *waitFamily) tick(token, list, item string, done bool) {
	f.t.Helper()
	f.ok("POST", "/api/lists/"+list+"/items/"+f.items(token, list, "id")[item], token, map[string]any{"done": done})
}

func (f *waitFamily) ticked(list string) (n int) {
	for _, v := range f.items(f.mom, list, "done") {
		if v == "yes" {
			n++
		}
	}
	return n
}

// in: the family's day n days from now, at noon.
func in(n int) time.Time        { return familyDay(time.Now()).AddDate(0, 0, n).Add(12 * time.Hour) }
func dayIn(n int) string        { return in(n).Format(dayLayout) }
func (f *waitFamily) go_(n int) { f.e.app.resetLists(in(n)) }

func TestAListResetsEveryWeek(t *testing.T) {
	f := newWaitFamily(t)
	id, _ := f.list("Cleaning", nil, "Hoover", "Dust")
	p := "/api/lists/" + id
	f.ok("PATCH", p+"/items/"+f.items(f.mom, id, "id")["Dust"], f.mom, map[string]any{"due": dayIn(2)})
	if l := f.ok("PUT", p+"/resets", f.mom, map[string]any{"every": "week"}); l["resets"] != "week" || l["resetsOn"] != dayIn(7) {
		t.Fatalf("%v", l)
	}
	f.tick(f.mom, id, "Hoover", true)
	f.go_(6)
	if f.ticked(id) != 1 {
		t.Error("reset early")
	}
	f.go_(7)
	l := f.listNow(f.mom, id)
	if f.ticked(id) != 0 || l["resetsOn"] != dayIn(14) {
		t.Errorf("%v", l)
	}
	if got := f.items(f.mom, id, "due")["Dust"]; got != dayIn(9) { // its day moved along with the week
		t.Errorf("due %s", got)
	}
	// Back after a month away: once, and then the next one that's still to come.
	f.tick(f.mom, id, "Dust", true)
	f.go_(36)
	if l := f.listNow(f.mom, id); f.ticked(id) != 0 || l["resetsOn"] != dayIn(42) {
		t.Errorf("%v", l)
	}
	// A day of its own to start from; never again.
	if l := f.ok("PUT", p+"/resets", f.mom, map[string]any{"every": "month", "on": dayIn(3)}); l["resetsOn"] != dayIn(3) {
		t.Errorf("%v", l)
	}
	for _, body := range []map[string]any{{"every": "week", "on": dayIn(0)}, {"every": "week", "on": "soon"}, {"every": "sometimes"}} {
		if st, _ := f.e.status("PUT", p+"/resets", f.mom, body); st != 400 {
			t.Errorf("%v: %d", body, st)
		}
	}
	if l := f.ok("PUT", p+"/resets", f.mom, map[string]any{"every": ""}); l["resets"] != nil || l["resetsOn"] != nil {
		t.Errorf("%v", l)
	}
	f.tick(f.mom, id, "Dust", true)
	f.go_(99)
	if f.ticked(id) != 1 {
		t.Error("reset though it never should")
	}
}

func TestAListResetsTheDayAfterItsDone(t *testing.T) {
	f := newWaitFamily(t)
	id, _ := f.list("Packing", nil, "Tent", "Stove")
	f.ok("PUT", "/api/lists/"+id+"/resets", f.mom, map[string]any{"every": "done"})
	f.tick(f.mom, id, "Tent", true)
	f.go_(0)
	f.go_(5)
	if f.ticked(id) != 1 {
		t.Error("reset before it was done")
	}
	f.tick(f.mom, id, "Stove", true)
	f.go_(5)
	if l := f.listNow(f.mom, id); f.ticked(id) != 2 || l["resetsOn"] != dayIn(6) {
		t.Errorf("%v", l)
	}
	// A tick taken back means it isn't done after all.
	f.tick(f.mom, id, "Stove", false)
	f.go_(6)
	if l := f.listNow(f.mom, id); f.ticked(id) != 1 || l["resetsOn"] != nil {
		t.Errorf("%v", l)
	}
	f.tick(f.mom, id, "Stove", true)
	f.go_(6)
	f.go_(7)
	if l := f.listNow(f.mom, id); f.ticked(id) != 0 || l["resetsOn"] != nil {
		t.Errorf("%v", l)
	}
}

// Points are earned afresh each time round, and what was earned before stays.
func TestAResetListPaysAgain(t *testing.T) {
	f := newWaitFamily(t)
	id, _ := f.list("Jobs", map[string]any{"who": []string{f.teenID}}, "Sweep")
	p := "/api/lists/" + id
	f.ok("PATCH", p+"/items/"+f.items(f.mom, id, "id")["Sweep"], f.mom, map[string]any{"points": 2})
	f.ok("PUT", p+"/points", f.mom, map[string]any{"points": 5})
	f.ok("PUT", p+"/resets", f.mom, map[string]any{"every": "day"})
	// Whoever can't give points can't make a list pay again.
	for _, try := range [][2]string{{"PUT", "/resets"}, {"POST", "/reset"}} {
		if st, out := f.e.status(try[0], p+try[1], f.teen, map[string]any{"every": "day"}); st != 403 {
			t.Errorf("%v: %d %v", try, st, out)
		}
	}
	points := func() int { m, _ := f.e.app.store.MemberByID(f.teenID); return m.Stars }
	was := points()
	for i := 1; i <= 2; i++ {
		f.tick(f.teen, id, "Sweep", true)
		if points()-was != 7*i {
			t.Errorf("time %d: %d", i, points()-was)
		}
		f.go_(i)
	}
	if points()-was != 14 {
		t.Errorf("after: %d", points()-was)
	}
}

func TestUntickEverythingNow(t *testing.T) {
	f := newWaitFamily(t)
	id, _ := f.list("Camp", map[string]any{"who": []string{f.teenID, f.dadID}}, "Socks", "Boots")
	p := "/api/lists/" + id
	f.ok("PUT", p+"/each", f.mom, map[string]any{"each": true})
	f.ok("PUT", p+"/points", f.mom, map[string]any{"points": 5})
	f.ok("PUT", p+"/resets", f.mom, map[string]any{"every": "week"})
	f.tick(f.teen, id, "Socks", true)
	f.ok("PUT", p+"/start", f.mom, map[string]any{"ends": "2020-01-01"})
	was := f.notes()
	_, undo, what := f.does("POST", p+"/reset", f.mom, nil)
	l := f.listNow(f.mom, id)
	if f.items(f.teen, id, "done")["Socks"] != "" || l["endedWhy"] != nil || l["resetsOn"] != dayIn(7) || !strings.Contains(what, "Camp") {
		t.Errorf("%q %v", what, l)
	}
	if st := f.undo(f.mom, undo); st != 200 {
		t.Errorf("undo: %d", st)
	}
	f.same("undo", was, f.notes())
	if st, _ := f.e.status("POST", p+"/reset", f.kid, nil); st != 403 && st != 404 {
		t.Errorf("a younger child: %d", st)
	}
}

// Who may: not on someone's own To-Do list, nor one that's only shared to look at.
func TestWhoseListsReset(t *testing.T) {
	f := newWaitFamily(t)
	dad, _ := f.e.app.store.MemberByID(f.dadID)
	own, err := f.e.app.personalList(dad)
	if err != nil {
		t.Fatal(err)
	}
	p := "/api/lists/" + own.ID
	f.ok("POST", p+"/items", f.dad, map[string]any{"text": "Post the letter"})
	if st, _ := f.e.status("PUT", p+"/resets", f.dad, map[string]any{"every": "week"}); st != 400 {
		t.Errorf("own list: %d", st)
	}
	f.ok("PUT", p+"/sharing", f.dad, map[string]any{"view": []string{f.momID}})
	if st, _ := f.e.status("POST", p+"/reset", f.mom, nil); st != 403 {
		t.Errorf("only to look at: %d", st)
	}
	id, _ := f.list("Family", nil, "One")
	if st, _ := f.e.status("PUT", "/api/lists/"+id+"/resets", f.kid, map[string]any{"every": "day"}); st != 403 {
		t.Errorf("a younger child: %d", st)
	}
}

// What had started or ended is as it was before; a day with nothing to move it by comes off.
func TestFreshLines(t *testing.T) {
	body := "# Trip\n- [x] One 📅 2031-01-06 ✅ 2031-01-05 %%pts:m1%% %%by:m2%%\n  - [ ] Two 🛬 Cabin ⌛ 2031-01-03 18:00 %%started%% %%ended:left%%\n- [x] Three 🛫 2031-02-01 08:00 ⭐ 2 🆔 a1 %%done:m1,m2%%\n- a note ✅ 2031-01-01"
	want := "# Trip\n- [ ] One 📅 2031-01-13 %%by:m2%%\n  - [ ] Two 🛬 Cabin ⌛ 2031-01-10 18:00\n- [ ] Three 🛫 2031-02-01 08:00 ⭐ 2 🆔 a1\n- a note ✅ 2031-01-01"
	if got := freshLines(body, "week", "2031-01-07"); got != want {
		t.Errorf("weekly:\n%s", got)
	}
	want = strings.NewReplacer(" 📅 2031-01-13", "", " ⌛ 2031-01-10 18:00", "").Replace(want)
	if got := freshLines(body, resetsDone, "2031-01-07"); got != want {
		t.Errorf("once done:\n%s", got)
	}
}

// A list that waits for someone to arrive waits again, unless they're there already.
func TestAResetListWaitsAgain(t *testing.T) {
	f := newWaitFamily(t)
	f.modules(map[string]bool{"todos": true, "thereabouts": true})
	id, _ := f.list("Open the cabin", nil, "Water on")
	f.ok("PUT", "/api/lists/"+id+"/resets", f.mom, map[string]any{"every": "day"})
	if err := f.e.app.lists.setFront(id, [][2]string{{"start_arrive", "[Cabin]"}, {"started", dayIn(0)}, {"started_by", f.momID}}); err != nil {
		t.Fatal(err)
	}
	f.go_(1)
	if f.listNow(f.mom, id)["waiting"] != true {
		t.Error("it isn't waiting again")
	}
	e := f.e
	e.cookie = f.owner
	_, adm := e.do("GET", "/api/admin/members", "", nil)
	e.cookie = nil
	family := adm["circles"].([]any)[0].(map[string]any)["id"].(string)
	f.ok("POST", "/api/places", f.mom, map[string]any{"circleId": family, "name": "Cabin", "lat": homeLat, "lon": homeLon, "radius": 100})
	at(t, e.app.store, f.momID, 10, 10)
	f.go_(2)
	if l := f.listNow(f.mom, id); l["waiting"] == true || l["started"] == nil {
		t.Errorf("waiting, though Mom is there: %v", l)
	}
}
