package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestNearbyPlaces(t *testing.T) {
	var refused atomic.Int32
	busy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		refused.Add(1)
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
	if n := refused.Load(); n > 1 { // asked at once with the backup (it may not have been reached yet)
		t.Fatalf("the busy server was asked %d times", n)
	}
	// A server that answers 200 with a web page, or gives up part way, doesn't count: the
	// backup is asked, and if it's no better the error says so plainly (no coordinates).
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<html><body>Too busy, are you a robot?</body></html>"))
	}))
	defer page.Close()
	gaveUp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"elements":[],"remark":"runtime error: Query timed out in \"query\" at line 1 after 21 seconds."}`))
	}))
	defer gaveUp.Close()
	overpassURL, overpassBackup = page.URL, fake.URL
	if st, out := f.e.status("GET", "/api/places/nearby?lat=42&lon=-75", f.mom, nil); st != 200 || len(out["places"].([]any)) != 3 {
		t.Fatalf("page then backup: %d %v", st, out)
	}
	overpassURL, overpassBackup = gaveUp.URL, page.URL
	st, out = f.e.status("GET", "/api/places/nearby?lat=43&lon=-75", f.mom, nil)
	if msg, _ := out["error"].(string); st != 502 || !strings.Contains(msg, "busy") || strings.Contains(msg, "odd") || strings.Contains(msg, "43") {
		t.Fatalf("both bad: %d %v", st, out)
	}
	overpassURL = busy.URL
	// Both refuse: the error says what the map service answered.
	overpassBackup = busy.URL
	st, out = f.e.status("GET", "/api/places/nearby?lat=41&lon=-75", f.mom, nil)
	if msg, _ := out["error"].(string); st != 502 || !strings.Contains(msg, "429") {
		t.Fatalf("both busy: %d %v", st, out)
	}
}

// The main map server is slow (it would take longer than a phone waits): the backup, asked
// at the same time, answers at once; and when both are slow, it gives up in time, plainly.
func TestNearbySlowServer(t *testing.T) {
	stop := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-stop:
		case <-r.Context().Done():
		}
	}))
	defer slow.Close()
	defer close(stop)
	fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"elements":[{"type":"node","lat":40.001,"lon":-75.0,"tags":{"name":"Corner Mart","shop":"convenience"}}]}`))
	}))
	defer fast.Close()
	old, oldBackup, oldWait := overpassURL, overpassBackup, overpassWait
	defer func() { overpassURL, overpassBackup, overpassWait = old, oldBackup, oldWait }()
	overpassURL, overpassBackup, overpassWait = slow.URL, fast.URL, 2*time.Second
	start := time.Now()
	a, err := overpassAsk("q")
	if err != nil || len(a.Elements) != 1 || time.Since(start) > time.Second {
		t.Fatalf("backup: %v %v after %v", a, err, time.Since(start))
	}
	overpassBackup = slow.URL
	start = time.Now()
	if _, err := overpassAsk("q"); err == nil || !strings.Contains(err.Error(), "slow") || time.Since(start) > 3*time.Second {
		t.Fatalf("both slow: %v after %v", err, time.Since(start))
	}
}
