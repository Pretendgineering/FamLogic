package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// Everyone in these tests is made up.

// samePolicy checks that someone's preset and overrides answer every permission as the server
// does today, apart from the differences listed here.
func samePolicy(t *testing.T, today map[string]func(*Member) bool, m Member, about string) {
	t.Helper()
	m.syncPolicy()
	who := m.policySubject()
	eachPermission(func(area policyArea, act policyAction, id string) {
		check := today[id]
		if check == nil {
			return // decided by the owner, or an admin's only: TestPresetsMatchToday has those
		}
		want := check(&m)
		// A child's SOS always gets through (31 December 2026): the switch only hides the button.
		if id == "thereabouts/sos" {
			want = true
		}
		// A module switched off for a child is all off. Today a few of its checks don't look.
		if opens := today[area.ID+"/"+actionView]; opens != nil && !act.Apart && !opens(&m) {
			want = false
		}
		if got := Decide(who, area.ID, act.ID); got.Allowed != want {
			t.Errorf("%s: %s: converted %+v, today %v", about, id, got, want)
		}
	})
}

// Whatever switches a child has, converting them changes nothing they can do.
func TestConversionKeepsAccess(t *testing.T) {
	s := policyServer(t)
	today := policyToday(s)
	for _, p := range policyPeople {
		samePolicy(t, today, p.m, p.preset)
		if p.m.role() != RoleChild {
			continue
		}
		child := func(k KidSettings) Member {
			m := p.m
			k.Preset = map[string]string{PresetTeenager: "teen", PresetOlderChild: "older", PresetYoungerChild: "younger"}[p.preset]
			m.Kid = &k
			return m
		}
		// Each module at each level, and each switch each way, one at a time.
		for _, mod := range kidModules {
			for _, l := range levels {
				samePolicy(t, today, child(KidSettings{Modules: map[string]string{mod.ID: l}}), fmt.Sprintf("%s with %s %s", p.preset, mod.ID, l))
			}
		}
		for _, f := range kidFeatures {
			for _, on := range []bool{true, false} {
				samePolicy(t, today, child(KidSettings{Features: map[string]bool{f.ID: on}}), fmt.Sprintf("%s with %s %v", p.preset, f.ID, on))
			}
		}
		// Everything at once: every module at one level, with every switch on or off.
		for _, l := range levels {
			for _, on := range []bool{true, false} {
				k := KidSettings{Modules: map[string]string{}, Features: map[string]bool{}}
				for _, mod := range kidModules {
					k.Modules[mod.ID] = l
				}
				for _, f := range kidFeatures {
					k.Features[f.ID] = on
				}
				samePolicy(t, today, child(k), fmt.Sprintf("%s with everything %s, switches %v", p.preset, l, on))
			}
		}
		// From before levels.
		for _, on := range []bool{true, false} {
			samePolicy(t, today, child(KidSettings{Sections: map[string]bool{"map": on, "chat": !on}}), fmt.Sprintf("%s with the old map switch %v", p.preset, on))
		}
	}
}

