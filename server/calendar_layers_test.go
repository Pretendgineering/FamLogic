package main

import (
	"strings"
	"testing"
)

// Calendar layers: each event says which calendar it's on; a person's ticks are kept with
// their account (the same on every device), changed one at a time, and never someone else's.
func TestCalendarLayers(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "calendar": true, "tasks": true}, "setupDone": true})
	e.cookie = nil
	day := "2030-03-04"
	e.status("POST", "/api/events", f.mom, map[string]any{"title": "Test family picnic", "start": day + "T12:00"})
	e.status("POST", "/api/events", f.mom, map[string]any{"title": "Test my own thing", "start": day + "T10:00", "personal": true})
	get := func(tok string) map[string]any {
		_, out := e.status("GET", "/api/events?from=1893456000000&to=1900000000000", tok, nil)
		return out
	}
	out := get(f.mom)
	layers := map[string]string{}
	for _, x := range out["events"].([]any) {
		ev := x.(map[string]any)
		layers[ev["title"].(string)] = ev["layer"].(string)
	}
	if layers["Test family picnic"] != "family" || layers["Test my own thing"] != "personal:"+f.momID {
		t.Fatalf("layers: %v (events %v)", layers, asJSON(out["events"]))
	}
	cals := asJSON(out["calendars"])
	if !strings.Contains(cals, `"My calendar"`) || !strings.Contains(cals, `"routines"`) {
		t.Fatalf("calendars: %s", cals)
	}
	// Mom unticks the family calendar on one device; another device (same account) sees it.
	if st, _ := e.status("PUT", "/api/me/calendars", f.mom, map[string]any{"id": "family", "shown": false}); st != 200 {
		t.Fatalf("hide: %d", st)
	}
	e.status("PUT", "/api/me/calendars", f.mom, map[string]any{"id": "routines", "shown": false})
	if h := asJSON(get(f.mom)["hidden"]); h != `["family","routines"]` {
		t.Fatalf("mom's hidden: %s", h)
	}
	// Changing one leaves the other alone (two devices changing different ones don't clash).
	e.status("PUT", "/api/me/calendars", f.mom, map[string]any{"id": "routines", "shown": true})
	if h := asJSON(get(f.mom)["hidden"]); h != `["family"]` {
		t.Fatalf("after showing routines: %s", h)
	}
	// Dad's view is his own; and hiding never changes what anyone may see.
	if h := asJSON(get(f.dad)["hidden"]); h != `[]` {
		t.Fatalf("dad's hidden: %s", h)
	}
	if strings.Contains(asJSON(get(f.dad)["events"]), "Test my own thing") {
		t.Fatal("dad sees mom's personal event")
	}
	if st, _ := e.status("PUT", "/api/me/calendars", f.mom, map[string]any{"id": "nonsense", "shown": false}); st != 400 {
		t.Fatalf("bad id: %d", st)
	}
}
