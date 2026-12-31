package main

import (
	"strings"
	"testing"
	"time"
)

// A kids' tablet: grown-ups say what a display is and whose; it then shows its children's own
// chores, routines and events as well as the family's, and nothing of anyone else's.
func TestLauncherKidsTablet(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"chores": true, "routines": true, "todos": true, "lists": true, "calendar": true}, "setupDone": true})
	_, inv := e.status("POST", "/api/admin/invites", "", map[string]any{"name": "Kid tablet", "access": "display"})
	e.cookie = nil
	_, joined := e.status("POST", "/api/join", "", map[string]any{"code": inv["code"]})
	tab := joined["token"].(string)
	tabID := joined["member"].(map[string]any)["id"].(string)

	// Who may set it, and to what.
	for _, who := range []string{f.kid, f.teen, tab} {
		if st, _ := e.status("PUT", "/api/launcher/"+tabID+"/mode", who, map[string]any{"mode": "kids", "forChildren": []string{f.kidID}}); st != 403 {
			t.Fatalf("not a grown-up setting the mode: %d", st)
		}
	}
	for _, bad := range []map[string]any{
		{"mode": "kids"}, // nobody chosen
		{"mode": "kids", "forChildren": []string{f.momID}},  // a grown-up
		{"mode": "kids", "forChildren": []string{"nobody"}}, // not in the family
		{"mode": "roof"}, // no such mode
		{"mode": "kids", "forChildren": []string{tabID}}, // a display
	} {
		if st, _ := e.status("PUT", "/api/launcher/"+tabID+"/mode", f.mom, bad); st != 400 {
			t.Fatalf("bad mode %v: %d", bad, st)
		}
	}
	if st, _ := e.status("PUT", "/api/launcher/"+f.kidID+"/mode", f.mom, map[string]any{"mode": "tv"}); st != 404 {
		t.Fatalf("a person isn't a display: %d", st)
	}

	_, kidChore := e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Feed the fish", "who": []string{f.kidID}})
	e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Mow the lawn", "who": []string{f.teenID}})
	e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Wash the car", "who": []string{f.dadID}})
	e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Kid and Dad bake", "who": []string{f.kidID, f.dadID}})
	e.status("POST", "/api/chores", f.mom, map[string]any{"title": "Tidy the hall"})
	e.status("POST", "/api/routines", f.mom, map[string]any{"title": "Kid bedtime", "who": []string{f.kidID}, "items": []string{"Teeth"}})
	e.status("POST", "/api/routines", f.mom, map[string]any{"title": "Mom gym", "who": []string{f.momID}, "items": []string{"Run"}})
	nextWeek := time.Now().AddDate(0, 0, 7).Format("2006-01-02") // the calendar answers with today and the next 30 days
	e.status("POST", "/api/events", f.mom, map[string]any{"title": "Kid swimming", "start": nextWeek + "T10:00", "who": []string{f.kidID}})
	e.status("POST", "/api/events", f.mom, map[string]any{"title": "Dad dentist", "start": nextWeek + "T11:00", "who": []string{f.dadID}})
	e.status("POST", "/api/events", f.kid, map[string]any{"title": "Kid secret", "start": nextWeek + "T12:00", "personal": true})

	seen := func() string {
		var b strings.Builder
		for _, p := range []string{"/api/chores", "/api/routines", "/api/events"} {
			st, out := e.status("GET", p, tab, nil)
			if st != 200 {
				t.Fatalf("tablet GET %s: %d", p, st)
			}
			b.WriteString(asJSON(out))
		}
		return b.String()
	}
	// Still a plain display: the family's things only.
	got := seen()
	if !strings.Contains(got, "Tidy the hall") || strings.Contains(got, "Feed the fish") || strings.Contains(got, "Kid swimming") {
		t.Fatalf("plain display: %s", got)
	}
	if st, v := e.status("PUT", "/api/launcher/"+tabID+"/mode", f.mom, map[string]any{"mode": "kids", "forChildren": []string{f.kidID, f.kidID}}); st != 200 ||
		v["mode"] != "kids" || len(v["forChildren"].([]any)) != 1 || v["newApps"] != "hidden" {
		t.Fatalf("setting kids: %d %v", st, v)
	}
	got = seen()
	for _, want := range []string{"Tidy the hall", "Feed the fish", "Kid bedtime", "Kid swimming"} {
		if !strings.Contains(got, want) {
			t.Fatalf("kids' tablet misses %q: %s", want, got)
		}
	}
	for _, not := range []string{"Mow the lawn", "Wash the car", "Kid and Dad bake", "Mom gym", "Dad dentist", "Kid secret"} {
		if strings.Contains(got, not) {
			t.Fatalf("kids' tablet shows %q: %s", not, got)
		}
	}
	// It can tick its child's chore.
	if st, _ := e.status("POST", "/api/chores/"+kidChore["id"].(string)+"/done", tab, map[string]any{}); st >= 300 {
		t.Fatalf("ticking the child's chore: %d", st)
	}
	// The display reads its own mode.
	if _, v := e.status("GET", "/api/launcher/apps", tab, nil); v["mode"] != "kids" {
		t.Fatalf("display reading mode: %v", v)
	}
	// A child who becomes a grown-up drops off it.
	e.cookie = f.owner
	e.status("PUT", "/api/admin/members/"+f.kidID+"/role", "", map[string]any{"role": "parent"})
	e.cookie = nil
	if got := seen(); strings.Contains(got, "Feed the fish") {
		t.Fatalf("grown-up still on a kids' tablet: %s", got)
	}
	// Reset from afar: only parents; the tablet is signed out at once and pairs again as the
	// same display, keeping what it was.
	if st, _ := e.status("POST", "/api/launcher/"+tabID+"/reset", f.teen, nil); st != 403 {
		t.Fatalf("child resetting: %d", st)
	}
	st, inv2 := e.status("POST", "/api/launcher/"+tabID+"/reset", f.dad, nil)
	if st != 200 || inv2["code"] == nil {
		t.Fatalf("reset: %d %v", st, inv2)
	}
	if st, _ := e.status("GET", "/api/launcher/apps", tab, nil); st != 401 {
		t.Fatalf("old sign-in after reset: %d", st)
	}
	_, again := e.status("POST", "/api/join", "", map[string]any{"code": inv2["code"]})
	tab = again["token"].(string)
	if again["member"].(map[string]any)["id"] != tabID {
		t.Fatalf("paired as a new display: %v", again["member"])
	}
	if _, v := e.status("GET", "/api/launcher/apps", tab, nil); v["mode"] != "kids" {
		t.Fatalf("mode lost on reset: %v", v)
	}
	// Back to a display: children forgotten.
	if st, v := e.status("PUT", "/api/launcher/"+tabID+"/mode", f.dad, map[string]any{"mode": "display", "forChildren": []string{f.teenID}}); st != 200 || len(v["forChildren"].([]any)) != 0 || v["newApps"] != "drawer" {
		t.Fatalf("back to a display: %d %v", st, v)
	}
}

// A Launcher says what kind of device it is, and its version is kept whole: the Google Edition's
// is the longest there is.
func TestLauncherReportsItsKindAndVersion(t *testing.T) {
	const version = "0.100.0-launcher-google"
	for _, kind := range []string{"tablet", "display", "tv"} {
		s := &Store{path: t.TempDir() + "/famlogic.json"}
		s.d.Members = map[string]*Member{"d": {ID: "d", Display: true, Devices: []Device{{ID: "one"}}}}
		s.SetDeviceStatus("d", "one", kind, version)
		if err := s.SetStatus("d", version, kind, nil); err != nil {
			t.Fatal(err)
		}
		m := s.d.Members["d"]
		if m.Device != kind || m.App != version {
			t.Errorf("%s: the display says %q %q", kind, m.Device, m.App)
		}
		if m.Devices[0].Kind != kind || m.Devices[0].App != version {
			t.Errorf("%s: its device says %q %q", kind, m.Devices[0].Kind, m.Devices[0].App)
		}
	}
}
