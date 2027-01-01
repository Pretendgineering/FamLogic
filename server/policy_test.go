package main

import (
	"slices"
	"strings"
	"testing"
)

// The people in these tests are made up. policyPeople has one of each kind the server knows
// today, with the preset they correspond to.
var policyPeople = []struct {
	preset string
	m      Member
}{
	{PresetAdult, Member{ID: "ash", Name: "Ash Cedar", Role: RoleParent}},
	{PresetGrandparent, Member{ID: "birch", Name: "Birch Cedar", Role: RoleGrandparent}},
	{PresetTeenager, Member{ID: "hazel", Name: "Hazel Cedar", Role: RoleChild, PasswordAllowed: true, Kid: &KidSettings{Preset: "teen"}}},
	{PresetOlderChild, Member{ID: "rowan", Name: "Rowan Cedar", Role: RoleChild, PasswordAllowed: true}},
	{PresetYoungerChild, Member{ID: "willow", Name: "Willow Cedar", Role: RoleChild}},
}

// policyToday answers each permission by the rules from before Decide: the checks the handlers
// still ask, or for a module that has moved, what they were (TestChoresAccess has its routes). Every permission is here, or in policyDecided or AdminOnly.
func policyToday(s *Server) map[string]func(m *Member) bool {
	anyone := func(*Member) bool { return true }
	parent := func(m *Member) bool { return m.role() == RoleParent }
	can := func(id string) func(*Member) bool { return func(m *Member) bool { return m.can(id) } }
	level := func(module, want string) func(*Member) bool {
		return func(m *Member) bool { return levelAtLeast(m.level(module), want) }
	}
	notOnlyNamed := func(module string) func(*Member) bool { // a younger child had only what was given to them by name
		return func(m *Member) bool {
			return m.Display || m.access() != AccessYoungerChild || levelAtLeast(m.level(module), LevelFull)
		}
	}
	routinesFull := func(m *Member) bool { return isAdult(m) || levelAtLeast(m.level("routines"), LevelFull) }
	calendarEdit := func(m *Member) bool { return isAdult(m) || levelAtLeast(m.level("calendar"), LevelAdd) }
	vehicles := func(m *Member) bool { return !m.Display }
	vehiclesEdit := func(m *Member) bool { return !m.Display && m.access() != AccessYoungerChild }
	choresFull := func(m *Member) bool { return isAdult(m) || levelAtLeast(m.level("chores"), LevelFull) }
	return map[string]func(m *Member) bool{
		"thereabouts/view":               can("map"),
		"thereabouts/edit_places":        anyone, // anyone in the fence's group (mayEditPlaceLocked)
		"thereabouts/view_trips":         can("trips"),
		"thereabouts/sos":                anyone, // the switch only hides the button
		"thereabouts/check_in":           can("checkin"),
		"thereabouts/request":            can("requests"),
		"thereabouts/nudge":              can("nudges"),
		"thereabouts/nudge_grown_ups":    isAdult,
		"thereabouts/pause":              can("pause"),
		"thereabouts/view_check_plans":   isAdult,
		"thereabouts/manage_check_plans": parent,

		"chat/view":           can("chat"),
		"chat/send":           level("chat", LevelAdd),
		"chat/send_photo":     can("chat_photos"),
		"chat/start":          can("chat_start"),
		"chat/start_everyone": can("chat_everyone"),
		"chat/delete_own":     can("chat_delete"),
		"chat/mute":           can("chat_mute"),
		"chat/show_times":     can("chat_times"),
		"chat/voice":          can("voice"),
		"chat/moderate":       parent,
		"chat/supervise": func(m *Member) bool {
			_, read := access(m, &Conversation{Members: []string{"rowan", "willow"}}, map[string]Member{"rowan": policyPeople[3].m, "willow": policyPeople[4].m})
			return read && m.role() != RoleChild
		},

		"calendar/view":         level("calendar", LevelView),
		"calendar/view_3day":    can("cal_3day"),
		"calendar/view_month":   can("cal_month"),
		"calendar/create":       calendarEdit,
		"calendar/edit_shared":  calendarEdit,
		"calendar/delete_own":   func(m *Member) bool { return calendarEdit(m) && mayDelete(m, m.ID) },
		"calendar/manage_feeds": parent,
		"calendar/manage":       isAdult,

		"todos/view":            level("todos", LevelView),
		"todos/view_others":     actsForFamily,
		"todos/complete":        level("todos", LevelView),
		"todos/create_own":      level("todos", LevelAdd),
		"todos/create_shared":   level("todos", LevelFull),
		"todos/edit_items":      level("todos", LevelAdd),
		"todos/edit_shared":     level("todos", LevelFull),
		"todos/share":           level("todos", LevelAdd),
		"todos/complete_others": actsForFamily,
		"todos/edit_given": func(m *Member) bool {
			return isAdult(m) || m.access() != AccessYoungerChild && levelAtLeast(m.level("todos"), LevelAdd)
		},
		"todos/set_points": parent,
		"todos/delete_own": func(m *Member) bool { return levelAtLeast(m.level("todos"), LevelAdd) && mayDelete(m, m.ID) },

		"chores/view":            level("chores", LevelView),
		"chores/view_all":        notOnlyNamed("chores"),
		"chores/complete":        anyone,
		"chores/complete_others": actsForFamily,
		"chores/create_own":      level("chores", LevelAdd),
		"chores/create_shared":   choresFull,
		"chores/edit_shared":     choresFull,
		"chores/trade":           func(m *Member) bool { return m.role() == RoleChild },
		"chores/undo_trade":      parent,
		"chores/request_reward":  level("chores", LevelView),
		"chores/approve_reward":  isAdult,
		"chores/manage_rewards":  choresFull,
		"chores/adjust_points":   parent,

		"routines/view":            level("routines", LevelView),
		"routines/view_all":        notOnlyNamed("routines"),
		"routines/complete":        anyone,
		"routines/complete_others": actsForFamily,
		"routines/edit_shared":     routinesFull,
		"routines/remove":          isAdult,

		"meals/view":        level("meals", LevelView),
		"meals/edit_plan":   level("meals", LevelAdd),
		"meals/edit_pantry": func(m *Member) bool { return !m.Display && levelAtLeast(m.level("meals"), LevelAdd) },
		"meals/shop":        level("meals", LevelView),
		"meals/create":      level("meals", LevelFull),
		"meals/edit_own":    func(m *Member) bool { return isAdult(m) || !m.Display && levelAtLeast(m.level("meals"), LevelAdd) },
		"meals/edit_shared": func(m *Member) bool { return isAdult(m) || !m.Display && levelAtLeast(m.level("meals"), LevelFull) },
		"meals/edit_locked": parent,
		"meals/manage":      isAdult,

		"display/view":    anyone,
		"display/use":     func(m *Member) bool { return m.Display || isAdult(m) },
		"display/control": isAdult,
		"display/manage":  parent,

		"agents/use": func(m *Member) bool { return m.Display || isAdult(m) || m.can("steward") },
		"api/use":    isAdult,

		"garage/view":        vehicles,
		"garage/edit_shared": vehiclesEdit,
		"garage/manage":      parent,
		"fuel/view":          vehicles,
		"fuel/edit_shared":   vehiclesEdit,

		"ledger/view":        level("ledger", LevelView),
		"ledger/edit_own":    level("ledger", LevelAdd),
		"ledger/view_shared": isAdult,
		"ledger/edit_shared": isAdult,

		"profiles/view":          level("profiles", LevelView),
		"profiles/edit_own":      func(m *Member) bool { return m.access() != AccessYoungerChild },
		"profiles/edit_children": parent,
		"profiles/edit_shared": func(m *Member) bool {
			return !m.Display && m.access() != AccessYoungerChild && m.level("profiles") != LevelView
		},

		"meetings/view":        level("meetings", LevelView),
		"meetings/vote":        level("meetings", LevelView),
		"meetings/edit_shared": parent,
		"meetings/run":         func(m *Member) bool { return m.Display || parent(m) },

		"homestead/view":          level("homestead", LevelView),
		"homestead/edit_shared":   parent,
		"maintenance/view":        func(m *Member) bool { return !m.Display && m.level("maintenance") != LevelOff },
		"maintenance/edit_shared": parent,

		"progress/view":        level("progress", LevelView),
		"progress/create_own":  level("progress", LevelAdd),
		"progress/edit_shared": func(m *Member) bool { return !m.Display && levelAtLeast(m.level("progress"), LevelAdd) },
		"progress/delete_own":  func(m *Member) bool { return mayDelete(m, m.ID) },

		"weatheralerts/view": func(m *Member) bool { return !m.Display && m.level("weatheralerts") != LevelOff },

		"screentime/view":   parent,
		"screentime/manage": parent,

		"feed/view":        func(m *Member) bool { return m.Display || m.can("feed") }, // the switch only hid it in the app
		"board/view":       anyone,
		"board/create":     isAdult,
		"board/delete_own": func(m *Member) bool { return !m.Display },
	}
}

