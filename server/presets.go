package main

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
)

// Presets a family makes for itself: one of the built-in ones with some permissions changed, under
// a name of its own ("Babysitter", "Cousins"). Someone given one follows it, so a later change to
// it reaches everyone who has it. What's set for a person alone still goes on top.
//
// Underneath, they are still what the preset was made from (Base): a preset made from Older child is for
// a child, with a parent's switches and the same limits on what can be given or taken.

const maxFamilyPresets = 30

// FamilyPreset is one of them. Changes: "area/action" → allow or deny, only where it isn't Base's.
type FamilyPreset struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Base    string            `json:"base"`
	Changes map[string]string `json:"changes,omitempty"`
}

var errBadPreset = errors.New("bad preset")

func badPreset(why string, args ...any) error {
	return fmt.Errorf("%w: "+why, append([]any{errBadPreset}, args...)...)
}

func (s *Store) presetLocked(id string) *FamilyPreset {
	for i := range s.d.Presets {
		if s.d.Presets[i].ID == id && id != "" {
			return &s.d.Presets[i]
		}
	}
	return nil
}

// followPresetLocked brings what someone has from a family preset up to date. Without the preset,
// or as another kind of person than it's for, they have only the built-in one.
func (s *Store) followPresetLocked(m *Member) {
	p := s.presetLocked(m.FamilyPreset)
	if p == nil || p.Base != presetOf(m) {
		m.FamilyPreset, m.PresetName, m.PresetChanges = "", "", nil
		return
	}
	m.PresetName = p.Name
	if !maps.Equal(m.PresetChanges, p.Changes) {
		m.PresetChanges = maps.Clone(p.Changes) // replaced, never changed: copies of the member share it
	}
}

// underSwitches is what a family preset changes for someone, less what a parent has since chosen
// for a child by a switch or a module's level: that choice is the child's own.
func (m *Member) underSwitches() map[string]string {
	out := map[string]string{}
	maps.Copy(out, m.PresetChanges)
	if m.role() != RoleChild {
		return out
	}
	for p := range m.PresetChanges {
		if m.choseFor(p) {
			delete(out, p)
		}
	}
	return out
}

// choseFor: whether a parent has chosen the switch or level a permission goes by.
func (m *Member) choseFor(permission string) bool {
	if m.Kid == nil {
		return false
	}
	if sw := switchOf(permission); sw != "" {
		_, ok := m.Kid.Features[sw]
		return ok
	}
	area, _, _ := strings.Cut(permission, "/")
	if !slices.ContainsFunc(kidLevelRules, func(r kidLevelRule) bool { return r.id == permission }) {
		return false
	}
	_, level := m.Kid.Modules[area]
	_, section := m.Kid.Sections[map[string]string{"thereabouts": "map", "chat": "chat"}[area]]
	return level || section
}

// cleanPresetChanges checks changes against what may be given and taken with this base, and
// leaves out those that change nothing.
func cleanPresetChanges(base string, changes map[string]string) (map[string]string, error) {
	out := map[string]string{}
	for p, o := range changes {
		area, action, _ := strings.Cut(p, "/")
		act, _ := policyActionFor(area, action)
		switch {
		case act == nil:
			return nil, badPreset("no such permission %q", p)
		case o == "":
			continue
		case o != OverrideAllow && o != OverrideDeny:
			return nil, badPreset(`%q is "allow", "deny" or ""`, p)
		case o == OverrideAllow && !act.mayGive(base), o == OverrideDeny && !act.mayTake(area, base):
			return nil, badPreset("%q can't be changed in a preset like this", act.Means)
		}
		if (o == OverrideAllow) != presetHas(base, area, act) {
			out[p] = o
		}
	}
	return out, nil
}

func (s *Store) presetNameLocked(name, id string) (string, error) {
	name, ok := cleanName(strings.TrimSpace(name))
	if !ok {
		return "", badPreset("the name must be 1-40 characters")
	}
	taken := slices.ContainsFunc(s.d.Presets, func(p FamilyPreset) bool { return p.ID != id && strings.EqualFold(p.Name, name) })
	for _, n := range policyPresetNames {
		taken = taken || strings.EqualFold(n, name)
	}
	if taken {
		return "", badPreset("there's already a preset called %s", name)
	}
	return name, nil
}

// AddPreset makes a preset from a built-in one or a copy of another (from), or from a person: as
// they are now, and they follow it from then on with nothing of their own left set.
func (s *Store) AddPreset(name, from, person string) (*FamilyPreset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name, err := s.presetNameLocked(name, "")
	if err != nil {
		return nil, err
	}
	if len(s.d.Presets) >= maxFamilyPresets {
		return nil, badPreset("that's as many presets as there can be (%d)", maxFamilyPresets)
	}
	p := FamilyPreset{ID: "p" + randomString(8), Name: name, Base: from}
	var m *Member
	if person != "" {
		if m = s.d.Members[person]; m == nil || !takesExceptions(m) {
			return nil, ErrNotFound
		}
		p.Base, p.Changes = presetOf(m), m.policySubject().Overrides
	} else if other := s.presetLocked(from); other != nil {
		p.Base, p.Changes = other.Base, other.Changes
	} else if !slices.Contains(policyPresets, from) {
		return nil, badPreset("choose what to start from")
	}
	if p.Changes, err = cleanPresetChanges(p.Base, p.Changes); err != nil {
		return nil, err
	}
	s.d.Presets = append(s.d.Presets, p)
	if m != nil {
		s.givePresetLocked(m, p.ID, true)
	}
	return &p, s.saveLocked()
}