// Overrides are only what differs from the preset, and "off" is one override, not a dozen.
func TestOverridesAreOnlyDifferences(t *testing.T) {
	for _, c := range []struct {
		name string
		m    Member
		want map[string]string
	}{
		{"nothing changed", Member{Role: RoleChild, PasswordAllowed: true}, nil},
		{"set to what the preset has", Member{Role: RoleChild, Kid: &KidSettings{Modules: map[string]string{"chores": LevelView}, Features: map[string]bool{"sos": true}}}, nil},
		{"meals off", Member{Role: RoleChild, PasswordAllowed: true, Kid: &KidSettings{Modules: map[string]string{"meals": LevelOff}}}, map[string]string{"meals/view": OverrideDeny}},
		{"no photos", Member{Role: RoleChild, Kid: &KidSettings{Features: map[string]bool{"chat_photos": false}}}, map[string]string{"chat/send_photo": OverrideDeny}},
		{"may pause", Member{Role: RoleChild, Kid: &KidSettings{Features: map[string]bool{"pause": true}}}, map[string]string{"thereabouts/pause": OverrideAllow}},
		{"SOS button hidden", Member{Role: RoleChild, Kid: &KidSettings{Features: map[string]bool{"sos": false}}}, nil},
		{"a grown-up who was once a child", Member{Role: RoleParent, Kid: &KidSettings{Modules: map[string]string{"meals": LevelOff}}}, nil},
	} {
		c.m.syncPolicy()
		if !maps.Equal(c.m.Overrides, c.want) {
			t.Errorf("%s: %v, want %v", c.name, c.m.Overrides, c.want)
		}
	}
	// A display and someone who doesn't use the app have no preset, so Decide gives them nothing.
	display := Member{}
	applyInviteAccess(&display, &Invite{Access: AccessDisplay})
	for _, m := range []Member{display, {Role: RoleDependent}} {
		if m.syncPolicy(); m.Preset != "" || m.Overrides != nil {
			t.Errorf("%s: preset %q, overrides %v; want none", m.access(), m.Preset, m.Overrides)
		}
	}
}

// oldFamily is a data file from before presets, with one of each kind of person.
const oldFamily = `{
  "secret": "made-up",
  "members": {
    "ash": {"id": "ash", "name": "Ash Cedar", "admin": true, "home": null, "webHome": null},
    "fern": {"id": "fern", "name": "Fern Cedar", "role": "parent"},
    "birch": {"id": "birch", "name": "Birch Cedar", "role": "grandparent"},
    "hazel": {"id": "hazel", "name": "Hazel Cedar", "role": "child", "passwordAllowed": true, "kid": {"preset": "teen", "modules": {"calendar": "view"}}},
    "rowan": {"id": "rowan", "name": "Rowan Cedar", "role": "child", "passwordAllowed": true, "kid": {"preset": "older", "sections": {"map": false}}},
    "willow": {"id": "willow", "name": "Willow Cedar", "role": "child", "kid": {"preset": "younger", "modules": {"chores": "full"}, "features": {"sos": false, "chat_photos": false}}},
    "pip": {"id": "pip", "name": "Pip Cedar", "role": "dependent"},
    "hall": {"id": "hall", "name": "Hall screen", "role": "child", "display": true, "devices": [{"id": "d1", "hash": "x"}]}
  }
}`

func openOld(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "famlogic.json")
	if err := os.WriteFile(path, []byte(oldFamily), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	return s, path
}

