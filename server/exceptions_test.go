package main

import (
	"maps"
	"slices"
	"testing"
)

// permissionIn finds one permission in the answer.
func permissionIn(t *testing.T, got map[string]any, area, action string) map[string]any {
	t.Helper()
	for _, a := range got["areas"].([]any) {
		if a := a.(map[string]any); a["id"] == area {
			for _, p := range a["permissions"].([]any) {
				if p := p.(map[string]any); p["action"] == action {
					return p
				}
			}
		}
	}
	t.Fatalf("no %s/%s in %v", area, action, got)
	return nil
}

func TestExceptions(t *testing.T) {
	t.Parallel()
	f := newChatFamily(t)
	allModulesOn(t, f.e)
	e := f.e
	as := func(token, method, path string, body any) (int, map[string]any) {
		t.Helper()
		e.cookie = nil
		if token == "" {
			e.cookie = f.owner
		}
		st, out := e.status(method, path, token, body)
		e.cookie = nil
		return st, out
	}
	admin := func(id string) string { return "/api/admin/members/" + id + "/permissions" }
	parent := func(id string) string { return "/api/members/" + id + "/permissions" }
	set := func(kv ...string) map[string]any {
		m := map[string]string{}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return map[string]any{"set": m}
	}
	must := func(st int, out map[string]any) map[string]any {
		t.Helper()
		if st != 200 {
			t.Fatalf("%d %v", st, out)
		}
		return out
	}
	is := func(got map[string]any, area, action string, allowed, usual bool, how string) {
		t.Helper()
		p := permissionIn(t, got, area, action)
		was, _ := p["set"].(string)
		if p["allowed"] != allowed || p["usual"] != usual || was != how {
			t.Errorf("%s/%s: %v, want allowed %v, usual %v, set %q", area, action, p, allowed, usual, how)
		}
	}

	// A grown-up: an admin sets it, the routes follow it, and clearing it puts it back.
	got := must(as("", "GET", admin(f.dadID), nil))
	is(got, "meals", "edit_plan", true, true, "")
	got = must(as("", "PUT", admin(f.dadID), set("chat/view", "deny", "profiles/edit_children", "deny", "garage/view", "deny")))
	is(got, "chat", "view", false, true, "deny")
	is(got, "chat", "send", false, true, "") // it needs the chat open
	if st, _ := as(f.dad, "GET", "/api/chat", nil); st != 403 {
		t.Errorf("Dad still reads chats: %d", st)
	}
	if st, _ := as(f.mom, "GET", "/api/chat", nil); st != 200 {
		t.Errorf("Mom's went too: %d", st)
	}
	_, mine := as(f.dad, "GET", "/api/members?since=0", nil)
	kid := mine["settings"].(map[string]any)["kid"].(map[string]any)
	if kid["modules"].(map[string]any)["chat"] != LevelOff || kid["modules"].(map[string]any)["garage"] != LevelOff || kid["modules"].(map[string]any)["meals"] != LevelFull {
		t.Errorf("Dad's app is told %v", kid["modules"])
	}
	got = must(as("", "PUT", admin(f.dadID), map[string]any{"reset": true}))
	is(got, "chat", "view", true, true, "")
	if st, _ := as(f.dad, "GET", "/api/chat", nil); st != 200 {
		t.Errorf("Dad can't read chats again: %d", st)
	}

	// A child's: any parent. A permission with a switch moves the switch.
	got = must(as(f.dad, "PUT", parent(f.teenID), set("chat/send_photo", "deny", "chores/adjust_points", "allow")))
	is(got, "chat", "send_photo", false, true, "deny")
	is(got, "chores", "adjust_points", true, false, "allow")
	_, sw := as(f.mom, "GET", "/api/members/"+f.teenID+"/kid", nil)
	if sw["settings"].(map[string]any)["features"].(map[string]any)["chat_photos"] != false {
		t.Errorf("the switch didn't move: %v", sw["settings"])
	}
	must(as(f.mom, "PUT", "/api/members/"+f.teenID+"/kid", map[string]any{"features": map[string]bool{"chat_photos": true}}))
	got = must(as(f.mom, "GET", parent(f.teenID), nil))
	is(got, "chat", "send_photo", true, true, "allow")
	got = must(as(f.mom, "PUT", parent(f.teenID), set("chat/send_photo", "")))
	is(got, "chat", "send_photo", true, true, "")

	// What a level covers is an exception to it until the level is chosen again. The others stay.
	got = must(as(f.mom, "PUT", parent(f.teenID), set("meals/create", "deny")))
	is(got, "meals", "create", false, true, "deny")
	is(got, "meals", "edit_plan", true, true, "")
	must(as(f.mom, "PUT", "/api/members/"+f.teenID+"/kid", map[string]any{"modules": map[string]string{"meals": "view"}}))
	got = must(as(f.mom, "GET", parent(f.teenID), nil))
	is(got, "meals", "create", false, false, "")
	is(got, "chores", "adjust_points", true, false, "allow")
	got = must(as(f.mom, "PUT", parent(f.teenID), set("meals/edit_plan", "allow")))
	is(got, "meals", "edit_plan", true, false, "allow")
	_, mine = as(f.teen, "GET", "/api/members?since=0", nil)
	if l := mine["settings"].(map[string]any)["kid"].(map[string]any)["modules"].(map[string]any)["meals"]; l != LevelAdd {
		t.Errorf("their app hides what they were given: meals %v", l)
	}

	// Who may not.
	for _, x := range []struct {
		what, token, path string
		body              map[string]any
		want              int
	}{
		{"a parent, a grown-up's", f.mom, parent(f.dadID), set("chat/view", "deny"), 403},
		{"a parent, by the admin's route", f.mom, admin(f.dadID), set("chat/view", "deny"), 403},
		{"a child, their own", f.teen, parent(f.teenID), set("chores/adjust_points", "allow"), 403},
		{"a child, a brother's", f.teen, parent(f.kidID), set("chores/adjust_points", "allow"), 403},
		// What can't be set for anyone, or for them.
		{"admin's own", "", admin(f.dadID), set("calendar/delete_shared", "allow"), 400},
		{"a grown-up's chats read", "", admin(f.dadID), set("chat/supervised", "allow"), 400},
		{"a child reading others' chats", "", admin(f.teenID), set("chat/supervise", "allow"), 400},
		{"a child's SOS", "", admin(f.kidID), set("thereabouts/sos", "deny"), 400},
		{"no such permission", "", admin(f.dadID), set("chat/fly", "allow"), 400},
		{"no such answer", "", admin(f.dadID), set("chat/view", "maybe"), 400},
		{"some of it wrong", "", admin(f.dadID), set("chat/view", "deny", "chat/fly", "allow"), 400},
	} {
		if st, out := as(x.token, "PUT", x.path, x.body); st != x.want {
			t.Errorf("%s: %d %v, want %d", x.what, st, out, x.want)
		}
	}
	if m, _ := e.app.store.MemberByID(f.dadID); len(m.Exceptions) > 0 {
		t.Errorf("a refused change was partly saved: %v", m.Exceptions)
	}
	if st, _ := as(f.teen, "GET", parent(f.kidID), nil); st != 403 {
		t.Errorf("a child looked: %d", st)
	}

	// Someone who becomes something else starts from that.
	if err := e.app.store.SetAccess(f.teenID, AccessParent, true); err != nil {
		t.Fatal(err)
	}
	if m, _ := e.app.store.MemberByID(f.teenID); len(m.Exceptions)+len(m.Overrides) > 0 {
		t.Errorf("kept %v %v", m.Exceptions, m.Overrides)
	}
}

