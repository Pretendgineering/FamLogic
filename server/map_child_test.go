package main

import (
	"slices"
	"testing"
	"time"
)

// With Map off for one child: they see nobody's whereabouts, but the family still sees theirs,
// and an SOS works both ways.
func TestMapOffForAChild(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	allModulesOn(t, e)
	if _, err := e.app.store.SetKidSettings(f.teenID, "", map[string]string{"thereabouts": LevelOff}, map[string]bool{"sos": false}, nil); err != nil {
		t.Fatal(err)
	}
	must := func(method, path, token string, body any) map[string]any {
		t.Helper()
		st, out := e.status(method, path, token, body)
		if st >= 300 {
			t.Fatalf("%s %s: %d %v", method, path, st, out)
		}
		return out
	}
	circle := must("GET", "/api/members", f.mom, nil)["circles"].([]any)[0].(map[string]any)["id"]
	must("POST", "/api/places", f.mom, map[string]any{"circleId": circle, "name": "Library", "lat": 40.0, "lon": -75.0, "radius": 150})
	now := time.Now().UnixMilli()
	for i, lat := range []float64{40.2, 40.1, 40.0, 40.0, 40.0} {
		for _, who := range []string{f.mom, f.teen} {
			must("POST", "/api/location", who, map[string]any{"lat": lat, "lon": -75.0, "accuracy": 5, "battery": 80, "time": now - int64(5-i)*600_000})
		}
	}
	stay(e.app.store, f.momID, time.Hour)
	stay(e.app.store, f.teenID, time.Hour)
	// What someone sees of another: whether there's a location, and the alerts about them.
	sees := func(token, who string) (bool, []string) {
		got := must("GET", "/api/members?since=0", token, nil)
		where, alerts := false, []string{}
		for _, x := range got["members"].([]any) {
			if m := x.(map[string]any); m["id"] == who {
				where = m["loc"] != nil
			}
		}
		for _, x := range got["events"].([]any) {
			if ev := x.(map[string]any); ev["memberId"] == who {
				alerts = append(alerts, ev["type"].(string))
			}
		}
		return where, alerts
	}
	if where, alerts := sees(f.mom, f.teenID); !where || !slices.Contains(alerts, EventArrived) {
		t.Errorf("Mom sees the child: location %v, alerts %v", where, alerts)
	}
	if where, _ := sees(f.teen, f.teenID); !where {
		t.Error("the child doesn't see their own location")
	}
	if where, alerts := sees(f.dad, f.momID); !where || !slices.Contains(alerts, EventArrived) {
		t.Errorf("Dad sees Mom: location %v, alerts %v", where, alerts)
	}
	if where, alerts := sees(f.teen, f.momID); where || len(alerts) != 0 {
		t.Errorf("with Map off the child sees Mom: location %v, alerts %v", where, alerts)
	}
	// Weather Alerts doesn't tell them either.
	if people := must("GET", "/api/weather/alerts", f.teen, nil)["people"].([]any); len(people) != 0 {
		t.Errorf("they could watch the weather where %v are", people)
	}
	if st, _ := e.status("PUT", "/api/weather/alerts", f.teen, map[string]any{"on": true, "level": "warnings", "people": []string{f.momID}}); st != 403 {
		t.Errorf("watching the weather where Mom is: %d", st)
	}

	// Their SOS gets through, button switched off or not, with where they are.
	must("POST", "/api/sos", f.teen, map[string]any{"loc": map[string]any{"lat": 41.0, "lon": -75.0, "accuracy": 5}})
	if where, alerts := sees(f.mom, f.teenID); !where || !slices.Contains(alerts, EventSOS) {
		t.Errorf("the child's SOS: location %v, alerts %v", where, alerts)
	}
	must("POST", "/api/sos/end", f.teen, nil)
	// And they see where someone is who sends one.
	must("POST", "/api/sos", f.mom, map[string]any{"loc": map[string]any{"lat": 41.0, "lon": -75.0, "accuracy": 5}})
	if where, alerts := sees(f.teen, f.momID); !where || !slices.Contains(alerts, EventSOS) {
		t.Errorf("Mom's SOS, to the child: location %v, alerts %v", where, alerts)
	}
}