// givePresetLocked has someone follow a family preset of their own kind, from its start: what was
// set for them alone goes. (as: they're already as it is, so a hidden SOS button stays hidden.)
func (s *Store) givePresetLocked(m *Member, id string, as bool) {
	m.FamilyPreset, m.Exceptions = id, nil
	if m.role() != RoleChild {
		return
	}
	k := &KidSettings{Preset: presetFor(m)}
	if m.Kid != nil && as {
		for sw, on := range m.Kid.Features {
			if sw == "sos" {
				k.Features = map[string]bool{sw: on}
			}
		}
	}
	m.Kid = k
}

// ChangePreset renames a preset or sets permissions in it ("" for as in what it's made from).
// Everyone who has it follows at once.
func (s *Store) ChangePreset(id, name string, set map[string]string) (*FamilyPreset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.presetLocked(id)
	if p == nil {
		return nil, ErrNotFound
	}
	next := *p
	var err error
	if name != "" {
		if next.Name, err = s.presetNameLocked(name, id); err != nil {
			return nil, err
		}
	}
	all := map[string]string{}
	maps.Copy(all, p.Changes)
	maps.Copy(all, set)
	if next.Changes, err = cleanPresetChanges(p.Base, all); err != nil {
		return nil, err
	}
	*p = next
	return &next, s.saveLocked()
}

// DeletePreset removes one. Whoever had it goes back to what it was made from, with what's set for
// them alone kept.
func (s *Store) DeletePreset(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.presetLocked(id) == nil {
		return ErrNotFound
	}
	s.d.Presets = slices.DeleteFunc(slices.Clone(s.d.Presets), func(p FamilyPreset) bool { return p.ID == id })
	return s.saveLocked()
}

// GivePreset gives someone a family preset, making them the kind of person it's for.
func (s *Store) GivePreset(member, id string, byOwner bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, p := s.d.Members[member], s.presetLocked(id)
	if m == nil || p == nil {
		return ErrNotFound
	}
	if !takesExceptions(m) {
		return ErrBadRequest
	}
	if m.Admin && !byOwner {
		return ErrNeedsOwner // it isn't an admin's preset, so it would take that away
	}
	m.Admin, m.PasswordAllowed = false, false
	switch p.Base {
	case PresetAdult:
		m.Role = RoleParent
	case PresetGrandparent:
		m.Role = RoleGrandparent
	case PresetFriend:
		m.Role = RoleFriend
	case PresetTeenager, PresetOlderChild, PresetYoungerChild:
		m.Role, m.PasswordAllowed = RoleChild, p.Base != PresetYoungerChild
		m.Kid = &KidSettings{Preset: map[string]string{PresetTeenager: "teen", PresetOlderChild: "older", PresetYoungerChild: "younger"}[p.Base]}
	}
	s.givePresetLocked(m, id, false)
	return s.saveLocked()
}

// ---- HTTP (admins)

type presetView struct {
	FamilyPreset
	BaseName string   `json:"baseName"`
	People   []string `json:"people"` // who has it, by name
}

func (s *Server) presetViews() []presetView {
	s.store.mu.RLock()
	defer s.store.mu.RUnlock()
	out := []presetView{}
	for _, p := range s.store.d.Presets {
		v := presetView{p, policyPresetNames[p.Base], []string{}}
		for _, m := range s.store.d.Members {
			if m.FamilyPreset == p.ID {
				v.People = append(v.People, m.Name)
			}
		}
		slices.Sort(v.People)
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b presetView) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out
}

func writePresetError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "no such preset")
	case errors.Is(err, errBadPreset):
		writeError(w, http.StatusBadRequest, strings.TrimPrefix(err.Error(), errBadPreset.Error()+": "))
	default:
		writeError(w, http.StatusInternalServerError, "could not save")
	}
}

// GET /api/admin/presets: the family's own, and the built-in ones to start from.
func (s *Server) handlePresets(w http.ResponseWriter, r *http.Request) {
	type base struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	bases := []base{}
	for _, p := range policyPresets {
		bases = append(bases, base{p, policyPresetNames[p]})
	}
	writeJSON(w, http.StatusOK, map[string]any{"presets": s.presetViews(), "bases": bases})
}

// POST /api/admin/presets {name, from: a preset's id} or {name, person: a member's id}
func (s *Server) handleAddPreset(w http.ResponseWriter, r *http.Request) {
	var body struct{ Name, From, Person string }
	if !readJSON(w, r, &body) {
		return
	}
	p, err := s.store.AddPreset(body.Name, body.From, body.Person)
	if err != nil {
		writePresetError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// GET and PUT /api/admin/presets/{id} {name?, set?}: what someone with it can do.
func (s *Server) handlePreset(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if r.Method != http.MethodGet {
		var body struct {
			Name string            `json:"name"`
			Set  map[string]string `json:"set"`
		}
		if !readJSON(w, r, &body) {
			return
		}
		if _, err := s.store.ChangePreset(id, body.Name, body.Set); err != nil {
			writePresetError(w, err)
			return
		}
	}
	for _, p := range s.presetViews() {
		if p.ID == id {
			writeJSON(w, http.StatusOK, map[string]any{"id": p.ID, "name": p.Name, "presetName": p.BaseName, "people": p.People,
				"areas": s.permissionAreas(PolicySubject{Preset: p.Base, Overrides: p.Changes}, PolicySubject{Preset: p.Base}, p.Changes)})
			return
		}
	}
	writePresetError(w, ErrNotFound)
}

func (s *Server) handleDeletePreset(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeletePreset(r.PathValue("id")); err != nil {
		writePresetError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
