package main

import (
	"maps"
	"slices"
	"testing"
)

func TestFamilyPresets(t *testing.T) {
	t.Parallel()
	f := newChatFamily(t)
	allModulesOn(t, f.e)
	e, s := f.e, f.e.app.store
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
	ok := func(st int, out map[string]any) map[string]any {
		t.Helper()
		if st >= 300 {
			t.Fatalf("%d %v", st, out)
		}
		return out
	}
	who := func(id string) *Member { m, _ := s.MemberByID(id); return m }
	can := func(id, p string, want bool) {
		t.Helper()
		if got := who(id).may(p); got != want {
			t.Errorf("%s %s: %v, want %v", who(id).Name, p, got, want)
		}
	}
	give := func(id, preset string) {
		t.Helper()
		ok(as("", "PUT", "/api/admin/members/"+id+"/role", map[string]any{"role": preset}))
	}
	type set = map[string]string

	// Made from Older child, with photos and recipes taken and the board given.
	p := ok(as("", "POST", "/api/admin/presets", map[string]any{"name": "Cousin", "from": PresetOlderChild}))["id"].(string)
	path := "/api/admin/presets/" + p
	got := ok(as("", "PUT", path, map[string]any{"set": set{"chat/send_photo": "deny", "meals/create": "deny", "board/create": "allow", "chores/view": "allow"}}))
	if x := permissionIn(t, got, "chat", "send_photo"); x["allowed"] != false || x["usual"] != true || x["set"] != "deny" {
		t.Errorf("photos in the preset: %v", x)
	}
	if x := permissionIn(t, got, "chores", "view"); x["set"] != nil {
		t.Errorf("a change that changes nothing was kept: %v", x)
	}
	can(f.teenID, "board/create", false)
	// Someone who has it follows it, and what was theirs alone goes.
	ok(as("", "PUT", "/api/admin/members/"+f.teenID+"/permissions", map[string]any{"set": set{"chores/adjust_points": "allow"}}))
	give(f.teenID, "preset:"+p)
	can(f.teenID, "board/create", true)
	can(f.teenID, "chat/send_photo", false)
	can(f.teenID, "meals/create", false)
	can(f.teenID, "meals/edit_plan", true)
	can(f.teenID, "chores/adjust_points", false)
	if m := who(f.teenID); m.access() != AccessOlderChild || m.PresetName != "Cousin" {
		t.Errorf("%s, %q", m.access(), m.PresetName)
	}
	// The console's switches and their app say the same.
	_, kid := as(f.mom, "GET", "/api/members/"+f.teenID+"/kid", nil)
	if kid["settings"].(map[string]any)["features"].(map[string]any)["chat_photos"] != false {
		t.Error("the switch for photos shows on")
	}
	_, mine := as(f.teen, "GET", "/api/members", nil)
	if mine["settings"].(map[string]any)["kid"].(map[string]any)["features"].(map[string]any)["chat_photos"] != false {
		t.Error("their app shows photos")
	}
	// A later change to the preset reaches them. A parent's own choice for them stays over it.
	ok(as("", "PUT", path, map[string]any{"set": set{"chat/start": "deny", "board/create": ""}}))
	can(f.teenID, "chat/start", false)
	can(f.teenID, "board/create", false)
	ok(as(f.mom, "PUT", "/api/members/"+f.teenID+"/kid", map[string]any{"features": map[string]bool{"chat_start": true}, "modules": set{"meals": LevelFull}}))
	can(f.teenID, "chat/start", true)
	can(f.teenID, "meals/create", true)
	can(f.teenID, "chat/send_photo", false)
	// Put back to usual, they follow the preset again.
	ok(as(f.mom, "PUT", "/api/members/"+f.teenID+"/permissions", map[string]any{"set": set{"chat/start": ""}}))
	can(f.teenID, "chat/start", false)

	// Renamed, it's renamed for them. Deleted, they're an older child again, their own choices kept.
	ok(as("", "PUT", path, map[string]any{"name": "Cousins"}))
	if who(f.teenID).PresetName != "Cousins" {
		t.Error("not renamed for them")
	}
	ok(as("", "DELETE", path, nil))
	can(f.teenID, "chat/start", true)
	can(f.teenID, "chat/send_photo", true)
	if m := who(f.teenID); m.FamilyPreset+m.PresetName != "" || len(m.PresetChanges) > 0 {
		t.Errorf("still follows %q", m.PresetName)
	}

	// Started again as another kind of child than the preset is for, they don't keep it.
	old := ok(as("", "POST", "/api/admin/presets", map[string]any{"name": "Nephew", "from": PresetOlderChild}))["id"].(string)
	ok(as("", "PUT", "/api/admin/presets/"+old, map[string]any{"set": set{"chat/send_photo": "deny"}}))
	give(f.teenID, "preset:"+old)
	can(f.teenID, "chat/send_photo", false)
	ok(as(f.mom, "PUT", "/api/members/"+f.teenID+"/kid", map[string]any{"preset": "older"}))
	can(f.teenID, "chat/send_photo", false) // the same kind: they start the preset again
	ok(as(f.mom, "PUT", "/api/members/"+f.teenID+"/kid", map[string]any{"preset": "teen"}))
	can(f.teenID, "chat/send_photo", true)
	if who(f.teenID).FamilyPreset != "" {
		t.Error("a teenager follows an older child's preset")
	}

	// For a grown-up: it makes them what it's for; a built-in role takes it away again.
	sitter := ok(as("", "POST", "/api/admin/presets", map[string]any{"name": "Babysitter", "from": PresetFriend}))["id"].(string)
	ok(as("", "PUT", "/api/admin/presets/"+sitter, map[string]any{"set": set{"routines/view": "allow", "chat/send": "allow"}}))
	give(f.dadID, "preset:"+sitter)
	can(f.dadID, "routines/view", true)
	can(f.dadID, "chat/send", true)
	can(f.dadID, "meals/view", false)
	if who(f.dadID).access() != AccessFriend {
		t.Errorf("Dad is %s", who(f.dadID).access())
	}
	give(f.dadID, AccessParent)
	can(f.dadID, "meals/view", true)
	if who(f.dadID).FamilyPreset != "" {
		t.Error("Dad kept the preset")
	}

	// What can't be done.
	for _, x := range []struct {
		what, token, method, path string
		body                      map[string]any
		want                      int
	}{
		{"a parent makes one", f.mom, "POST", "/api/admin/presets", map[string]any{"name": "X", "from": PresetAdult}, 403},
		{"a child looks", f.teen, "GET", "/api/admin/presets", nil, 403},
		{"admin's own power", "", "PUT", "/api/admin/presets/" + sitter, map[string]any{"set": set{"calendar/delete_shared": "allow"}}, 400},
		{"reading children's chats", "", "PUT", "/api/admin/presets/" + sitter, map[string]any{"set": set{"chat/supervise": "allow"}}, 400},
		{"a name that's taken", "", "POST", "/api/admin/presets", map[string]any{"name": "babysitter", "from": PresetAdult}, 400},
		{"a built-in name", "", "POST", "/api/admin/presets", map[string]any{"name": "Adult", "from": PresetAdult}, 400},
		{"from nothing", "", "POST", "/api/admin/presets", map[string]any{"name": "Y", "from": "nobody"}, 400},
		{"one that isn't there", "", "PUT", "/api/admin/members/" + f.dadID + "/role", map[string]any{"role": "preset:none"}, 404},
	} {
		if st, out := as(x.token, x.method, x.path, x.body); st != x.want {
			t.Errorf("%s: %d %v, want %d", x.what, st, out, x.want)
		}
	}
	younger := ok(as("", "POST", "/api/admin/presets", map[string]any{"name": "Toddler", "from": PresetYoungerChild}))["id"].(string)
	if st, _ := as("", "PUT", "/api/admin/presets/"+younger, map[string]any{"set": set{"thereabouts/sos": "deny"}}); st != 400 {
		t.Errorf("a preset took a child's SOS: %d", st)
	}
	// Only the main admin takes admin away, by a preset too.
	if err := s.SetAccess(f.dadID, AccessAdmin, true); err != nil {
		t.Fatal(err)
	}
	if err := s.GivePreset(f.dadID, sitter, false); err != ErrNeedsOwner {
		t.Errorf("an admin unmade by another: %v", err)
	}
}

