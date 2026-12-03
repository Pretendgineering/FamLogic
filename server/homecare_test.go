package main

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestHomeCare(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.do("POST", "/api/admin/login", "", map[string]string{"password": "correct horse"})
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "chores": true, "calendar": true, "homestead": true}, "setupDone": true})

	if st, _ := e.status("PUT", "/api/home", f.kid, map[string]any{"features": []string{"smoke"}}); st != 403 {
		t.Fatalf("children don't set up the home: %d", st)
	}
	st, res := e.status("PUT", "/api/home", f.mom, map[string]any{"tenure": "own", "features": []string{"smoke", "hvac", "nonsense"}, "bins": "thu", "recycling": "thu", "recyclingEvery": "2 weeks",
		"lastDone": map[string]string{"furnace-filter": "2026-10-01"}})
	if st != 200 {
		t.Fatalf("set: %d %v", st, res)
	}
	prof := res["profile"].(map[string]any)
	if len(prof["features"].([]any)) != 2 {
		t.Fatalf("unknown features dropped: %v", prof)
	}
	jobs := func() map[string]map[string]any {
		_, ch := e.status("GET", "/api/chores", f.mom, nil)
		out := map[string]map[string]any{}
		for _, c := range ch["chores"].([]any) {
			cm := c.(map[string]any)
			if src, _ := cm["source"].(string); strings.HasPrefix(src, "home:") {
				out[src] = cm
			}
		}
		return out
	}
	j := jobs()
	// smoke: 2 jobs, hvac: 2, bins, recycling
	if len(j) != 6 {
		t.Fatalf("home chores: %v", j)
	}
	if j["home:furnace-filter"]["due"] != "2027-01-01" || j["home:furnace-filter"]["for"] != "Home" || len(j["home:furnace-filter"]["who"].([]any)) != 0 {
		t.Fatalf("furnace filter: %v", j["home:furnace-filter"])
	}
	if j["home:bins"]["every"] != "thu" || j["home:recycling"]["every"] != "2 weeks" {
		t.Fatalf("bins: %v %v", j["home:bins"], j["home:recycling"])
	}
	events := func() []string {
		_, ev := e.status("GET", "/api/events", f.mom, nil) // today and the next 30 days
		var out []string
		for _, x := range ev["events"].([]any) {
			out = append(out, x.(map[string]any)["title"].(string))
		}
		return out
	}
	if ev := events(); !slices.Contains(ev, "Trash day") || !slices.Contains(ev, "Recycling day") {
		t.Fatalf("bin days on the calendar: %v", ev)
	}
	// Untick hvac, move bins to Monday, stop recycling: chores and events follow.
	e.status("PUT", "/api/home", f.mom, map[string]any{"features": []string{"smoke"}, "bins": "mon"})
	j = jobs()
	if _, ok := j["home:furnace-filter"]; ok || len(j) != 3 || j["home:bins"]["every"] != "mon" {
		t.Fatalf("after changes: %v", j)
	}
	if ev := events(); slices.Contains(ev, "Recycling day") {
		t.Fatalf("recycling should be gone: %v", ev)
	}
	// Saving again changes nothing (no duplicates).
	e.status("PUT", "/api/home", f.mom, map[string]any{"features": []string{"smoke"}, "bins": "mon"})
	if len(jobs()) != 3 {
		t.Fatal("duplicates")
	}
	// The reminders: out the evening before (Sunday for a Monday pickup), back in on the day.
	e.status("PUT", "/api/home", f.mom, map[string]any{"features": []string{"smoke"}, "bins": "mon", "binsOut": true, "binsIn": true})
	j = jobs()
	if _, ok := j["home:bins"]; ok {
		t.Fatalf("the trash-day chore makes way for the reminders: %v", j)
	}
	out, in := j["home:bins-out"], j["home:bins-in"]
	if out == nil || in == nil || out["title"] != "Take the trash out" || out["every"] != "sun" || out["when"] != "evening" || in["every"] != "mon" || in["when"] != "evening" {
		t.Fatalf("reminders: %v %v", out, in)
	}
	if d, _ := time.Parse(dayLayout, out["due"].(string)); d.Weekday() != time.Sunday {
		t.Fatalf("out the evening before: %v", out["due"])
	}
	if ev := events(); !slices.Contains(ev, "Trash day") {
		t.Fatalf("trash day stays on the calendar: %v", ev)
	}
	// Off again: back to the one chore.
	e.status("PUT", "/api/home", f.mom, map[string]any{"features": []string{"smoke"}, "bins": "mon"})
	j = jobs()
	if _, ok := j["home:bins"]; !ok || j["home:bins-out"] != nil || j["home:bins-in"] != nil {
		t.Fatalf("reminders off: %v", j)
	}
}

