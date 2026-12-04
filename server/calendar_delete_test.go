package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-ical"
)

// Deleting a repeating event: only this showing, this and after, or all.
func TestDeleteRepeatScopes(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.do("POST", "/api/admin/login", "", map[string]string{"password": "correct horse"})
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "chat": true, "calendar": true}, "setupDone": true})

	_, ev := e.status("POST", "/api/events", f.mom, map[string]any{"title": "Swimming", "start": "2026-12-01T17:00", "end": "2026-12-01T18:00", "every": "week"})
	id := ev["id"].(string)
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local).UnixMilli()
	to := time.Date(2026, 12, 31, 0, 0, 0, 0, time.Local).UnixMilli()
	count := func() []int {
		_, occ := e.status("GET", fmt.Sprintf("/api/events?from=%d&to=%d", from, to), f.mom, nil)
		var days []int
		for _, o := range occ["events"].([]any) {
			days = append(days, time.UnixMilli(int64(o.(map[string]any)["start"].(float64))).Day())
		}
		return days
	}
	at := func(day int) int64 { return time.Date(2026, 12, day, 17, 0, 0, 0, time.Local).UnixMilli() }

	if st, _ := e.status("DELETE", "/api/events/"+id+"?scope=one", f.mom, nil); st != 400 {
		t.Fatalf("one without at: %d", st)
	}
	if st, _ := e.status("DELETE", fmt.Sprintf("/api/events/%s?scope=one&at=%d", id, at(8)), f.mom, nil); st != 204 {
		t.Fatalf("one: %d", st)
	}
	if got := fmt.Sprint(count()); got != "[1 15 22 29]" {
		t.Fatalf("after skipping the 8th: %s", got)
	}
	// Calendar apps see it as EXDATE.
	_, full := e.status("GET", "/api/events/"+id, f.mom, nil)
	evt := CalEvent{UID: full["uid"].(string), Title: "Swimming", Start: "2026-12-01T17:00", RRule: full["rrule"].(string), Skip: []string{"2026-12-08T17:00"}}
	ics := string(encodeICS(e.app.cal.toICS(evt, nil)))
	if !strings.Contains(ics, "EXDATE") {
		t.Fatalf("no EXDATE:\n%s", ics)
	}
	cal, _ := ical.NewDecoder(strings.NewReader(ics)).Decode()
	back, _ := readVEvent(cal.Children[0])
	if fmt.Sprint(back.Skip) != "[2026-12-08T17:00]" {
		t.Fatalf("EXDATE read back: %v", back.Skip)
	}

	if st, _ := e.status("POST", fmt.Sprintf("/api/events/%s/delete?scope=after&at=%d", id, at(22)), f.mom, nil); st != 204 {
		t.Fatalf("after: %d", st)
	}
	if got := fmt.Sprint(count()); got != "[1 15]" {
		t.Fatalf("after cutting from the 22nd: %s", got)
	}
	if st, _ := e.status("DELETE", "/api/events/"+id+"?scope=all", f.mom, nil); st != 204 {
		t.Fatalf("all: %d", st)
	}
	if got := count(); len(got) != 0 {
		t.Fatalf("all gone: %v", got)
	}
}
