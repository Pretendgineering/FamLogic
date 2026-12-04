package main

import (
	"fmt"
	"testing"
)

func TestMatchScore(t *testing.T) {
	for _, c := range []struct {
		said, name string
		want       bool
	}{
		{"Sam", "Sam", true}, {"sam", "Sam", true}, {"Sammy", "Sam", true}, {"sam's", "Sam", true},
		{"mum", "Mom", true}, {"mother", "Mom", true}, {"grandma", "Gran", true},
		{"the coop", "Co-op", true}, {"co-op", "Main Street Co-op", true}, {"Grandmas", "Grandma's", true},
		{"Jhon", "John", true}, {"Rebeca", "Rebecca", true},
		{"Dad", "Mom", false}, {"Al", "Alice", false}, {"school", "Home", false}, {"x", "Max", false},
	} {
		if got := matchScore(c.said, c.name) > 0; got != c.want {
			t.Errorf("%q for %q: %v (score %d)", c.said, c.name, got, matchScore(c.said, c.name))
		}
	}
	// The exact one wins over a near one.
	if best, _ := bestMatches("Sam", []string{"Samantha", "Sam"}); fmt.Sprint(best) != "[1]" {
		t.Fatalf("exact: %v", best)
	}
	// Two as good: both, to ask which.
	if best, _ := bestMatches("Sam", []string{"Sam Lee", "Sam Cho"}); len(best) != 2 {
		t.Fatalf("two Sams: %v", best)
	}
}

func TestResolvePersonAndFence(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	_, adm := e.do("GET", "/api/admin/members", "", nil)
	family := adm["circles"].([]any)[0].(map[string]any)["id"].(string)
	e.cookie = nil
	for _, n := range []string{"Main Street Co-op", "School", "Swim school", "Swim club"} {
		e.status("POST", "/api/places", f.mom, map[string]any{"circleId": family, "name": n, "lat": homeLat, "lon": homeLon, "radius": 80})
	}
	mom, _ := e.app.store.MemberByID(f.momID)
	if id, how, ask := e.app.resolvePerson(mom, "mum"); id != f.momID || how == "" || ask != nil {
		t.Fatalf("mum: %q %q %v", id, how, ask)
	}
	if id, how, _ := e.app.resolvePerson(mom, "Kid"); id != f.kidID || how != "" {
		t.Fatalf("Kid: %q %q", id, how)
	}
	if id, _, _ := e.app.resolvePerson(mom, "me"); id != f.momID {
		t.Fatalf("me: %q", id)
	}
	if _, _, ask := e.app.resolvePerson(mom, "Bob"); ask == nil || ask["error"] == nil {
		t.Fatal("Bob isn't in the family")
	}
	if p, how, ask := e.app.resolveFence(mom, "the coop"); p.Name != "Main Street Co-op" || how == "" || ask != nil {
		t.Fatalf("coop: %v %q %v", p.Name, how, ask)
	}
	if _, _, ask := e.app.resolveFence(mom, "swim"); ask == nil || ask["ask"] == nil {
		t.Fatalf("swim should ask which: %v", ask)
	}
	if p, how, _ := e.app.resolveFence(mom, "school"); p.Name != "School" || how != "" {
		t.Fatalf("school: %v %q", p.Name, how)
	}
}
