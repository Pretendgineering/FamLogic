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

// Deleting the showings before one: the series starts there (same time and length), skipped
// showings after it stay skipped, a count shrinks, and a time that isn't a showing is refused.
func TestDeleteEarlierShowings(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.do("POST", "/api/admin/login", "", map[string]string{"password": "correct horse"})
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "chat": true, "calendar": true}, "setupDone": true})
	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.Local).UnixMilli()
	to := time.Date(2027, 1, 31, 0, 0, 0, 0, time.Local).UnixMilli()
	days := func(id string) string {
		_, occ := e.status("GET", fmt.Sprintf("/api/events?from=%d&to=%d", from, to), f.mom, nil)
		var out []string
		for _, o := range occ["events"].([]any) {
			m := o.(map[string]any)
			if m["id"] == id {
				s := time.UnixMilli(int64(m["start"].(float64)))
				out = append(out, s.Format("01-02 15:04")+"+"+fmt.Sprint(time.UnixMilli(int64(m["end"].(float64))).Sub(s)))
			}
		}
		return strings.Join(out, " ")
	}
	_, ev := e.status("POST", "/api/events", f.mom, map[string]any{"title": "Swimming", "start": "2026-12-01T17:00", "end": "2026-12-01T18:30", "every": "week"})
	id := ev["id"].(string)
	at := func(day int) int64 { return time.Date(2026, 12, day, 17, 0, 0, 0, time.Local).UnixMilli() }
	e.status("DELETE", fmt.Sprintf("/api/events/%s?scope=one&at=%d", id, at(22)), f.mom, nil)
	if st, _ := e.status("DELETE", fmt.Sprintf("/api/events/%s?scope=before&at=%d", id, at(9)), f.mom, nil); st != 400 {
		t.Fatalf("not a showing: %d", st)
	}
	if st, _ := e.status("DELETE", fmt.Sprintf("/api/events/%s?scope=before&at=%d", id, at(15)), f.mom, nil); st != 204 {
		t.Fatalf("before: %d", st)
	}
	got := days(id)
	if !strings.HasPrefix(got, "12-15 17:00+1h30m0s 12-29 17:00+1h30m0s 01-05") {
		t.Fatalf("after dropping before the 15th: %s", got)
	}
	// Before the first showing: nothing changes.
	e.status("DELETE", fmt.Sprintf("/api/events/%s?scope=before&at=%d", id, at(15)), f.mom, nil)
	if days(id) != got {
		t.Fatal("dropping before the first changed it")
	}
	// A count: 4 showings, drop the first 2: 2 left; drop before the last of them: 1.
	_, ev = e.status("POST", "/api/events", f.mom, map[string]any{"title": "Lessons", "start": "2026-12-02", "rrule": "FREQ=WEEKLY;COUNT=4"})
	lid := ev["id"].(string)
	day := func(d int) int64 { return time.Date(2026, 12, d, 0, 0, 0, 0, time.Local).UnixMilli() }
	if st, _ := e.status("DELETE", fmt.Sprintf("/api/events/%s?scope=before&at=%d", lid, day(16)), f.mom, nil); st != 204 {
		t.Fatalf("all-day before: %d", st)
	}
	if got := days(lid); got != "12-16 00:00+24h0m0s 12-23 00:00+24h0m0s" {
		t.Fatalf("count after dropping 2: %s", got)
	}
	// Someone who may not delete it can't drop showings either.
	if st, _ := e.status("DELETE", fmt.Sprintf("/api/events/%s?scope=before&at=%d", lid, day(23)), f.kid, nil); st != 403 {
		t.Fatalf("a child dropped showings: %d", st)
	}
}
