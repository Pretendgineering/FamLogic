package main

import "testing"

// App choices and saved Home layouts go with the account, so a new phone picks them up.
func TestAppPrefsFollowTheAccount(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	settings := func(tok string) map[string]any {
		_, got := e.status("GET", "/api/members", tok, nil)
		return got["settings"].(map[string]any)
	}
	if st, _ := e.status("PATCH", "/api/me", f.mom, map[string]any{"appPrefs": map[string]string{"theme": "hobbit", "navTabs": "Map,Chat", "homeColumns": "5", "madeUp": "x"}}); st != 200 {
		t.Fatalf("save prefs: %d", st)
	}
	p := settings(f.mom)["appPrefs"].(map[string]any)
	if p["theme"] != "hobbit" || p["navTabs"] != "Map,Chat" || p["homeColumns"] != "5" || p["madeUp"] != nil {
		t.Fatalf("prefs: %v", p)
	}
	// A change merges; an empty value removes just that one.
	e.status("PATCH", "/api/me", f.mom, map[string]any{"appPrefs": map[string]string{"navTabs": "", "homeMode": "scroll"}})
	p = settings(f.mom)["appPrefs"].(map[string]any)
	if p["navTabs"] != nil || p["theme"] != "hobbit" || p["homeMode"] != "scroll" {
		t.Fatalf("merged prefs: %v", p)
	}
	// Someone else's are their own.
	if q := settings(f.dad)["appPrefs"]; q != nil {
		t.Fatalf("another person sees these: %v", q)
	}
	if st, _ := e.status("PATCH", "/api/me", f.mom, map[string]any{"appPrefs": map[string]string{"theme": string(make([]byte, 100))}}); st != 400 {
		t.Fatalf("too long: %d", st)
	}
	// Saved layouts, an empty one included.
	presets := []map[string]any{{"name": "Weekdays", "tiles": []string{"map:2x2", "chat:2x1", "casino"}}, {"name": "Blank", "tiles": []string{}}}
	if st, _ := e.status("PATCH", "/api/me", f.mom, map[string]any{"homePresets": presets}); st != 200 {
		t.Fatalf("presets: %d", st)
	}
	got := settings(f.mom)["homePresets"].([]any)
	if len(got) != 2 || len(got[0].(map[string]any)["tiles"].([]any)) != 2 || len(got[1].(map[string]any)["tiles"].([]any)) != 0 {
		t.Fatalf("presets back: %v", got)
	}
	if st, _ := e.status("PATCH", "/api/me", f.kid, map[string]any{"homePresets": presets}); st != 403 {
		t.Fatalf("a child saved layouts: %d", st)
	}
	if st, _ := e.status("PATCH", "/api/me", f.mom, map[string]any{"homePresets": []map[string]any{{"name": "", "tiles": []string{}}}}); st != 400 {
		t.Fatalf("unnamed layout: %d", st)
	}
}

// A parent arranging a child's Home in the console sees the child's own column count and page
// choice (for the preview), and nothing else of their app choices.
func TestChildHomeLayoutPrefsForThePreview(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.status("PATCH", "/api/me", f.teen, map[string]any{"appPrefs": map[string]string{"homeColumns": "3", "homeMode": "scroll", "theme": "hobbit"}})
	st, got := e.status("GET", "/api/members/"+f.teenID+"/kid", f.mom, nil)
	if st != 200 || got["homeColumns"] != "3" || got["homeMode"] != "scroll" || got["theme"] != nil || got["appPrefs"] != nil {
		t.Fatalf("child's layout prefs: %d %v %v", st, got["homeColumns"], got["homeMode"])
	}
	// A child can't read their brother's or sister's.
	if st, _ := e.status("GET", "/api/members/"+f.teenID+"/kid", f.kid, nil); st == 200 {
		t.Fatalf("a child read another child's settings")
	}
}
