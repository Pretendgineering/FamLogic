package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A made-up weather service: points north of 50° are "not covered"; 40.00,-75.00 has a
// warning, an advisory and an update replacing an older warning; 40.10,-75.00 shares the
// warning (so it's listed once, for both places).
func fakeNWS(t *testing.T, asked *atomic.Int32, seen *[]string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		*seen = append(*seen, r.URL.String())
		if ua := r.Header.Get("User-Agent"); !strings.HasPrefix(ua, "FamLogic/") {
			t.Errorf("User-Agent: %q", ua)
		}
		var lat, lon float64
		pt := r.URL.Query().Get("point")
		if strings.HasPrefix(r.URL.Path, "/points/") {
			pt = strings.TrimPrefix(r.URL.Path, "/points/")
		}
		fmt.Sscanf(pt, "%f,%f", &lat, &lon)
		if lat > 50 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/points/") {
			w.Write([]byte(`{}`))
			return
		}
		feature := func(id, event, sev, msg string, refs ...string) string {
			rs := []string{}
			for _, r := range refs {
				rs = append(rs, fmt.Sprintf(`{"identifier":%q}`, r))
			}
			return fmt.Sprintf(`{"properties":{"id":%q,"event":%q,"severity":%q,"messageType":%q,"headline":"h","areaDesc":"Test County","senderName":"NWS Test","sent":"2026-12-10T10:00:00Z","expires":"2026-12-10T20:00:00Z","instruction":"Move to an interior room.","references":[%s]}}`, id, event, sev, msg, strings.Join(rs, ","))
		}
		var fs []string
		switch pt {
		case "40.00,-75.00":
			fs = []string{
				feature("urn:w1", "Winter Storm Warning", "Severe", "Alert"),
				feature("urn:w2", "Winter Storm Warning", "Severe", "Update", "urn:w0"),
				feature("urn:w0", "Winter Storm Warning", "Severe", "Alert"),
				feature("urn:a1", "Wind Advisory", "Minor", "Alert"),
				feature("urn:c1", "Flood Warning", "Moderate", "Cancel"),
			}
		case "40.10,-75.00":
			fs = []string{feature("urn:w1", "Winter Storm Warning", "Severe", "Alert")}
		}
		fmt.Fprintf(w, `{"features":[%s]}`, strings.Join(fs, ","))
	}))
}

