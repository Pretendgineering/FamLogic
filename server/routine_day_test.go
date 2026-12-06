package main

import (
	"testing"
	"time"
)

// The family's day can end after midnight: before then it's still yesterday, an
// evening routine runs on past midnight, and all-day routines run until it ends.
func TestFamilyDayEnds(t *testing.T) {
	defer setDayEnds("")
	at := func(h, m int) time.Time { return time.Date(2026, 12, 8, h, m, 0, 0, time.Local) } // a Tuesday

	setDayEnds("03:00")
	if d := familyDay(at(1, 30)); d.Day() != 7 {
		t.Fatalf("1:30 is still the 7th: %v", d)
	}
	if d := familyDay(at(3, 0)); d.Day() != 8 {
		t.Fatalf("3:00 is the 8th: %v", d)
	}
	if m := dayMinutes(at(1, 30)); m != 25*60+30 {
		t.Fatalf("1:30 is 25:30 into the day before: %d", m)
	}

	// Rules for when a repeating routine comes round.
	for _, c := range []struct {
		starts, ends string
		allDay       bool
		days         []string
		ok           bool
	}{
		{"", "", false, nil, true},                   // started by hand
		{"", "", true, []string{"mon"}, true},        // all day
		{"19:30", "20:30", false, nil, true},         // a start and an end
		{"22:00", "02:30", false, nil, true},         // past midnight, before the day ends
		{"22:00", "04:00", false, nil, false},        // past the day's end
		{"19:30", "", false, nil, false},             // no end
		{"", "20:30", false, []string{"mon"}, false}, // no start
		{"", "", false, []string{"mon"}, false},      // repeats, with no times
		{"19:30", "19:30", false, nil, false},
	} {
		if got := routineTimesProblem(c.starts, c.ends, c.allDay, c.days) == ""; got != c.ok {
			t.Errorf("%+v: ok %v", c, got)
		}
	}
	setDayEnds("")
	if routineTimesProblem("22:00", "02:30", false, nil) == "" {
		t.Error("with the day ending at midnight, 22:00–02:30 runs past it")
	}

	f := newChatFamily(t)
	e := f.e
	e.do("POST", "/api/admin/login", "", map[string]string{"password": "correct horse"})
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "routines": true}, "setupDone": true})
	// Only a grown-up sets when the day ends, and only up to 06:00.
	if st, _ := e.status("PUT", "/api/family/time", f.kid, map[string]any{"dayEnds": "03:00"}); st != 403 {
		t.Fatalf("child sets the day's end: %d", st)
	}
	if st, _ := e.status("PUT", "/api/family/time", f.mom, map[string]any{"dayEnds": "09:00"}); st != 400 {
		t.Fatalf("9am: %d", st)
	}
	if st, out := e.status("PUT", "/api/family/time", f.mom, map[string]any{"dayEnds": "03:00"}); st != 200 || out["dayEnds"] != "03:00" {
		t.Fatalf("set: %d %v", st, out)
	}
	if dayEndMinutes() != 180 {
		t.Fatalf("not applied: %d", dayEndMinutes())
	}

	// Bedtime 22:00–02:30 is on at 1am (Tuesday night is still Tuesday).
	_, bed := e.status("POST", "/api/routines", f.mom, map[string]any{"title": "Late", "who": []string{f.kidID}, "starts": "22:00", "ends": "02:30", "days": []string{"tue"}, "items": []string{"Lights out"}})
	_, all := e.status("POST", "/api/routines", f.mom, map[string]any{"title": "Water the plants", "who": []string{f.teenID}, "allDay": true, "days": []string{"tue"}, "items": []string{"Water"}})
	if bed["id"] == nil || all["allDay"] != true {
		t.Fatalf("made: %v %v", bed, all)
	}
	members := e.app.store.Members()
	rs := e.app.routines.all(members)
	wed := func(h, m int) time.Time { return time.Date(2026, 12, 9, h, m, 0, 0, time.Local) }
	cur := e.app.currentRoutines(rs, members, wed(1, 0))
	if cur[f.kidID].ID != bed["id"] || cur[f.teenID].ID != all["id"] {
		t.Fatalf("at 1am Wednesday, Tuesday's routines are still on: %v", cur)
	}
	if cur[f.kidID].Since.Day() != 8 || cur[f.kidID].Since.Hour() != 22 {
		t.Fatalf("since: %v", cur[f.kidID].Since)
	}
	cur = e.app.currentRoutines(rs, members, wed(2, 45))
	if _, on := cur[f.kidID]; on {
		t.Fatalf("past its end at 2:30: %v", cur)
	}
	if cur[f.teenID].ID != all["id"] {
		t.Fatalf("all day runs until the day ends: %v", cur)
	}
	cur = e.app.currentRoutines(rs, members, wed(3, 30))
	if len(cur) != 0 {
		t.Fatalf("a new day (Wednesday): nothing on: %v", cur)
	}
	// Switching all day off without times is refused.
	if st, _ := e.status("PUT", "/api/routines/"+all["id"].(string), f.mom, map[string]any{"allDay": false}); st != 400 {
		t.Fatalf("all day off with no times: %d", st)
	}
}
