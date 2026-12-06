package main

import (
	"testing"
	"time"
)

// A client waiting on /api/tasks/changes hears at once when a list changes, and is told nothing
// about what changed.
func TestTaskChangesLive(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "tasks": true}, "setupDone": true})
	e.cookie = nil
	_, first := e.status("GET", "/api/tasks/changes?since=0", f.dad, nil)
	v := int64(first["v"].(float64))
	if len(first) != 1 {
		t.Fatalf("the answer says more than the version: %v", first)
	}
	got := make(chan int64, 1)
	go func() {
		_, out := e.status("GET", "/api/tasks/changes?since="+itoa(v), f.dad, nil)
		got <- int64(out["v"].(float64))
	}()
	time.Sleep(150 * time.Millisecond)
	start := time.Now()
	if st, _ := e.status("POST", "/api/lists", f.mom, map[string]any{"title": "Camp"}); st != 200 {
		t.Fatalf("make a list: %d", st)
	}
	select {
	case nv := <-got:
		if nv == v {
			t.Fatalf("no change seen")
		}
		if time.Since(start) > 3*time.Second {
			t.Fatalf("too slow: %v", time.Since(start))
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("the waiting client didn't hear of the change")
	}
}
