package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNearbyPlaces(t *testing.T) {
	refused := 0
	busy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		refused++
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer busy.Close()
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ua := r.Header.Get("User-Agent"); !strings.HasPrefix(ua, "FamLogic/") {
			t.Errorf("User-Agent: %q", ua)
		}
		w.Write([]byte(`{"elements":[
		 {"type":"node","lat":40.001,"lon":-75.0,"tags":{"name":"Corner Mart","shop":"convenience"}},
		 {"type":"way","center":{"lat":40.004,"lon":-75.0},"tags":{"name":"Gas-N-Go","amenity":"fuel"}},
		 {"type":"node","lat":40.002,"lon":-75.001,"tags":{"name":"Elm Street School","amenity":"school"}},
		 {"type":"node","lat":40.003,"lon":-75.0,"tags":{"shop":"supermarket"}}]}`))
	}))
	defer fake.Close()
	old, oldBackup := overpassURL, overpassBackup
	overpassURL, overpassBackup = busy.URL, fake.URL // the main one is busy: the backup answers
	defer func() { overpassURL, overpassBackup = old, oldBackup }()
	f := newChatFamily(t)
	if st, _ := f.e.status("GET", "/api/places/nearby?lat=40&lon=-75", f.kid, nil); st != 403 {
		t.Fatalf("a child looking around: %d", st)
	}
	st, out := f.e.status("GET", "/api/places/nearby?lat=40&lon=-75", f.mom, nil)
	if st != 200 {
		t.Fatalf("nearby: %d %v", st, out)
	}
	list := out["places"].([]any)
	if len(list) != 3 { // the unnamed shop is left out
		t.Fatalf("places: %v", list)
	}
	first := list[0].(map[string]any)
	if first["name"] != "Corner Mart" || first["kind"] != "grocery" || first["category"] != "Shops" {
		t.Fatalf("nearest: %v", first)
	}
	if st, _ := f.e.status("GET", "/api/places/nearby?lat=999&lon=0", f.mom, nil); st != 400 {
		t.Fatalf("bad coordinates: %d", st)
	}
	if refused != 1 {
		t.Fatalf("the busy server was asked %d times", refused)
	}
	// Both refuse: the error says what the map service answered.
	overpassBackup = busy.URL
	st, out = f.e.status("GET", "/api/places/nearby?lat=41&lon=-75", f.mom, nil)
	if msg, _ := out["error"].(string); st != 502 || !strings.Contains(msg, "429") {
		t.Fatalf("both busy: %d %v", st, out)
	}
}
