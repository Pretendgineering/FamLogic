package main

import (
	"strings"
	"testing"
)

// Everyone's access in plain words: a grown-up's privacy, a younger child's assigned-only ticking,
// a display's limits, and a non-user never counted as a child.
func TestAccessSummary(t *testing.T) {
	f := newDeleteFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "chat": true, "todos": true, "chores": true, "routines": true}, "setupDone": true})
	_, out := e.status("GET", "/api/admin/members", "", nil)
	sums := out["summaries"].(map[string]any)
	text := func(id string) string {
		var b []string
		for _, l := range sums[id].([]any) {
			b = append(b, l.(string))
		}
		return strings.Join(b, " ")
	}
	for _, c := range []struct{ id, want string }{
		{f.granID, "only in Admin Mode"},
		{f.dadID, "admins included and in Admin Mode too"},
		{f.kidID, "Sees Chores given to them and ticks only those."},
		{f.teenID, "can be seen and managed by an admin in Admin Mode"},
	} {
		if got := text(c.id); !strings.Contains(got, c.want) {
			t.Errorf("%s: %q lacks %q", c.id, got, c.want)
		}
	}
	// A non-user: never a child.
	e.status("POST", "/api/admin/dependents", "", map[string]any{"name": "Baby"})
	_, all := e.status("GET", "/api/admin/members", "", nil)
	id := ""
	for _, m := range all["members"].([]any) {
		if m := m.(map[string]any); m["name"] == "Baby" {
			id, _ = m["id"].(string)
		}
	}
	if id != "" {
		_, out = e.status("GET", "/api/admin/members", "", nil)
		sums = out["summaries"].(map[string]any)
		if got := text(id); !strings.Contains(got, "never treated as a child") {
			t.Errorf("non-user: %q", got)
		}
	} else {
		t.Fatal("couldn't add a non-user")
	}
	// And each person asks for their own.
	e.cookie = nil
	_, mine := e.status("GET", "/api/me/access", f.kid, nil)
	if !strings.Contains(strings.Join(func() []string {
		var b []string
		for _, l := range mine["summary"].([]any) {
			b = append(b, l.(string))
		}
		return b
	}(), " "), "younger child") {
		t.Errorf("the kid's own: %v", mine)
	}
}