// policyDecided: permissions with no check today to compare with, and who has them instead.
var policyDecided = map[string][]string{
	// The owner's decision (30 December 2026). Today parents read every child's chats.
	"chat/supervised": {PresetYoungerChild},
}

// policyServer has every module on, and Steward open to children.
func policyServer(t *testing.T) *Server {
	s := newEnv(t).app
	on := map[string]bool{}
	for _, m := range allModules {
		on[m.ID] = true
	}
	if err := s.store.SetModules(on, true); err != nil {
		t.Fatal(err)
	}
	s.store.mu.Lock()
	s.store.d.Assistant = &AssistantConfig{Enabled: true, URL: "http://steward.test", Model: "test", Everyone: true}
	s.store.mu.Unlock()
	return s
}

func eachPermission(f func(area policyArea, act policyAction, id string)) {
	for _, area := range policyAreas {
		for _, act := range area.Actions {
			f(area, act, area.ID+"/"+act.ID)
		}
	}
}

// Each preset gives exactly what the server lets that kind of person do today.
func TestPresetsMatchToday(t *testing.T) {
	s := policyServer(t)
	today := policyToday(s)
	seen := 0
	eachPermission(func(area policyArea, act policyAction, id string) {
		check := today[id]
		decided, isDecided := policyDecided[id]
		if check != nil {
			seen++
		}
		if n := b2i(check != nil) + b2i(isDecided) + b2i(act.AdminOnly); n != 1 {
			t.Errorf("%s: needs exactly one of a check today, a decision, or AdminOnly (has %d)", id, n)
			return
		}
		for _, p := range policyPeople {
			m := p.m
			want := false
			switch {
			case check != nil:
				want = check(&m)
			case isDecided:
				want = slices.Contains(decided, p.preset)
			}
			if got := Decide(PolicySubject{Preset: p.preset}, area.ID, act.ID); got.Allowed != want {
				t.Errorf("%s for a %s: policy says %v, today it's %v", id, p.preset, got.Allowed, want)
			}
		}
	})
	if seen != len(today) {
		t.Errorf("%d of the %d checks are for permissions in the catalog", seen, len(today))
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// What an admin may do in Admin Mode that nobody's preset gives, as the server has it today.
func TestAdminOnlyMatchesToday(t *testing.T) {
	adult := Member{ID: "ash", Role: RoleParent, Admin: true}
	acting := adult
	acting.adminMode = true
	eachPermission(func(area policyArea, act policyAction, id string) {
		if !act.AdminOnly {
			return
		}
		if act.ID != "delete_shared" || len(act.Presets) != 0 {
			t.Errorf("%s: an admin's only, so no preset has it, and this test knows only delete_shared", id)
		}
		for _, m := range []Member{adult, acting} {
			want := mayDelete(&m, "someone")
			if area.ID == "board" {
				want = mayTakeDown(&m, BoardPost{By: "someone"})
			}
			if got := Decide(PolicySubject{Preset: PresetAdult, Admin: actingAdmin(&m)}, area.ID, act.ID); got.Allowed != want {
				t.Errorf("%s with Admin Mode %v: policy says %v, today it's %v", id, m.adminMode, got.Allowed, want)
			}
		}
	})
}

// A friend sees little and changes nothing. New permissions must not reach them unnoticed.
func TestFriendIsNarrow(t *testing.T) {
	var got []string
	for _, p := range Effective(PolicySubject{Preset: PresetFriend}) {
		if p.Allowed {
			got = append(got, p.Area+"/"+p.Action)
		}
	}
	if want := []string{"thereabouts/view", "chat/view", "calendar/view"}; !slices.Equal(got, want) {
		t.Errorf("a friend has %v, want %v", got, want)
	}
}

// Older children keep changing chores and to-dos (the owner's decision, 30 December 2026).
func TestOlderChildKeepsChoresAndTodos(t *testing.T) {
	for _, id := range []string{"chores/create_shared", "chores/edit_shared", "todos/create_shared", "todos/edit_shared", "todos/edit_items"} {
		area, act, _ := strings.Cut(id, "/")
		if d := Decide(PolicySubject{Preset: PresetOlderChild}, area, act); !d.Allowed {
			t.Errorf("%s: an older child lost it", id)
		}
	}
}

func TestDecide(t *testing.T) {
	over := func(kv ...string) map[string]string {
		m := map[string]string{}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}
	adult := PolicySubject{Preset: PresetAdult}
	young := PolicySubject{Preset: PresetYoungerChild}
	admin := PolicySubject{Preset: PresetAdult, Admin: true}
	with := func(p PolicySubject, o map[string]string) PolicySubject { p.Overrides = o; return p }
	for _, c := range []struct {
		name    string
		who     PolicySubject
		id      string
		allowed bool
		source  string
	}{
		{"the preset has it", adult, "chores/edit_shared", true, SourcePreset},
		{"the preset doesn't", young, "chores/edit_shared", false, SourceNotGranted},
		{"allowed for them", with(young, over("chores/edit_shared", OverrideAllow)), "chores/edit_shared", true, SourceOverride},
		{"denied for them", with(adult, over("chores/edit_shared", OverrideDeny)), "chores/edit_shared", false, SourceOverride},
		{"the same as the preset still counts as an override", with(adult, over("chores/edit_shared", OverrideAllow)), "chores/edit_shared", true, SourceOverride},
		{"an empty override follows the preset", with(adult, over("chores/edit_shared", "")), "chores/edit_shared", true, SourcePreset},
		{"an override that makes no sense denies", with(adult, over("chores/edit_shared", "yes")), "chores/edit_shared", false, SourceOverride},
		{"an override is for its own area", with(young, over("meals/edit_shared", OverrideAllow)), "chores/edit_shared", false, SourceNotGranted},

		{"no such area", admin, "rockets/view", false, SourceNotGranted},
		{"no such action", admin, "chores/launch", false, SourceNotGranted},
		{"an override can't invent a permission", with(adult, over("chores/launch", OverrideAllow)), "chores/launch", false, SourceNotGranted},
		{"nobody", PolicySubject{}, "board/view", false, SourceNotGranted},
		{"nobody, with an override", PolicySubject{Overrides: over("board/view", OverrideAllow)}, "board/view", false, SourceNotGranted},
		{"nobody, as an admin", PolicySubject{Admin: true}, "board/view", false, SourceNotGranted},
		{"a preset there isn't", PolicySubject{Preset: "wizard"}, "board/view", false, SourceNotGranted},

		{"an admin", admin, "calendar/delete_shared", true, SourceAdmin},
		{"an admin, whatever the override", with(admin, over("chores/edit_shared", OverrideDeny)), "chores/edit_shared", true, SourceAdmin},
		{"an admin, in an area denied to them", with(admin, over("chores/view", OverrideDeny)), "chores/edit_shared", true, SourceAdmin},
		{"being an admin doesn't make them supervised", admin, "chat/supervised", false, SourceNotGranted},
		{"an adult isn't an admin", adult, "calendar/delete_shared", false, SourceNotGranted},
		{"an override can't make an admin", with(adult, over("calendar/delete_shared", OverrideAllow)), "calendar/delete_shared", false, SourceNotGranted},

		{"an area denied to them is all denied", with(adult, over("chores/view", OverrideDeny)), "chores/edit_shared", false, SourceOverride},
		{"even what's allowed in it", with(adult, over("chores/view", OverrideDeny, "chores/edit_shared", OverrideAllow)), "chores/edit_shared", false, SourceOverride},
		{"an area their preset doesn't open", with(young, over("ledger/edit_own", OverrideAllow)), "ledger/edit_own", false, SourceNotGranted},
		{"opened for them", with(young, over("ledger/view", OverrideAllow, "ledger/edit_own", OverrideAllow)), "ledger/edit_own", true, SourceOverride},
		{"an SOS can't be denied to a child", with(young, over("thereabouts/sos", OverrideDeny)), "thereabouts/sos", true, SourcePreset},
		{"an SOS can be allowed for a friend", with(PolicySubject{Preset: PresetFriend}, over("thereabouts/sos", OverrideAllow)), "thereabouts/sos", true, SourceOverride},
		{"an SOS works without the map", with(young, over("thereabouts/view", OverrideDeny)), "thereabouts/sos", true, SourcePreset},
	} {
		area, act, _ := strings.Cut(c.id, "/")
		if got := Decide(c.who, area, act); got != (Decision{c.allowed, c.source}) {
			t.Errorf("%s: %s = %+v, want %v from %s", c.name, c.id, got, c.allowed, c.source)
		}
	}
}

// No override, on any preset, gives what only an admin may do.
func TestOverridesNeverGiveAdmin(t *testing.T) {
	all := map[string]string{}
	eachPermission(func(_ policyArea, _ policyAction, id string) { all[id] = OverrideAllow })
	for _, p := range policyPresets {
		for _, e := range Effective(PolicySubject{Preset: p, Overrides: all}) {
			if act, _ := policyActionFor(e.Area, e.Action); e.Allowed == act.AdminOnly || e.Source == SourceAdmin {
				t.Errorf("%s with everything allowed: %s/%s = %+v", p, e.Area, e.Action, e.Decision)
			}
		}
	}
}

// The catalog has a place for every module, and for every switch parents can set today.
func TestPolicyCatalogIsComplete(t *testing.T) {
	// Modules with no permissions of their own.
	none := map[string]string{
		"tasks":   "its parts have their own: todos, chores, routines",
		"outings": "Health isn't built yet",
	}
	notModules := []string{"feed", "board"}
	areas := map[string]bool{}
	ids := map[string]bool{}
	for _, a := range policyAreas {
		if areas[a.ID] {
			t.Errorf("area %s is there twice", a.ID)
		}
		areas[a.ID] = true
		if _, ok := moduleCatalogByID(a.ID); !ok && !slices.Contains(notModules, a.ID) {
			t.Errorf("area %s isn't a module", a.ID)
		}
	}
	for _, m := range allModules {
		if areas[m.ID] == (none[m.ID] != "") {
			t.Errorf("module %s: has an area %v, listed as having none %q", m.ID, areas[m.ID], none[m.ID])
		}
	}
	for _, k := range kidModules {
		if !areas[k.ID] {
			t.Errorf("parents set a level for %s, which has no area", k.ID)
		}
	}
	eachPermission(func(area policyArea, act policyAction, id string) {
		if ids[id] || act.ID == "" || act.Means == "" || area.Name == "" {
			t.Errorf("%s: twice, or without words for what it means", id)
		}
		ids[id] = true
		for _, p := range act.Presets {
			if !slices.Contains(policyPresets, p) {
				t.Errorf("%s: no such preset %q", id, p)
			}
		}
	})
	// Where each single switch goes.
	for _, f := range kidFeatures {
		if !ids[kidSwitchPermissions[f.ID]] {
			t.Errorf("the switch %s has no permission", f.ID)
		}
	}
	for _, r := range kidLevelRules {
		if !ids[r.id] {
			t.Errorf("a level gives %s, which isn't a permission", r.id)
		}
	}
}
