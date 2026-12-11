package main

import "testing"

// Saved web home layouts belong to whoever saved them, come back with the home, and are
// checked like the home itself (an empty layout is allowed).
func TestWebHomePresets(t *testing.T) {
	e := newEnv(t)
	e.do("POST", "/api/admin/login", "", map[string]string{"password": "correct horse"})
	owner := e.cookie
	const pw = "blue canoe at midnight"
	_, inv := e.do("POST", "/api/admin/invites", "", map[string]string{"name": "Test Parent"})
	e.do("POST", "/api/join", "", map[string]string{"code": inv["code"].(string), "username": "testparent", "password": pw})
	e.cookie = nil
	if st, _ := e.status("POST", "/api/admin/login", "", map[string]string{"username": "testparent", "password": pw}); st != 204 {
		t.Fatalf("parent login: %d", st)
	}
	parent := e.cookie

	presets := func() []any {
		_, got := e.status("GET", "/api/console/home", "", nil)
		p, _ := got["presets"].([]any)
		return p
	}
	if p := presets(); p == nil || len(p) != 0 {
		t.Fatalf("no saved layouts yet should be []: %v", p)
	}
	good := []map[string]any{
		{"name": "Mornings", "tiles": []string{"calendar:2x2@0,0", "4/calendar:2x2@0,0"}},
		{"name": "Blank", "tiles": []string{}},
	}
	if st, _ := e.status("PUT", "/api/console/home/presets", "", map[string]any{"presets": good}); st != 200 {
		t.Fatalf("save presets: %d", st)
	}
	p := presets()
	if len(p) != 2 || p[0].(map[string]any)["name"] != "Mornings" || len(p[1].(map[string]any)["tiles"].([]any)) != 0 {
		t.Fatalf("presets back: %v", p)
	}
	// The admin login's own web home has none of the parent's.
	e.cookie = owner
	if p := presets(); len(p) != 0 {
		t.Fatalf("another account sees the parent's layouts: %v", p)
	}
	e.cookie = parent
	for name, bad := range map[string][]map[string]any{
		"no name":    {{"name": " ", "tiles": []string{}}},
		"bad tile":   {{"name": "x", "tiles": []string{"calendar"}}},
		"tile twice": {{"name": "x", "tiles": []string{"calendar:2x2@0,0", "calendar:2x2@2,0"}}},
		"same name":  {{"name": "A", "tiles": []string{}}, {"name": "a", "tiles": []string{}}},
		"long name":  {{"name": "abcdefghijabcdefghijabcdefghijabcdefghijX", "tiles": []string{}}},
	} {
		if st, _ := e.status("PUT", "/api/console/home/presets", "", map[string]any{"presets": bad}); st != 400 {
			t.Errorf("%s: %d, want 400", name, st)
		}
	}
	if p := presets(); len(p) != 2 {
		t.Fatalf("a refused save changed the layouts: %v", p)
	}
	// Signed out: refused.
	e.cookie = nil
	if st, _ := e.status("PUT", "/api/console/home/presets", "", map[string]any{"presets": good}); st != 401 {
		t.Fatalf("signed out: %d", st)
	}
}
