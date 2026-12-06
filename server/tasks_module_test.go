package main

import (
	"slices"
	"testing"
)

// Tasks is one module: To-Do, Chores and Routines are its parts and switch with it. A family
// from before Tasks with any part on has Tasks (and all its parts); an older app that sends
// only the parts switches Tasks by them.
func TestTasksModule(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	set := func(on map[string]bool) map[string]bool {
		_, out := e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": on, "setupDone": true})
		got := map[string]bool{}
		for _, m := range out["modules"].([]any) {
			mm := m.(map[string]any)
			got[mm["id"].(string)] = mm["enabled"].(bool)
			if p := mm["partOf"]; slices.Contains(taskParts, mm["id"].(string)) && p != "tasks" {
				t.Errorf("%s isn't marked part of tasks: %v", mm["id"], p)
			}
		}
		return got
	}
	all := func(got map[string]bool, want bool) bool {
		return got["tasks"] == want && got["todos"] == want && got["chores"] == want && got["routines"] == want
	}
	if got := set(map[string]bool{"thereabouts": true, "tasks": true}); !all(got, true) {
		t.Fatalf("tasks on: %v", got)
	}
	if got := set(map[string]bool{"thereabouts": true}); !all(got, false) {
		t.Fatalf("tasks off: %v", got)
	}
	// An older app: only To-Do.
	if got := set(map[string]bool{"thereabouts": true, "todos": true}); !all(got, true) {
		t.Fatalf("an older app's To-Do: %v", got)
	}
	// Tasks off wins over parts sent alongside it.
	if got := set(map[string]bool{"tasks": false, "chores": true}); !all(got, false) {
		t.Fatalf("tasks off with a part: %v", got)
	}
	// Stored from before Tasks: Chores alone on.
	e.app.store.mu.Lock()
	e.app.store.d.Modules = &ModuleSettings{Enabled: map[string]bool{"chores": true}, SetupDone: true}
	e.app.store.mu.Unlock()
	if !e.app.store.ModuleOn("tasks") || !e.app.store.ModuleOn("todos") || !e.app.store.ModuleOn("routines") {
		t.Fatalf("before Tasks: %v", e.app.store.Modules().Enabled)
	}
	feats := e.app.store.moduleFeatures()
	for _, want := range []string{"module:tasks", "module:todos", "module:chores", "module:routines"} {
		if !slices.Contains(feats, want) {
			t.Errorf("features lack %s: %v", want, feats)
		}
	}
}
