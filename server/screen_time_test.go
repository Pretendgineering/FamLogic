package main

import (
	"testing"
	"time"
)

// Screen time on a kids' tablet: parents set it, the tablet reports and asks, parents answer
// and read the report; nobody else can.
func TestScreenTime(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	_, inv := e.status("POST", "/api/admin/invites", "", map[string]any{"name": "Kid tablet", "access": "display"})
	e.cookie = nil
	_, joined := e.status("POST", "/api/join", "", map[string]any{"code": inv["code"]})
	tab := joined["token"].(string)
	tabID := joined["member"].(map[string]any)["id"].(string)
	today := time.Now().Format("2006-01-02")

	allModulesOn(t, e)
	// Not a kids' tablet yet: it can't ask.
	if st, _ := e.status("POST", "/api/launcher/ask", tab, map[string]any{}); st != 403 {
		t.Fatalf("plain display asking: %d", st)
	}
	e.status("PUT", "/api/launcher/"+tabID+"/mode", f.mom, map[string]any{"mode": "kids", "forChildren": []string{f.kidID}})

	// Setting it: parents only, sensible values only.
	set := map[string]any{"dailyMinutes": 90, "appMinutes": map[string]int{"com.example.games": 30},
		"school": map[string]string{"from": "20:00", "to": "07:00"}, "weekend": map[string]string{"from": "21:30", "to": "08:00"}}
	for _, who := range []string{f.kid, f.teen, tab} {
		if st, _ := e.status("PUT", "/api/launcher/"+tabID+"/screen", who, set); st != 403 {
			t.Fatalf("not a parent setting screen time: %d", st)
		}
	}
	for _, bad := range []map[string]any{{"dailyMinutes": -1}, {"dailyMinutes": 2000}, {"school": map[string]string{"from": "25:00", "to": "07:00"}},
		{"weekend": map[string]string{"from": "07:00", "to": "07:00"}}, {"appMinutes": map[string]int{"bad pkg": 5}}} {
		if st, _ := e.status("PUT", "/api/launcher/"+tabID+"/screen", f.mom, bad); st != 400 {
			t.Fatalf("bad %v: %d", bad, st)
		}
	}
	if st, v := e.status("PUT", "/api/launcher/"+tabID+"/screen", f.mom, set); st != 200 || v["screen"].(map[string]any)["dailyMinutes"].(float64) != 90 {
		t.Fatalf("setting: %d %v", st, v)
	}
	// The tablet reads it.
	_, v := e.status("GET", "/api/launcher/apps", tab, nil)
	sc := v["screen"].(map[string]any)
	if sc["appMinutes"].(map[string]any)["com.example.games"].(float64) != 30 || sc["school"].(map[string]any)["from"] != "20:00" {
		t.Fatalf("tablet reading: %v", sc)
	}
	// Removing an app's limit and the weekend bedtime.
	e.status("PUT", "/api/launcher/"+tabID+"/screen", f.dad, map[string]any{"appMinutes": map[string]int{"com.example.games": 0}, "noWeekend": true})
	_, v = e.status("GET", "/api/launcher/apps", tab, nil)
	sc = v["screen"].(map[string]any)
	if len(sc["appMinutes"].(map[string]any)) != 0 || sc["weekend"] != nil || sc["dailyMinutes"].(float64) != 90 {
		t.Fatalf("removing: %v", sc)
	}

	// Usage: only the display itself, only near today.
	use := map[string]any{"day": today, "minutes": map[string]int{"com.example.games": 42, "com.example.paint": 10}, "labels": map[string]string{"com.example.games": "Games"}}
	if st, _ := e.status("PUT", "/api/launcher/usage", f.mom, use); st != 403 {
		t.Fatalf("a person reporting usage: %d", st)
	}
	if st, _ := e.status("PUT", "/api/launcher/usage", tab, map[string]any{"day": "2001-01-01", "minutes": map[string]int{}}); st != 400 {
		t.Fatalf("an old day: %d", st)
	}
	if st, _ := e.status("PUT", "/api/launcher/usage", tab, use); st != 200 {
		t.Fatalf("reporting: %d", st)
	}

	// Asking: one question at a time; the parents hear about it.
	_, ask := e.status("POST", "/api/launcher/ask", tab, map[string]any{"pkg": "com.example.games", "label": "Games"})
	askID := ask["ask"].(map[string]any)["id"].(string)
	if _, again := e.status("POST", "/api/launcher/ask", tab, map[string]any{}); again["alreadyAsked"] != true {
		t.Fatalf("second ask: %v", again)
	}
	_, ev := e.do("GET", "/api/members?since=0", f.mom, nil)
	if !hasNotice(ev, "More screen time?") {
		t.Fatalf("mom not told: %v", ev["events"])
	}
	_, ev = e.do("GET", "/api/members?since=0", f.kid, nil)
	if hasNotice(ev, "More screen time?") {
		t.Fatal("the child was told")
	}
	// Answering: parents only, the set amounts only, once.
	if st, _ := e.status("POST", "/api/launcher/"+tabID+"/asks/"+askID, f.teen, map[string]any{"minutes": 30}); st != 403 {
		t.Fatalf("child answering: %d", st)
	}
	if st, _ := e.status("POST", "/api/launcher/"+tabID+"/asks/"+askID, f.mom, map[string]any{"minutes": 45}); st != 400 {
		t.Fatalf("odd amount: %d", st)
	}
	if st, _ := e.status("POST", "/api/launcher/"+tabID+"/asks/"+askID, f.mom, map[string]any{"minutes": 30}); st != 200 {
		t.Fatalf("answering: %d", st)
	}
	if st, _ := e.status("POST", "/api/launcher/"+tabID+"/asks/"+askID, f.dad, map[string]any{"minutes": 0}); st != 409 {
		t.Fatalf("answering twice: %d", st)
	}
	_, v = e.status("GET", "/api/launcher/apps", tab, nil)
	if v["screen"].(map[string]any)["extra"].(map[string]any)[today].(float64) != 30 {
		t.Fatalf("extra time: %v", v["screen"])
	}

	// The report: parents only.
	for _, who := range []string{f.kid, f.teen, tab} {
		if st, _ := e.status("GET", "/api/launcher/screen-report", who, nil); st != 403 {
			t.Fatalf("report for a non-parent: %d", st)
		}
	}
	_, rep := e.status("GET", "/api/launcher/screen-report", f.dad, nil)
	tabs := rep["tablets"].([]any)
	if len(tabs) != 1 {
		t.Fatalf("report: %v", rep)
	}
	days := tabs[0].(map[string]any)["days"].([]any)
	d0 := days[0].(map[string]any)
	if d0["total"].(float64) != 52 || d0["extra"].(float64) != 30 || d0["apps"].([]any)[0].(map[string]any)["label"] != "Games" {
		t.Fatalf("report day: %v", d0)
	}
}

