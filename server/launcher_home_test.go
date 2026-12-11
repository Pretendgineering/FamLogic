package main

import (
	"fmt"
	"testing"
)

// A grown-up arranges a display's home row from the web: order kept, others moved off, limits.
func TestLauncherHomeRow(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	_, inv := e.status("POST", "/api/admin/invites", "", map[string]any{"name": "Den TV", "access": "display"})
	e.cookie = nil
	_, joined := e.status("POST", "/api/join", "", map[string]any{"code": inv["code"]})
	tv := joined["token"].(string)
	tvID := joined["member"].(map[string]any)["id"].(string)
	apps := []map[string]string{}
	for i := 1; i <= 8; i++ {
		apps = append(apps, map[string]string{"pkg": fmt.Sprintf("com.example.app%d", i), "label": fmt.Sprintf("App %d", i)})
	}
	e.status("PUT", "/api/launcher/apps", tv, map[string]any{"installed": apps,
		"seed": map[string]string{"com.example.app1": "home", "com.example.app2": "home"}})
	path := "/api/launcher/" + tvID + "/apps"

	// The display itself can't arrange it, even with places it may set.
	if st, _ := e.status("PUT", "/api/launcher/apps", tv, map[string]any{"home": []string{"com.example.app3"}}); st != 403 {
		t.Fatalf("display arranging its own home row: %d", st)
	}
	if st, _ := e.status("PUT", path, f.kid, map[string]any{"home": []string{"com.example.app3"}}); st != 403 {
		t.Fatalf("child arranging: %d", st)
	}
	for _, bad := range [][]string{{"x y"}, {"com.example.app1", "com.example.app1"},
		{"com.example.app1", "com.example.app2", "com.example.app3", "com.example.app4", "com.example.app5", "com.example.app6", "com.example.app7"}} {
		if st, _ := e.status("PUT", path, f.dad, map[string]any{"home": bad}); st != 400 {
			t.Fatalf("bad home row %v: %d", bad, st)
		}
	}
	st, v := e.status("PUT", path, f.dad, map[string]any{"home": []string{"com.example.app3", "com.example.app1"}})
	if st != 200 || fmt.Sprint(v["home"]) != "[com.example.app3 com.example.app1]" || v["homeSet"] != true {
		t.Fatalf("arranging: %d %v", st, v)
	}
	places := v["places"].(map[string]any)
	if places["com.example.app3"] != "home" || places["com.example.app2"] != nil {
		t.Fatalf("places after arranging: %v", places)
	}
	// Placing an app on the row adds it at the end; hiding one takes it off.
	_, v = e.status("PUT", path, f.dad, map[string]any{"places": map[string]string{"com.example.app5": "home", "com.example.app3": "hidden"}})
	if fmt.Sprint(v["home"]) != "[com.example.app1 com.example.app5]" {
		t.Fatalf("row after places: %v", v["home"])
	}
	// The display reads the same order.
	if _, v := e.status("GET", "/api/launcher/apps", tv, nil); fmt.Sprint(v["home"]) != "[com.example.app1 com.example.app5]" {
		t.Fatalf("display's view: %v", v["home"])
	}
}
