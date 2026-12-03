package main

import (
	"os"
	"strconv"
	"testing"
	"time"
)

// A server with no TZ takes the family's zone, so "10:00" in a note is 10:00 there.
func TestFamilyTimeZone(t *testing.T) {
	if os.Getenv("TZ") != "" {
		t.Skip("TZ is set")
	}
	old := time.Local
	t.Cleanup(func() { time.Local = old })
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"calendar": true}, "setupDone": true})
	e.cookie = nil
	if st, _ := e.status("PUT", "/api/family/time", f.mom, map[string]any{"timeZone": "Not/AZone"}); st != 400 {
		t.Fatalf("a made-up zone should be refused, got %d", st)
	}
	st, out := e.status("PUT", "/api/family/time", f.mom, map[string]any{"timeZone": "America/New_York", "clock": "12"})
	if st != 200 || out["timeZone"] != "America/New_York" || out["clock"] != "12" {
		t.Fatalf("zone not saved: %d %v", st, out)
	}
	e.status("POST", "/api/events", f.mom, map[string]any{"title": "Dentist", "start": "2030-05-01T10:00"})
	ny, _ := time.LoadLocation("America/New_York")
	want := time.Date(2030, 5, 1, 10, 0, 0, 0, ny).UnixMilli()
	from := time.Date(2030, 4, 30, 0, 0, 0, 0, ny).UnixMilli()
	_, list := e.status("GET", "/api/events?from="+strconv.FormatInt(from, 10)+"&to="+strconv.FormatInt(from+3*86400000, 10), f.mom, nil)
	evs, _ := list["events"].([]any)
	if len(evs) != 1 || int64(evs[0].(map[string]any)["start"].(float64)) != want || list["clock"] != "12" {
		t.Fatalf("10:00 should be 10:00 in New York: %v", list)
	}
}
