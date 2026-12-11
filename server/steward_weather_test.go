package main

import "testing"

// Steward's Weather Alerts only reads the asker's own watch; off says how to switch it on.
func TestStewardWeather(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.do("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"weatheralerts": true}})
	e.cookie = nil
	var mom *Member
	for _, m := range e.app.store.Members() {
		if m.ID == f.momID {
			mm := m
			mom = &mm
		}
	}
	out, _ := e.app.stewardWeather(mom, nil).(map[string]any)
	if out["watching"] != false || out["note"] == nil {
		t.Fatalf("off: %v", out)
	}
	if actionScope["weather"] != "location" {
		t.Fatal("agents need the location scope")
	}
}
