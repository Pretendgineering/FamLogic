package main

import "testing"

// A display's launcher apps: it says what's installed; places are a grown-up's to set (or the
// display's with the parent PIN); its own earlier arrangement carries over once.
func TestLauncherApps(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/pin", "", map[string]string{"pin": "2468"})
	_, inv := e.status("POST", "/api/admin/invites", "", map[string]any{"name": "Den TV", "access": "display"})
	e.cookie = nil
	_, joined := e.status("POST", "/api/join", "", map[string]any{"code": inv["code"]})
	tv := joined["token"].(string)
	tvID := joined["member"].(map[string]any)["id"].(string)

	apps := []map[string]string{{"pkg": "com.example.films", "label": "Films"}, {"pkg": "com.example.games", "label": "Games"}, {"pkg": "bad pkg!", "label": "X"}}
	st, v := e.status("PUT", "/api/launcher/apps", tv, map[string]any{"installed": apps, "modeSeed": "tv",
		"seed": map[string]string{"com.example.films": "home", "com.example.games": "hidden"}})
	if st != 200 || len(v["installed"].([]any)) != 2 || v["places"].(map[string]any)["com.example.films"] != "home" {
		t.Fatalf("display reporting its apps: %d %v", st, v)
	}
	if v["mode"] != "tv" || v["modeSet"] != true {
		t.Fatalf("mode seed: %v", v)
	}
	// A seed never changes a mode that's set, and can't make it a kids' tablet.
	if _, v := e.status("PUT", "/api/launcher/apps", tv, map[string]any{"modeSeed": "display"}); v["mode"] != "tv" {
		t.Fatalf("seed changed the mode: %v", v)
	}
	// Seeding never overrides a place that's set.
	_, v = e.status("PUT", "/api/launcher/apps", tv, map[string]any{"seed": map[string]string{"com.example.films": "hidden"}})
	if v["places"].(map[string]any)["com.example.films"] != "home" {
		t.Fatalf("seed overrode a place: %v", v)
	}
	// The display can't change places without the PIN; a wrong PIN is refused.
	if st, _ := e.status("PUT", "/api/launcher/apps", tv, map[string]any{"places": map[string]string{"com.example.games": "home"}}); st != 403 {
		t.Fatalf("display changing places, no PIN: %d", st)
	}
	if st, _ := e.status("PUT", "/api/launcher/apps", tv, map[string]any{"places": map[string]string{"com.example.games": "home"}, "pin": "1111"}); st != 403 {
		t.Fatalf("display changing places, wrong PIN: %d", st)
	}
	if st, v := e.status("PUT", "/api/launcher/apps", tv, map[string]any{"places": map[string]string{"com.example.games": "home"}, "pin": "2468"}); st != 200 || v["places"].(map[string]any)["com.example.games"] != "home" {
		t.Fatalf("display with the PIN: %d %v", st, v)
	}
	// Children can't read or set them; a grown-up can, but can't say what's installed.
	for _, who := range []string{f.kid, f.teen} {
		if st, _ := e.status("PUT", "/api/launcher/"+tvID+"/apps", who, map[string]any{"places": map[string]string{"com.example.games": "hidden"}}); st != 403 {
			t.Fatalf("child setting places: %d", st)
		}
		if st, _ := e.status("GET", "/api/launcher", who, nil); st != 403 {
			t.Fatalf("child listing: %d", st)
		}
	}
	if st, _ := e.status("PUT", "/api/launcher/"+tvID+"/apps", f.dad, map[string]any{"installed": apps}); st != 400 {
		t.Fatalf("grown-up saying what's installed: %d", st)
	}
	if st, v := e.status("PUT", "/api/launcher/"+tvID+"/apps", f.dad, map[string]any{"places": map[string]string{"com.example.games": "hidden"}, "newApps": "hidden"}); st != 200 ||
		v["places"].(map[string]any)["com.example.games"] != "hidden" || v["newApps"] != "hidden" {
		t.Fatalf("grown-up setting places: %d %v", st, v)
	}
	if st, _ := e.status("PUT", "/api/launcher/"+tvID+"/apps", f.dad, map[string]any{"places": map[string]string{"com.example.games": "roof"}}); st != 400 {
		t.Fatalf("bad place: %d", st)
	}
	if st, _ := e.status("PUT", "/api/launcher/"+f.kidID+"/apps", f.dad, map[string]any{"newApps": "hidden"}); st != 404 {
		t.Fatalf("a person isn't a display: %d", st)
	}
	if st, _ := e.status("GET", "/api/launcher/apps", f.dad, nil); st != 403 {
		t.Fatalf("a person reading their own launcher: %d", st)
	}
	_, list := e.status("GET", "/api/launcher", f.mom, nil)
	if d := list["displays"].([]any); len(d) != 1 || d[0].(map[string]any)["name"] != "Den TV" {
		t.Fatalf("listing: %v", list)
	}
	// The display sees what the grown-up set.
	if _, v := e.status("GET", "/api/launcher/apps", tv, nil); v["newApps"] != "hidden" || v["places"].(map[string]any)["com.example.games"] != "hidden" {
		t.Fatalf("display reading: %v", v)
	}
}