// Even written into the data by hand, an exception can't give what's only for others.
func TestExceptionLimits(t *testing.T) {
	eachPermission(func(area policyArea, act policyAction, id string) {
		for _, p := range policyPeople {
			m := p.m
			m.Exceptions = map[string]string{area.ID + "/view": OverrideAllow, id: OverrideAllow}
			m.syncPolicy()
			if got, want := m.may(id), act.mayGive(p.preset); got != want {
				t.Errorf("%s for a %s: %v, want %v", id, p.preset, got, want)
			}
		}
	})
	private := []string{}
	eachPermission(func(area policyArea, act policyAction, id string) {
		if act.Only != nil {
			private = append(private, id)
		}
	})
	if !slices.Equal(private, []string{"chat/moderate", "chat/supervise", "chat/supervised", "chores/trade"}) {
		t.Errorf("only for some: %v", private)
	}
}

// With nothing set, an app is told what it was before exceptions.
func TestAppAccessUnchanged(t *testing.T) {
	for _, p := range policyPeople {
		for _, level := range append([]string{""}, levels...) {
			m := p.m
			if level != "" && m.role() == RoleChild {
				m.Kid = &KidSettings{Preset: presetFor(&m), Modules: map[string]string{}}
				for _, mod := range kidModules {
					m.Kid.Modules[mod.ID] = level
				}
			}
			m.syncPolicy()
			a, b := m.appAccess(), m.kidSettings()
			if !maps.Equal(a.Modules, b.Modules) || !maps.Equal(a.Features, b.Features) || !maps.Equal(a.Sections, b.Sections) {
				t.Errorf("%s at %q: %v, was %v", p.preset, level, a, b)
			}
		}
	}
}