func TestHomeCareProperties(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.do("POST", "/api/admin/login", "", map[string]string{"password": "correct horse"})
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "chores": true, "calendar": true, "homestead": true}, "setupDone": true})
	sources := func() map[string]map[string]any {
		_, ch := e.status("GET", "/api/chores", f.mom, nil)
		out := map[string]map[string]any{}
		for _, c := range ch["chores"].([]any) {
			cm := c.(map[string]any)
			if src, _ := cm["source"].(string); strings.HasPrefix(src, "home") {
				out[src] = cm
			}
		}
		return out
	}
	// The family's home, with a frequency changed and a job of their own.
	if st, res := e.status("PUT", "/api/home", f.mom, map[string]any{"features": []string{"gutters"}, "every": map[string]string{"gutters-clean": "3 months"},
		"custom": []map[string]string{{"title": "Bleed the radiators", "every": "12 months"}}}); st != 200 {
		t.Fatalf("set home: %d %v", st, res)
	}
	s := sources()
	if s["home:gutters-clean"]["every"] != "3 months" || s["home:custom-bleed-the-radiators"] == nil {
		t.Fatalf("home chores: %v", s)
	}
	// A second property: its own chores, for its name.
	st, made := e.status("POST", "/api/home/properties", f.mom, map[string]any{"name": "Gran's flat", "kind": "apartment"})
	if st != 200 {
		t.Fatalf("add property: %d %v", st, made)
	}
	id := made["id"].(string)
	if st, res := e.status("PUT", "/api/home?property="+id, f.mom, map[string]any{"features": []string{"smoke"}}); st != 200 {
		t.Fatalf("set flat: %d %v", st, res)
	}
	s = sources()
	c := s["home/"+id+":smoke-test"]
	if c == nil || c["for"] != "Gran's flat" {
		t.Fatalf("flat chores: %v", s)
	}
	if s["home:gutters-clean"] == nil {
		t.Fatal("the flat's save retired the home's chores")
	}
	_, res := e.status("GET", "/api/home", f.mom, nil)
	if len(res["properties"].([]any)) != 2 {
		t.Fatalf("properties: %v", res["properties"])
	}
	// Removing it retires its chores, and leaves the home's.
	if st, _ := e.status("DELETE", "/api/home/properties/"+id, f.mom, nil); st != 204 {
		t.Fatalf("delete: %d", st)
	}
	s = sources()
	if s["home/"+id+":smoke-test"] != nil || s["home:gutters-clean"] == nil {
		t.Fatalf("after delete: %v", s)
	}
	if st, _ := e.status("DELETE", "/api/home/properties/home", f.mom, nil); st != 400 {
		t.Fatalf("the home itself: %d", st)
	}
}

func TestHomeCareNeverAndStart(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.do("POST", "/api/admin/login", "", map[string]string{"password": "correct horse"})
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "chores": true, "calendar": true, "homestead": true}, "setupDone": true})
	homeJobs := func() map[string]map[string]any {
		_, ch := e.status("GET", "/api/chores", f.mom, nil)
		out := map[string]map[string]any{}
		for _, c := range ch["chores"].([]any) {
			cm := c.(map[string]any)
			if src, _ := cm["source"].(string); strings.HasPrefix(src, "home:") {
				out[src] = cm
			}
		}
		return out
	}
	// Smoke alarms has two jobs: one never, the other starting on a chosen day.
	st, res := e.status("PUT", "/api/home", f.mom, map[string]any{"features": []string{"smoke"},
		"every":   map[string]string{"smoke-test": "never"},
		"startOn": map[string]string{"smoke-batteries": "2027-03-05"}})
	if st != 200 {
		t.Fatalf("set: %d %v", st, res)
	}
	j := homeJobs()
	if _, ok := j["home:smoke-test"]; ok {
		t.Fatalf("a job set to never should not be a chore: %v", j)
	}
	if j["home:smoke-batteries"]["due"] != "2027-03-05" {
		t.Fatalf("start date: %v", j["home:smoke-batteries"])
	}
}