func hasNotice(ev map[string]any, title string) bool {
	list, _ := ev["events"].([]any)
	for _, x := range list {
		if m := x.(map[string]any); m["type"] == "notice" && m["name"] == title {
			return true
		}
	}
	return false
}

// Minutes, extra time and questions go after 30 days.
func TestScreenPrune(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.Local)
	st := &ScreenTime{Usage: map[string]map[string]int{"2026-11-10": {"a.b": 1}, "2026-11-11": {"a.b": 2}, "2026-12-11": {"a.b": 3}},
		Extra: map[string]int{"2026-11-01": 15, "2026-12-11": 30}, Asks: []TimeAsk{{ID: "old", Day: "2026-10-01"}, {ID: "new", Day: "2026-12-11"}}}
	pruneScreen(st, now)
	if len(st.Usage) != 2 || st.Usage["2026-11-10"] != nil || len(st.Extra) != 1 || len(st.Asks) != 1 || st.Asks[0].ID != "new" {
		t.Fatalf("pruned: %+v", st)
	}
	if !nearToday("2026-12-10", now) || nearToday("2026-12-08", now) || nearToday("12/11/2026", now) {
		t.Fatal("nearToday")
	}
}

// The console's main admin (the admin password, not linked to anyone) manages displays too. A 401
// here would send the console back to its login page.
func TestMainAdminManagesDisplays(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	allModulesOn(t, e)
	e.cookie = f.owner
	_, inv := e.status("POST", "/api/admin/invites", "", map[string]any{"name": "Kid tablet", "access": "display"})
	_, joined := e.status("POST", "/api/join", "", map[string]any{"code": inv["code"]})
	id := joined["member"].(map[string]any)["id"].(string)
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{"GET", "/api/launcher", nil},
		{"GET", "/api/launcher/screen-report", nil},
		{"GET", "/api/display/access", nil},
		{"GET", "/api/launcher/" + id + "/apps", nil},
		{"PUT", "/api/launcher/" + id + "/mode", map[string]any{"mode": "kids", "forChildren": []string{f.kidID}}},
		{"PUT", "/api/launcher/" + id + "/screen", map[string]any{"dailyMinutes": 60}},
		{"PUT", "/api/display/access/" + id, map[string]any{"levels": map[string]string{"meals": "view"}}},
		{"POST", "/api/launcher/" + id + "/reset", nil},
	} {
		if st, out := e.status(c.method, c.path, "", c.body); st != 200 && st != 204 {
			t.Errorf("%s %s: %d %v", c.method, c.path, st, out)
		}
	}
	e.cookie = nil
	if st, _ := e.status("GET", "/api/launcher/screen-report", "", nil); st != 401 {
		t.Errorf("not signed in: %d", st)
	}
}
