package main

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
)

// Exceptions: single permissions set for one person, over their preset and (a child) their
// switches. Anything not set follows those, so a later change there still reaches them.
//
// A permission a child already has a switch for is set by moving that switch, so the two places
// it can be changed never disagree. What only a module's level covers is an exception to it, until
// the level is changed again.

var errBadException = errors.New("bad exception")

// switchOf is the child's switch for a permission ("" if none).
func switchOf(id string) string {
	for sw, p := range kidSwitchPermissions {
		if p == id {
			return sw
		}
	}
	return ""
}

// takesExceptions: everyone who uses the app. A display has its own fixed rules.
func takesExceptions(m *Member) bool { return !m.Display && presetOf(m) != "" }

// mayGive and mayTake: what an exception can do, for someone with this preset.
func (a *policyAction) mayGive(preset string) bool {
	return !a.AdminOnly && (a.Only == nil || slices.Contains(a.Only, preset) || slices.Contains(a.Presets, preset))
}

func (a *policyAction) mayTake(area, preset string) bool {
	return !a.AdminOnly && !(a.Always && presetHas(preset, area, a))
}

// SetExceptions sets permissions for someone ("allow", "deny", or "" for as usual). With reset,
// what was set before is dropped first. All of it is saved or none.
func (s *Store) SetExceptions(id string, set map[string]string, reset bool) (*Member, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.d.Members[id]
	if !ok {
		return nil, ErrNotFound
	}
	if !takesExceptions(m) {
		return nil, fmt.Errorf("%w: these are for people who use the app", errBadException)
	}
	preset := presetOf(m)
	next := map[string]string{}
	if !reset {
		maps.Copy(next, m.Exceptions)
	}
	var kid KidSettings
	if m.Kid != nil {
		kid = *m.Kid
	} else {
		kid.Preset = presetFor(m)
	}
	kid.Features = maps.Clone(kid.Features)
	if kid.Features == nil {
		kid.Features = map[string]bool{}
	}
	for p, o := range set {
		area, action, _ := strings.Cut(p, "/")
		act, _ := policyActionFor(area, action)
		switch {
		case act == nil:
			return nil, fmt.Errorf("%w: no such permission %q", errBadException, p)
		case o != "" && o != OverrideAllow && o != OverrideDeny:
			return nil, fmt.Errorf(`%w: %q is "allow", "deny" or ""`, errBadException, p)
		case o == OverrideAllow && !act.mayGive(preset), o == OverrideDeny && !act.mayTake(area, preset):
			return nil, fmt.Errorf("%w: %q can't be changed for them", errBadException, act.Means)
		}
		if sw := switchOf(p); sw != "" && m.role() == RoleChild {
			if o == "" {
				delete(kid.Features, sw)
			} else {
				kid.Features[sw] = o == OverrideAllow
			}
			continue
		}
		if o == "" {
			delete(next, p)
		} else {
			next[p] = o
		}
	}
	if m.role() == RoleChild {
		m.Kid = &kid
	}
	m.Exceptions = next
	if len(next) == 0 {
		m.Exceptions = nil
	}
	err := s.saveLocked() // before the copy: saving works out their overrides
	cp := *m
	return &cp, err
}

// dropLevelExceptions forgets what was set one by one in a module, when its level is chosen anew.
func (m *Member) dropLevelExceptions(module string) {
	next := maps.Clone(m.Exceptions)
	for _, r := range kidLevelRules {
		if strings.HasPrefix(r.id, module+"/") {
			delete(next, r.id)
		}
	}
	m.Exceptions = next
}

// appAccess is what someone's app shows and hides by: their levels and switches, with their
// exceptions worked in. The server refuses what it should whatever an app shows.
func (m *Member) appAccess() kidView {
	v := m.kidShown()
	if m.role() == RoleFriend { // most of it isn't theirs, so all of it is worked out
		for _, area := range policyAreas {
			if slices.ContainsFunc(allModules, func(x Module) bool { return x.ID == area.ID }) {
				v.Modules[area.ID] = m.levelShown(area.ID)
			}
		}
		for sw, p := range kidSwitchPermissions {
			v.Features[sw] = m.may(p)
		}
	}
	m.showAs(&v, m.Exceptions)
	if m.role() != RoleChild {
		m.showAs(&v, m.PresetChanges)
	}
	return v
}

// kidShown is a child's levels and switches with what a preset of the family's own gives them,
// where a parent hasn't chosen since.
func (m *Member) kidShown() kidView {
	v := m.kidSettings()
	if m.role() == RoleChild {
		m.showAs(&v, m.underSwitches())
	}
	return v
}

// showAs puts what someone may do in v, for the permissions in changed.
func (m *Member) showAs(v *kidView, changed map[string]string) {
	for p := range changed {
		area, action, _ := strings.Cut(p, "/")
		if sw := switchOf(p); sw != "" {
			v.Features[sw] = m.may(p)
			continue
		}
		if _, ok := v.Modules[area]; !ok {
			if action == actionView { // a module with no levels (Vehicles, say)
				v.Modules[area] = map[bool]string{true: LevelFull, false: LevelOff}[m.may(p)]
			}
			continue
		}
		if action == actionView || slices.ContainsFunc(kidLevelRules, func(r kidLevelRule) bool { return r.id == p }) {
			v.Modules[area] = m.levelShown(area)
		}
	}
	v.Sections["map"], v.Sections["chat"] = v.Modules["thereabouts"] != LevelOff, v.Modules["chat"] != LevelOff
}

