package main

import (
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Each person's preset and overrides (Member.Preset, Member.Overrides), worked out from what
// already says what they can do: their role, and a child's switches (KidSettings).
//
// The role and the switches are still what parents change. Saving
// brings the preset and overrides up to date (syncPolicyLocked), so the two can't drift apart
// while the modules move over to Decide one at a time.

// policyVersion is the version of this conversion a data file has been through (data.PolicyVersion).
const policyVersion = 1

var policyPresetNames = map[string]string{
	PresetAdult: "Adult", PresetTeenager: "Teenager", PresetOlderChild: "Older child",
	PresetYoungerChild: "Younger child", PresetGrandparent: "Grandparent", PresetFriend: "Friend",
}

// presetOf is the preset someone's role means. None for a family display (a device, with its own
// rules) or someone who doesn't use the app.
func presetOf(m *Member) string {
	switch {
	case m.Display || m.role() == RoleDependent:
		return ""
	case m.role() == RoleGrandparent:
		return PresetGrandparent
	case m.role() == RoleFriend:
		return PresetFriend
	case m.role() == RoleParent:
		return PresetAdult
	}
	return map[string]string{"teen": PresetTeenager, "older": PresetOlderChild, "younger": PresetYoungerChild}[presetFor(m)]
}

// kidLevelRule: the least level of its module that gives a child a permission.
type kidLevelRule struct {
	id    string // "area/action"
	level string
	// younger is the level a younger child needs, where it's different ("never": none gives it).
	younger string
}

const levelNever = "never"

// neverOnAScreen: what a family display doesn't get at any level. (The server keeps a display as
// a kind of child, so it has levels too.)
var neverOnAScreen = []string{"meals/edit_pantry", "meals/edit_own", "meals/edit_shared", "profiles/edit_shared", "maintenance/view", "progress/edit_shared", "weatheralerts/view"}

// What each module's level gives a child. Permissions not here don't depend on the level.
var kidLevelRules = []kidLevelRule{
	{"thereabouts/view", LevelView, ""},
	{"chat/view", LevelView, ""},
	{"chat/send", LevelAdd, ""},
	{"calendar/view", LevelView, ""},
	{"calendar/create", LevelAdd, ""},
	{"calendar/edit_shared", LevelAdd, ""},
	{"calendar/delete_own", LevelAdd, ""},
	{"todos/view", LevelView, ""},
	{"todos/complete", LevelView, ""},
	{"todos/create_own", LevelAdd, ""},
	{"todos/create_shared", LevelFull, ""},
	{"todos/edit_items", LevelAdd, ""},
	{"todos/edit_shared", LevelFull, ""},
	{"todos/share", LevelAdd, ""},
	{"todos/edit_given", LevelAdd, levelNever},
	{"todos/delete_own", LevelAdd, ""},
	{"chores/view", LevelView, ""},
	{"chores/view_all", LevelView, LevelFull},
	{"chores/create_own", LevelAdd, ""},
	{"chores/create_shared", LevelFull, ""},
	{"chores/edit_shared", LevelFull, ""},
	{"chores/request_reward", LevelView, ""},
	{"chores/manage_rewards", LevelFull, ""},
	{"routines/view", LevelView, ""},
	{"routines/view_all", LevelView, LevelFull},
	{"routines/edit_shared", LevelFull, ""},
	{"meals/view", LevelView, ""},
	{"meals/shop", LevelView, ""},
	{"meals/edit_plan", LevelAdd, ""},
	{"meals/edit_pantry", LevelAdd, ""},
	{"meals/create", LevelFull, ""},
	{"meals/edit_own", LevelAdd, ""},
	{"meals/edit_shared", LevelFull, ""},
	{"ledger/view", LevelView, ""},
	{"ledger/edit_own", LevelAdd, ""},
	{"profiles/view", LevelView, ""},
	{"profiles/edit_shared", LevelAdd, levelNever},
	{"meetings/view", LevelView, ""},
	{"meetings/vote", LevelView, ""},
	{"homestead/view", LevelView, ""},
	{"maintenance/view", LevelView, ""},
	{"progress/view", LevelView, ""},
	{"progress/create_own", LevelAdd, ""},
	{"progress/edit_shared", LevelAdd, ""},
	{"weatheralerts/view", LevelView, ""},
}

// kidSwitchPermissions: the permission each of a child's single switches is.
var kidSwitchPermissions = map[string]string{
	"sos": "thereabouts/sos", "checkin": "thereabouts/check_in", "requests": "thereabouts/request", "nudges": "thereabouts/nudge",
	"trips": "thereabouts/view_trips", "pause": "thereabouts/pause",
	"chat_start": "chat/start", "chat_everyone": "chat/start_everyone", "chat_times": "chat/show_times", "chat_photos": "chat/send_photo",
	"chat_delete": "chat/delete_own", "chat_mute": "chat/mute", "chat_supervised": "chat/supervised", "voice": "chat/voice",
	"cal_3day": "calendar/view_3day", "cal_month": "calendar/view_month", "feed": "feed/view", "steward": "agents/use",
}

// switchOverrides turns a child's switches into overrides: only where a switch says something
// their preset doesn't, so a later change to the preset still reaches them.
func switchOverrides(m *Member, preset string) map[string]string {
	out := map[string]string{}
	if preset == "" || m.role() != RoleChild {
		return out
	}
	set := func(id string, on bool) {
		area, action, _ := strings.Cut(id, "/")
		act, _ := policyActionFor(area, action)
		if act == nil || on == presetHas(preset, area, act) {
			return
		}
		if act.Always && !on {
			return // the switch only hides the button (an SOS)
		}
		out[id] = map[bool]string{true: OverrideAllow, false: OverrideDeny}[on]
	}
	v := m.kidSettings()
	for _, r := range kidLevelRules {
		area, action, _ := strings.Cut(r.id, "/")
		have, need := v.Modules[area], r.level
		if preset == PresetYoungerChild && r.younger != "" {
			need = r.younger
		}
		if preset == PresetScreen && slices.Contains(neverOnAScreen, r.id) {
			need = levelNever
		}
		switch {
		case have == LevelOff && action != actionView:
			// Closed: denying "view" is the whole of it.
		case need == levelNever:
			set(r.id, false)
		default:
			set(r.id, levelAtLeast(have, need))
		}
	}
	for sw, id := range kidSwitchPermissions {
		if preset == PresetScreen {
			break // a screen has no switches: screenPermissions says it all
		}
		set(id, v.Features[sw])
	}
	return out
}

// overridesFor is everything that's different for someone from a built-in preset: what a preset of
// the family's own changes, then a child's switches, then what was set for them one by one.
func (m *Member) overridesFor(preset string) map[string]string {
	if preset == "" || preset == PresetScreen {
		return switchOverrides(m, preset)
	}
	out := m.underSwitches()
	maps.Copy(out, switchOverrides(m, preset))
	maps.Copy(out, m.Exceptions)
	return out
}

// syncPolicy brings someone's preset and overrides up to date with their role and switches.
// What was set for them one by one (Exceptions) goes on top. (The map is replaced, never changed:
// copies of the member share it.)
func (m *Member) syncPolicy() {
	m.Preset = presetOf(m)
	next := m.overridesFor(m.Preset)
	if len(next) == 0 {
		next = nil
	}
	if !maps.Equal(m.Overrides, next) {
		m.Overrides = next
	}
}

// syncPolicyLocked does that for everyone, on every save once the family is converted.
func (s *Store) syncPolicyLocked() {
	if s.d.PolicyVersion == 0 {
		return
	}
	for _, m := range s.d.Members {
		s.followPresetLocked(m)
		m.syncPolicy()
	}
}

// policySubject is this person as Decide sees them. Whoever has no preset stored gets the one
// their role means, now: a family display, the main admin's console, an agent's key, and everyone
// in a data file that couldn't be converted yet.
func (m *Member) policySubject() PolicySubject {
	who := PolicySubject{Preset: m.Preset, Overrides: m.Overrides, Admin: actingAdmin(m)}
	if who.Preset == "" {
		who.Preset = presetOf(m)
		if m.Display {
			who.Preset = PresetScreen
		}
		who.Overrides = m.overridesFor(who.Preset)
	}
	return who
}

// may says whether this person may do something: "area/action", from the catalog in policy.go.
func (m *Member) may(permission string) bool {
	if m == nil {
		return false
	}
	area, action, _ := strings.Cut(permission, "/")
	return Decide(m.policySubject(), area, action).Allowed
}

// levelWord is their access to a module as the apps know it (off, view, add or full), from what
// they may do: add and full are the permissions that mean each.
func (m *Member) levelWord(area, add, full string) string {
	switch {
	case !m.may(area + "/" + actionView):
		return LevelOff
	case m.may(area + "/" + full):
		return LevelFull
	case m.may(area + "/" + add):
		return LevelAdd
	}
	return LevelView
}

// convertPolicy gives everyone in an older data file their preset and overrides, once, after
// keeping a copy of the file as it was (before, its bytes) in the backups folder. If the copy
// can't be kept nothing is converted, and it's tried again at the next start: until then
// policySubject works each person's out as it's asked.
func (s *Store) convertPolicy(before []byte) {
	if s.d.PolicyVersion != 0 {
		return
	}
	kept, err := keepBefore(filepath.Join(filepath.Dir(s.path), "backups"), "before-presets", before)
	if err != nil {
		log.Printf("presets: not converted, because a backup couldn't be kept first: %v", err)
		return
	}
	s.d.PolicyVersion = policyVersion
	if err := s.saveLocked(); err != nil {
		s.d.PolicyVersion = 0
		log.Printf("presets: couldn't save the conversion (the data is as it was): %v", err)
		return
	}
	log.Printf("presets: gave %d people and devices their presets; the data from before is in %s", len(s.d.Members), kept)
}

// keepBefore writes a copy of the data to dir before it's converted, under a name the daily
// backups don't tidy away and that never replaces an earlier copy.
func keepBefore(dir, why string, b []byte) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	base := filepath.Join(dir, why+"-"+time.Now().Format("2006-01-02"))
	for n := 1; ; n++ {
		name := base + ".json"
		if n > 1 {
			name = fmt.Sprintf("%s-%d.json", base, n)
		}
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(b)
		if err == nil {
			err = f.Sync()
		}
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			_ = os.Remove(name)
			return "", err
		}
		return name, nil
	}
}