func copiesBefore(t *testing.T, path string) []string {
	t.Helper()
	got, err := filepath.Glob(filepath.Join(filepath.Dir(path), "backups", "before-presets-*.json"))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// Opening an older file keeps a copy of it, then gives everyone their preset, once.
func TestOldFamilyIsConvertedOnce(t *testing.T) {
	s, path := openOld(t)
	want := map[string]string{"ash": PresetAdult, "fern": PresetAdult, "birch": PresetGrandparent, "hazel": PresetTeenager,
		"rowan": PresetOlderChild, "willow": PresetYoungerChild, "pip": "", "hall": ""}
	overrides := map[string]map[string]string{
		"hazel":  {"calendar/create": OverrideDeny, "calendar/edit_shared": OverrideDeny, "calendar/delete_own": OverrideDeny},
		"rowan":  {"thereabouts/view": OverrideDeny},
		"willow": {"chat/send_photo": OverrideDeny, "chores/view_all": OverrideAllow, "chores/create_own": OverrideAllow, "chores/create_shared": OverrideAllow, "chores/edit_shared": OverrideAllow, "chores/manage_rewards": OverrideAllow},
	}
	check := func(s *Store) {
		t.Helper()
		for id, preset := range want {
			m, ok := s.MemberByID(id)
			if !ok || m.Preset != preset || !maps.Equal(m.Overrides, overrides[id]) {
				t.Errorf("%s: preset %q with %v, want %q with %v", id, m.Preset, m.Overrides, preset, overrides[id])
			}
		}
		// The roles and switches are as they were.
		if m, _ := s.MemberByID("willow"); m.Kid == nil || m.Kid.Modules["chores"] != LevelFull || m.Kid.Features["sos"] {
			t.Errorf("willow's switches changed: %+v", m.Kid)
		}
		if m, _ := s.MemberByID("ash"); !m.Admin {
			t.Error("ash is no longer an admin")
		}
	}
	check(s)
	copies := copiesBefore(t, path)
	if len(copies) != 1 {
		t.Fatalf("copies kept: %v, want one", copies)
	}
	if b, _ := os.ReadFile(copies[0]); string(b) != oldFamily {
		t.Error("the copy isn't the file as it was")
	}
	again, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	check(again)
	if n := len(copiesBefore(t, path)); n != 1 {
		t.Errorf("opened again: %d copies, want still one", n)
	}
	// The daily backups don't tidy it away.
	if err := again.DailyBackup(filepath.Join(filepath.Dir(path), "backups"), 1); err != nil {
		t.Fatal(err)
	}
	if n := len(copiesBefore(t, path)); n != 1 {
		t.Errorf("after the daily backup: %d copies, want still one", n)
	}
}

// No backup, no conversion; the family opens and saves as before, and it's tried again next time.
// A permission added to the catalog after someone's overrides were saved: what their switches keep
// from them is kept from the first start of the new version, not only after something's saved.
func TestNewPermissionsFollowTheSwitchesAtOnce(t *testing.T) {
	s, path := openOld(t)
	if m, _ := s.MemberByID("hazel"); m.may("calendar/create") {
		t.Fatal("hazel's calendar is view only here")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	older := strings.Replace(string(b), `"calendar/create": "deny",`, "", 1) // as if it weren't in the catalog then
	if older == string(b) {
		t.Fatal("the override isn't in the file as expected")
	}
	if err := os.WriteFile(path, []byte(older), 0o600); err != nil {
		t.Fatal(err)
	}
	again, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if m, _ := again.MemberByID("hazel"); m.may("calendar/create") {
		t.Error("she got it from her preset until the next save")
	}
}

func TestNoConversionWithoutABackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "famlogic.json")
	inTheWay := filepath.Join(filepath.Dir(path), "backups") // a file where the folder goes
	for name, body := range map[string]string{path: oldFamily, inTheWay: "x"} {
		if err := os.WriteFile(name, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetHome("fern", []string{"map"}); err != nil {
		t.Fatal(err)
	}
	if m, _ := s.MemberByID("fern"); m.Preset != "" {
		t.Errorf("converted without a backup: %q", m.Preset)
	}
	if err := os.Remove(inTheWay); err != nil {
		t.Fatal(err)
	}
	if s, err = OpenStore(path); err != nil {
		t.Fatal(err)
	}
	if m, _ := s.MemberByID("fern"); m.Preset != PresetAdult || len(copiesBefore(t, path)) != 1 {
		t.Errorf("next time: preset %q, copies %v", m.Preset, copiesBefore(t, path))
	}
}

// A second conversion on the same day (after restoring an older backup, say) keeps both copies.
func TestCopiesAreNeverReplaced(t *testing.T) {
	dir := t.TempDir()
	a, err1 := keepBefore(dir, "before-presets", []byte("one"))
	b, err2 := keepBefore(dir, "before-presets", []byte("two"))
	if err1 != nil || err2 != nil || a == b {
		t.Fatal(a, b, err1, err2)
	}
	if got, _ := os.ReadFile(a); string(got) != "one" {
		t.Errorf("the first copy is now %q", got)
	}
}

// Whatever changes someone's role or switches, their preset follows, and what was set one by one stays until they start again or its level is changed.
func TestPresetFollowsChanges(t *testing.T) {
	s, _ := openOld(t)
	is := func(id, preset string, overrides map[string]string) {
		t.Helper()
		if m, _ := s.MemberByID(id); m.Preset != preset || !maps.Equal(m.Overrides, overrides) {
			t.Errorf("%s: %q with %v, want %q with %v", id, m.Preset, m.Overrides, preset, overrides)
		}
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	s.mu.Lock()
	s.d.Members["rowan"].Exceptions = map[string]string{"board/create": OverrideAllow, "thereabouts/view": OverrideDeny}
	s.mu.Unlock()
	_, err := s.SetKidSettings("rowan", "", map[string]string{"thereabouts": LevelFull, "meals": LevelView}, nil, nil)
	must(err)
	is("rowan", PresetOlderChild, map[string]string{"board/create": OverrideAllow,
		"meals/edit_plan": OverrideDeny, "meals/edit_pantry": OverrideDeny, "meals/create": OverrideDeny, "meals/edit_own": OverrideDeny, "meals/edit_shared": OverrideDeny})
	_, err = s.SetKidSettings("rowan", "teen", nil, nil, nil)
	must(err)
	is("rowan", PresetTeenager, nil) // started again from the teen defaults
	must(s.SetAccess("willow", AccessGrandparent, true))
	is("willow", PresetGrandparent, nil)
	must(s.SetAccess("willow", AccessOlderChild, true))
	is("willow", PresetOlderChild, nil)

	// New people, however they arrive.
	for access, preset := range map[string]string{"": PresetAdult, AccessOlderChild: PresetOlderChild, AccessYoungerChild: PresetYoungerChild, AccessGrandparent: PresetGrandparent, AccessDisplay: ""} {
		inv, err := s.CreateInvite("New "+access, "", time.Hour, access)
		must(err)
		m, _, err := s.Join(inv.Code, "", "", "")
		must(err)
		is(m.ID, preset, nil)
	}
	dep, err := s.AddDependent("Baby Cedar")
	must(err)
	is(dep.ID, "", nil)
}

// A new family starts with presets, and nothing to convert.
func TestNewFamilyHasPresets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "famlogic.json")
	if _, err := OpenStore(path); err != nil {
		t.Fatal(err)
	}
	var d data
	b, _ := os.ReadFile(path)
	if err := json.Unmarshal(b, &d); err != nil || d.PolicyVersion != policyVersion || len(copiesBefore(t, path)) != 0 {
		t.Errorf("version %d, copies %v, %v", d.PolicyVersion, copiesBefore(t, path), err)
	}
}

// The access summary says the preset and what's different, and never offers to change it.
func TestSummarySaysThePreset(t *testing.T) {
	s := policyServer(t)
	m := Member{Name: "Willow Cedar", Role: RoleChild, Kid: &KidSettings{Modules: map[string]string{"meals": LevelOff}, Features: map[string]bool{"pause": true}}}
	m.syncPolicy()
	lines := s.accessSummary(&m)
	for _, want := range []string{"Preset: Younger child.", "Added to the preset: Map: pause sharing their own location.", "Taken from the preset: Meals: see the meal plan, recipes and pantry."} {
		if !slices.Contains(lines, want) {
			t.Errorf("no line %q in:\n%s", want, strings.Join(lines, "\n"))
		}
	}
	plain := Member{Name: "Fern Cedar", Role: RoleParent}
	plain.syncPolicy()
	if !slices.Contains(s.accessSummary(&plain), "Preset: Adult, with nothing changed.") {
		t.Errorf("an adult's summary: %q", s.accessSummary(&plain))
	}
}

// Changing a child's switches in the console answers with the summary as it is now, and the
// member list has everyone's.
func TestConsoleShowsPresets(t *testing.T) {
	e := newEnv(t)
	e.do("POST", "/api/admin/login", "", map[string]string{"password": "correct horse"})
	inv, err := e.app.store.CreateInvite("Willow Cedar", "", time.Hour, AccessYoungerChild)
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := e.app.store.Join(inv.Code, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	has := func(lines any, want string) {
		t.Helper()
		if !strings.Contains(fmt.Sprint(lines), want) {
			t.Errorf("no %q in %v", want, lines)
		}
	}
	_, out := e.do("PUT", "/api/admin/members/"+m.ID+"/kid", "", map[string]any{"features": map[string]bool{"chat_photos": false}})
	has(out["summary"], "Taken from the preset: Chat: send photos.")
	_, out = e.do("GET", "/api/admin/members", "", nil)
	has(out["summaries"].(map[string]any)[m.ID], "Taken from the preset: Chat: send photos.")
}

// mayLiteral finds the permissions the code asks about.
var mayLiteral = regexp.MustCompile(`\.may\("([^"]+)"\)`)

// The code asks only about permissions in the catalog, and only in modules that have moved.
func TestCodeAsksRealPermissions(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	n := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, _ := os.ReadFile(f)
		for _, m := range mayLiteral.FindAllStringSubmatch(string(b), -1) {
			n++
			area, action, _ := strings.Cut(m[1], "/")
			if act, _ := policyActionFor(area, action); act == nil {
				t.Errorf("%s asks about %q, which isn't in the catalog", f, m[1])
			}
			if !slices.Contains(movedAreas, area) {
				t.Errorf("%s asks about %q, but %s isn't in movedAreas: a display's permissions there aren't checked", f, m[1], area)
			}
		}
	}
	if n < 20 {
		t.Errorf("only %d found", n)
	}
}

// movedAreas: the modules that ask Decide.
var movedAreas = []string{"thereabouts", "chores", "routines", "todos", "calendar", "meals", "profiles", "homestead", "maintenance", "garage", "fuel", "meetings", "progress", "ledger", "weatheralerts", "display", "screentime", "agents", "api", "board", "feed", "chat"}

// A display has in each moved module what it had before, at every level.
func TestScreenKeepsAccess(t *testing.T) {
	s := policyServer(t)
	today := policyToday(s)
	for _, level := range append([]string{""}, levels...) {
		m := Member{ID: "hall"}
		applyInviteAccess(&m, &Invite{Access: AccessDisplay})
		if level != "" {
			for _, area := range movedAreas {
				m.Kid.Modules[area] = level
			}
		}
		eachPermission(func(area policyArea, act policyAction, id string) {
			if !slices.Contains(movedAreas, area.ID) || act.AdminOnly {
				return
			}
			if policyDecided[id] != nil {
				return
			}
			want := today[id](&m)
			if view := today[area.ID+"/"+actionView]; view != nil && !act.Apart {
				want = want && view(&m)
			}
			if got := m.may(id); got != want {
				t.Errorf("a display at %q: %s is %v, before it was %v", level, id, got, want)
			}
		})
	}
}

// Someone with no preset stored is still who their role says.
func TestMayWithoutAStoredPreset(t *testing.T) {
	for _, c := range []struct {
		m    *Member
		want bool
	}{
		{&Member{ID: "admin", Role: RoleParent}, true}, {&Member{ID: "agent:k", Role: RoleParent}, true},
		{&Member{Role: RoleChild}, false}, {&Member{Role: RoleChild, PasswordAllowed: true}, true},
		{&Member{Role: RoleDependent}, false}, {nil, false},
	} {
		if got := c.m.may("chores/edit_shared"); got != c.want {
			t.Errorf("%+v: %v", c.m, got)
		}
	}
	if kid := (&Member{Role: RoleChild, Kid: &KidSettings{Modules: map[string]string{"chores": LevelOff}}}); kid.may("chores/complete") {
		t.Error("a child with Chores off may tick chores")
	}
}