// A preset made from a person leaves them exactly as they were, whatever had been set.
func TestPresetFromAPerson(t *testing.T) {
	t.Parallel()
	for _, p := range policyPeople {
		for _, level := range append([]string{""}, levels...) {
			s := policyServer(t).store
			m := p.m
			m.Exceptions = map[string]string{"meals/view": OverrideDeny, "board/create": OverrideAllow}
			if level != "" && m.role() == RoleChild {
				m.Kid = &KidSettings{Preset: presetFor(&m), Modules: map[string]string{}, Features: map[string]bool{"sos": false, "chat_photos": false, "pause": true}}
				for _, mod := range kidModules {
					m.Kid.Modules[mod.ID] = level
				}
			}
			s.d.Members[m.ID] = &m
			if err := s.saveLocked(); err != nil {
				t.Fatal(err)
			}
			before, shown := Effective(m.policySubject()), m.appAccess()
			if _, err := s.AddPreset("Like them", "", m.ID); err != nil {
				t.Fatal(err)
			}
			now := s.d.Members[m.ID]
			for i, a := range Effective(now.policySubject()) {
				if a.Allowed != before[i].Allowed {
					t.Errorf("%s at %q: %s/%s is %v, was %v", p.preset, level, a.Area, a.Action, a.Allowed, before[i].Allowed)
				}
			}
			if len(now.Exceptions) > 0 || now.PresetName != "Like them" {
				t.Errorf("%s at %q: %v %q", p.preset, level, now.Exceptions, now.PresetName)
			}
			if after := now.appAccess(); !maps.Equal(after.Features, shown.Features) {
				t.Errorf("%s at %q: their app's switches: %v, were %v", p.preset, level, after.Features, shown.Features)
			}
			for id, l := range now.appAccess().Modules {
				if (l == LevelOff) != (shown.Modules[id] == LevelOff) {
					t.Errorf("%s at %q: %s is %s, was %s", p.preset, level, id, l, shown.Modules[id])
				}
			}
			if !slices.Contains(policyPresets, now.Preset) {
				t.Errorf("their preset is %q", now.Preset)
			}
		}
	}
}
