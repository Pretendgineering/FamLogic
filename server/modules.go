package main

import (
	"net/http"
	"slices"
)

// FamLogic is modular: each family switches on what it wants at first setup (and
// can change it later in Settings → Modules). Apps learn what's on from the
// server's features ("module:<id>") and hide the rest. The modules themselves, and which part
// of the server belongs to each, are in module_registry.go.

// ModuleSettings are the family's choices.
type ModuleSettings struct {
	Enabled   map[string]bool `json:"enabled"`
	SetupDone bool            `json:"setupDone"`
	// APISwitch: saved since "AI & API access" had its own switch. Before, Steward's switch also
	// let keys in, so a family that had it on keeps its keys working.
	APISwitch bool `json:"apiSwitch,omitempty"`
}

// modulesLocked returns the family's module settings. A data file from before
// modules existed is an existing family: location on, setup done.
// A brand-new server (nobody joined yet) shows the first-run setup.
func (s *Store) modulesLocked() ModuleSettings {
	if s.d.Modules != nil {
		m := *s.d.Modules
		m.Enabled = withMaintenance(withTaskParts(m.Enabled))
		if !m.APISwitch && m.Enabled["agents"] && !m.Enabled["api"] {
			m.Enabled = cloneBoolMap(m.Enabled)
			m.Enabled["api"] = true
		}
		return m
	}
	if len(s.d.Members) > 0 {
		return ModuleSettings{Enabled: map[string]bool{"thereabouts": true}, SetupDone: true}
	}
	on := map[string]bool{}
	for _, m := range allModules {
		if m.Available && m.Default {
			on[m.ID] = true
		}
	}
	return ModuleSettings{Enabled: withTaskParts(on)}
}

var taskParts = []string{"todos", "chores", "routines"}

// withTaskParts: Tasks and its parts are on or off together. A family from before Tasks
// with any of To-Do, Chores or Routines on has Tasks, and so all three.
func withTaskParts(en map[string]bool) map[string]bool {
	on := en["tasks"]
	for _, p := range taskParts {
		on = on || en[p]
	}
	if !on {
		return en
	}
	out := cloneBoolMap(en)
	out["tasks"] = true
	for _, p := range taskParts {
		out[p] = true
	}
	return out
}

// withMaintenance: Maintenance is on whenever Home care or Vehicles is (they're its areas, each
// still switched on its own); on alone, it keeps the family's other things.
func withMaintenance(en map[string]bool) map[string]bool {
	if en["maintenance"] || !(en["homestead"] || en["garage"]) {
		return en
	}
	out := cloneBoolMap(en)
	out["maintenance"] = true
	return out
}

func (s *Store) Modules() ModuleSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	m := s.modulesLocked()
	m.Enabled = cloneBoolMap(m.Enabled)
	return m
}

// ModuleOn reports whether a module is switched on (and available).
func (s *Store) ModuleOn(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.modulesLocked().Enabled[id]
}

// SetModules saves the family's choices. Unknown ids are ignored; modules that
// aren't built yet can be chosen in advance and switch on when they arrive.
func (s *Store) SetModules(enabled map[string]bool, setupDone bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	clean := map[string]bool{}
	for id, on := range enabled {
		if _, known := moduleCatalogByID(id); on && known {
			clean[id] = true
		}
	}
	// Tasks switches its parts; an older app that sends only the parts switches Tasks by them.
	tasks, asked := enabled["tasks"]
	if !asked {
		for _, p := range taskParts {
			tasks = tasks || enabled[p]
		}
	}
	for _, id := range append([]string{"tasks"}, taskParts...) {
		delete(clean, id)
		if tasks {
			clean[id] = true
		}
	}
	s.d.Modules = &ModuleSettings{Enabled: clean, SetupDone: setupDone || s.modulesLocked().SetupDone, APISwitch: true}
	return s.saveLocked()
}

func cloneBoolMap(m map[string]bool) map[string]bool {
	out := make(map[string]bool, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// moduleFeatures are the "module:<id>" features for modules that are on and available.
func (s *Store) moduleFeatures() []string {
	set := s.Modules()
	var out []string
	for _, m := range allModules {
		if m.Available && set.Enabled[m.ID] {
			out = append(out, "module:"+m.ID)
		} else if set.Enabled[m.ID] {
			out = append(out, "soon:"+m.ID) // switched on, still being built: apps show a placeholder
		}
	}
	return out
}

// ---- HTTP

type moduleView struct {
	ModuleInfo
	Enabled bool `json:"enabled"`
}

func (s *Server) handleAdminModules(w http.ResponseWriter, r *http.Request) {
	set := s.store.Modules()
	out := make([]moduleView, 0, len(allModules))
	for _, m := range allModules {
		out = append(out, moduleView{m.ModuleInfo, set.Enabled[m.ID]})
	}
	s.store.mu.RLock()
	clock := s.store.d.Clock
	s.store.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{"modules": out, "setupDone": set.SetupDone, "clock": clock})
}

func (s *Server) handleAdminSetModules(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled   map[string]bool `json:"enabled"`
		SetupDone bool            `json:"setupDone"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := s.store.SetModules(body.Enabled, body.SetupDone); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save")
		return
	}
	s.handleAdminModules(w, r)
}

// The app's own module switches (Settings → Look and Feel): everyone can see
// what's on; an admin can switch modules on or off for the whole family.
func (s *Server) handleDeviceModules(w http.ResponseWriter, r *http.Request, me *Member) {
	s.handleAdminModules(w, r)
}

func (s *Server) handleDeviceSetModules(w http.ResponseWriter, r *http.Request, me *Member) {
	if me.access() != AccessAdmin {
		writeError(w, http.StatusForbidden, "only an admin can switch modules for the family")
		return
	}
	var body struct {
		Enabled map[string]bool `json:"enabled"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	// Only what's sent changes: the app's Tools page sends the one it switched, and everything
	// else stays as it was (before 0.93 the rest went off).
	merged := s.store.Modules().Enabled
	for id, on := range body.Enabled {
		merged[id] = on
		if slices.Contains(taskParts, id) {
			merged["tasks"] = on // a part switches Tasks, and so the others
		}
	}
	if err := s.store.SetModules(merged, true); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save")
		return
	}
	s.handleAdminModules(w, r)
}