// presetLines says someone's preset, and what's set differently for them, in plain words.
func presetLines(m *Member) []string {
	name := m.presetName()
	if name == "" {
		return nil
	}
	if m.PresetName != "" {
		name += " (made from " + policyPresetNames[m.Preset] + ")"
	}
	var can, cant []string
	for _, area := range policyAreas {
		for _, act := range area.Actions {
			o := m.Overrides[area.ID+"/"+act.ID]
			if o != "" && (o == OverrideAllow) == presetHas(m.Preset, area.ID, &act) || o == m.PresetChanges[area.ID+"/"+act.ID] {
				continue // as in the preset
			}
			switch o {
			case "":
			case OverrideAllow:
				can = append(can, area.Name+": "+lowerFirst(act.Means))
			default:
				cant = append(cant, area.Name+": "+lowerFirst(act.Means))
			}
		}
	}
	if len(can)+len(cant) == 0 {
		return []string{"Preset: " + name + ", with nothing changed."}
	}
	out := []string{"Preset: " + name + "."}
	if len(can) > 0 {
		out = append(out, "Added to the preset: "+strings.Join(can, "; ")+".")
	}
	if len(cant) > 0 {
		out = append(out, "Taken from the preset: "+strings.Join(cant, "; ")+".")
	}
	return out
}