// levelShown: the highest level with something at it they may do, so nothing they have is hidden.
func (m *Member) levelShown(area string) string {
	if !m.may(area + "/" + actionView) {
		return LevelOff
	}
	shown := LevelView
	for _, r := range kidLevelRules {
		if strings.HasPrefix(r.id, area+"/") && levelAtLeast(r.level, shown) && m.may(r.id) {
			shown = r.level
		}
	}
	return shown
}

// personPermission is one line of "what can they do?", and what can be changed about it.
type personPermission struct {
	EffectivePermission
	Usual bool   `json:"usual"`         // what it is when nothing is set for them
	Set   string `json:"set,omitempty"` // allow or deny, set for them
	// Whether allow and deny can be chosen.
	CanAllow bool `json:"canAllow"`
	CanDeny  bool `json:"canDeny"`
}

type personArea struct {
	ID          string             `json:"id"`
	Name        string             `json:"name"`
	Off         bool               `json:"off,omitempty"` // the family has the module off
	Permissions []personPermission `json:"permissions"`
}

// permissionAreas is every permission that can be changed, for someone: who they are now, as usual,
// and what's set.
func (s *Server) permissionAreas(who, usual PolicySubject, set map[string]string) []personArea {
	on := s.store.Modules().Enabled
	var areas []personArea
	for _, area := range policyAreas {
		isModule := slices.ContainsFunc(allModules, func(x Module) bool { return x.ID == area.ID })
		a := personArea{ID: area.ID, Name: area.Name, Off: isModule && !on[area.ID]}
		for _, act := range area.Actions {
			if act.AdminOnly {
				continue // nothing here can change it
			}
			how := set[area.ID+"/"+act.ID]
			if how == OverrideDeny && !act.mayTake(area.ID, who.Preset) {
				how = "" // an SOS switched off only hides the button
			}
			a.Permissions = append(a.Permissions, personPermission{
				EffectivePermission: EffectivePermission{area.ID, act.ID, act.Means, Decide(who, area.ID, act.ID)},
				Usual:               Decide(usual, area.ID, act.ID).Allowed, Set: how,
				CanAllow: act.mayGive(who.Preset), CanDeny: act.mayTake(area.ID, who.Preset),
			})
		}
		areas = append(areas, a)
	}
	return areas
}

// presetName is what the preset someone follows is called.
func (m *Member) presetName() string {
	if m.PresetName != "" {
		return m.PresetName
	}
	return policyPresetNames[presetOf(m)]
}

func (s *Server) permissionsOf(m *Member) map[string]any {
	who := m.policySubject()
	who.Admin = false // what they have as themselves, without Admin Mode
	set := maps.Clone(m.Exceptions)
	if set == nil {
		set = map[string]string{}
	}
	plain := *m
	plain.Exceptions = nil
	if m.role() == RoleChild && m.Kid != nil {
		for sw, on := range m.Kid.Features {
			if p := kidSwitchPermissions[sw]; p != "" {
				set[p] = map[bool]string{true: OverrideAllow, false: OverrideDeny}[on]
			}
		}
		kid := *m.Kid
		kid.Features = nil
		plain.Kid = &kid
	}
	plain.syncPolicy()
	usual := plain.policySubject()
	usual.Admin = false
	return map[string]any{"id": m.ID, "name": m.Name, "preset": who.Preset, "presetName": m.presetName(),
		"admin": m.Admin, "areas": s.permissionAreas(who, usual, set), "summary": s.accessSummary(m)}
}

// GET and PUT .../members/{id}/permissions {set: {"area/action": "allow", "deny" or ""}, reset}.
func (s *Server) permissionsHTTP(w http.ResponseWriter, r *http.Request) {
	m, ok := s.store.MemberByID(r.PathValue("id"))
	if !ok || !takesExceptions(m) {
		writeError(w, http.StatusNotFound, "no such person")
		return
	}
	if r.Method != http.MethodGet {
		var body struct {
			Set   map[string]string `json:"set"`
			Reset bool              `json:"reset"`
		}
		if !readJSON(w, r, &body) {
			return
		}
		var err error
		if m, err = s.store.SetExceptions(m.ID, body.Set, body.Reset); errors.Is(err, errBadException) {
			writeError(w, http.StatusBadRequest, strings.TrimPrefix(err.Error(), errBadException.Error()+": "))
			return
		} else if err != nil {
			writeError(w, http.StatusInternalServerError, "could not save")
			return
		}
	}
	writeJSON(w, http.StatusOK, s.permissionsOf(m))
}

// handlePermissions: a parent, for a child. A grown-up's are an admin's to see and change.
func (s *Server) handlePermissions(w http.ResponseWriter, r *http.Request, me *Member) {
	m, ok := s.store.MemberByID(r.PathValue("id"))
	if me.role() != RoleParent || !ok || m.role() != RoleChild {
		writeError(w, http.StatusForbidden, "parents set these for children; an admin, for anyone")
		return
	}
	s.permissionsHTTP(w, r)
}