func TestWeatherAlerts(t *testing.T) {
	var asked atomic.Int32
	var seen []string
	fake := fakeNWS(t, &asked, &seen)
	defer fake.Close()
	old := nwsBase
	nwsBase = fake.URL
	defer func() { nwsBase = old }()
	weather.mu.Lock()
	weather.points = map[string]*nwsPoint{}
	weather.mu.Unlock()

	f := newChatFamily(t)
	e := f.e
	// Off until the family switches it on.
	if st, _ := e.status("GET", "/api/weather/alerts", f.mom, nil); st != 403 {
		t.Fatalf("module off: %d", st)
	}
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "weatheralerts": true}, "setupDone": true})
	_, adm := e.do("GET", "/api/admin/members", "", nil)
	family := adm["circles"].([]any)[0].(map[string]any)["id"].(string)
	e.cookie = nil
	// Made-up locations: Mom at 40.001,-75.002; Dad at 40.1,-75; a fence "Home" at 40,-75.
	now := time.Now().UnixMilli()
	e.app.store.UpdateLocation(f.momID, Location{Lat: 40.001, Lon: -75.002, Time: now})
	e.app.store.UpdateLocation(f.dadID, Location{Lat: 40.1, Lon: -75.0, Time: now})
	e.app.store.UpdateLocation(f.teenID, Location{Lat: 60, Lon: 10, Time: now})
	st, pl := e.status("POST", "/api/places", f.mom, map[string]any{"circleId": family, "name": "Home", "lat": 40.0, "lon": -75.0, "radius": 100})
	if st != 200 && st != 201 {
		t.Fatalf("place: %d %v", st, pl)
	}
	home := pl["id"].(string)

	st, out := e.status("GET", "/api/weather/alerts", f.mom, nil)
	if st != 200 || out["watch"].(map[string]any)["on"] != false || out["alerts"] != nil {
		t.Fatalf("before switching on: %d %v", st, out)
	}
	if asked.Load() != 0 {
		t.Fatal("asked the weather service before anyone switched alerts on")
	}
	// A younger child can't use it (it's off for them by default), and nor can a display.
	if st, _ := e.status("GET", "/api/weather/alerts", f.kid, nil); st != 403 {
		t.Fatalf("younger child: %d", st)
	}

	watch := map[string]any{"on": true, "here": true, "places": []string{home}, "people": []string{f.dadID}, "level": "warnings", "notify": true}
	st, out = e.status("PUT", "/api/weather/alerts", f.mom, watch)
	if st != 200 {
		t.Fatalf("watch: %d %v", st, out)
	}
	alerts := out["alerts"].([]any)
	if len(alerts) != 2 { // w1 and w2 (w0 is replaced, the advisory is filtered, the cancel dropped)
		t.Fatalf("alerts: %v", alerts)
	}
	ids := map[string]map[string]any{}
	for _, a := range alerts {
		m := a.(map[string]any)
		ids[m["id"].(string)] = m
	}
	if ids["urn:w0"] != nil || ids["urn:w2"] == nil {
		t.Fatalf("an update replaces what it references: %v", ids)
	}
	w1 := ids["urn:w1"]
	if fmt.Sprint(w1["for"]) != "[Where you are Home Dad]" || w1["instruction"] != "Move to an interior room." || w1["sender"] != "NWS Test" {
		t.Fatalf("shared alert: %v", w1)
	}
	// Mom and Home round to the same point: asked once for it.
	for _, u := range seen {
		if strings.Contains(u, "40.001") || strings.Contains(u, "-75.002") {
			t.Fatalf("sent an unrounded location: %s", u)
		}
	}
	// Everything, advisories included.
	watch["level"] = "advisories"
	_, out = e.status("PUT", "/api/weather/alerts", f.mom, watch)
	if n := len(out["alerts"].([]any)); n != 3 {
		t.Fatalf("with advisories: %d", n)
	}

	// Someone who doesn't share their location with you can't be watched…
	e.app.store.UpdateMember(f.dadID, MemberPatch{Paused: ptr(true)})
	if st, _ := e.status("PUT", "/api/weather/alerts", f.mom, watch); st != 403 {
		t.Fatalf("watching someone paused: %d", st)
	}
	// …and if they pause later, they're left out (no place for them) until they share again.
	_, out = e.status("GET", "/api/weather/alerts", f.mom, nil)
	for _, sp := range out["spots"].([]any) {
		m := sp.(map[string]any)
		if m["kind"] == "person" && m["status"] != "unavailable" {
			t.Fatalf("a paused person is still watched: %v", m)
		}
	}
	for _, a := range out["alerts"].([]any) {
		if strings.Contains(fmt.Sprint(a.(map[string]any)["for"]), "Dad") {
			t.Fatalf("alert still lists a paused person: %v", a)
		}
	}
	e.app.store.UpdateMember(f.dadID, MemberPatch{Paused: ptr(false)})
	e.app.store.UpdateLocation(f.dadID, Location{Lat: 40.1, Lon: -75.0, Time: time.Now().UnixMilli()})

	// Outside the US: said plainly, not "all clear".
	st, out = e.status("PUT", "/api/weather/alerts", f.teen, map[string]any{"on": true, "here": true})
	if st != 200 || out["spots"].([]any)[0].(map[string]any)["status"] != "outside" {
		t.Fatalf("outside coverage: %d %v", st, out)
	}

	// Notifications: once per alert, an update of one already told isn't told again, nothing
	// names Dad or a place beyond your own fence.
	watch["level"] = "warnings"
	watch["people"] = []string{f.dadID}
	if st, out := e.status("PUT", "/api/weather/alerts", f.mom, watch); st != 200 {
		t.Fatalf("rewatch: %d %v", st, out)
	}
	notices := func() []Event {
		var out []Event
		evs, _ := e.app.store.EventsFor(f.momID, 0)
		for _, ev := range evs {
			if ev.Type == "notice" && strings.HasPrefix(ev.Name, "⚠️") {
				out = append(out, ev)
			}
		}
		return out
	}
	e.app.checkWeather(time.Date(2026, 12, 10, 12, 0, 0, 0, time.Local))
	got := notices()
	if len(got) != 2 {
		t.Fatalf("notified %d: %v", len(got), got)
	}
	for _, ev := range got {
		if strings.Contains(ev.Note, "Dad") || strings.Contains(ev.Note, "40.") {
			t.Fatalf("notification gives away where someone is: %q", ev.Note)
		}
		if !strings.Contains(ev.Note, "where you are") && !strings.Contains(ev.Note, "Where you are") {
			t.Fatalf("notification: %q", ev.Note)
		}
	}
	e.app.checkWeather(time.Date(2026, 12, 10, 12, 5, 0, 0, time.Local))
	if n := len(notices()); n != 2 {
		t.Fatalf("notified again: %d", n)
	}
	if m, _ := e.app.store.MemberByID(f.teenID); m.WeatherAlerts == nil || m.WeatherAlerts.Notify {
		t.Fatalf("the teen didn't ask for notifications: %+v", m.WeatherAlerts)
	}
}

func TestWeatherQuietHours(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 12, 10, h, m, 0, 0, time.Local) }
	for _, c := range []struct {
		from, to string
		t        time.Time
		want     bool
	}{
		{"22:00", "07:00", at(23, 0), true},
		{"22:00", "07:00", at(6, 59), true},
		{"22:00", "07:00", at(7, 0), false},
		{"22:00", "07:00", at(12, 0), false},
		{"13:00", "14:00", at(13, 30), true},
		{"", "07:00", at(3, 0), false},
	} {
		if got := inQuiet(c.from, c.to, c.t); got != c.want {
			t.Errorf("%s-%s at %s: %v", c.from, c.to, c.t.Format("15:04"), got)
		}
	}
	if alertKind("Tornado Warning") != "warning" || alertKind("Flood Watch") != "watch" || alertKind("Special Weather Statement") != "statement" || alertKind("Civil Emergency Message") != "warning" {
		t.Fatal("kinds")
	}
}
