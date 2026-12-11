package main

import (
	"net/http"
	"slices"
)

// FamLogic is modular: each family switches on what it wants at first setup (and
// can change it later in Settings → Modules). Apps learn what's on from the
// server's features ("module:<id>") and hide the rest.

// ModuleInfo describes one module. Available is false while it's still being built.
type ModuleInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"` // plain and clear: "Chat", "Calendar", "Meals"
	Description string `json:"description"`
	Available   bool   `json:"available"`
	// On by default for a new family (once available).
	Default bool `json:"default"`
	// PartOf: a part of another module, switched with it and not on its own ("tasks" for
	// To-Do, Chores and Routines). Kept as modules so stored settings, children's levels and
	// older apps (which ask for "module:todos") keep working.
	PartOf string `json:"partOf,omitempty"`
	// Group: where it's found. "maintenance": an area of Maintenance (with its own switch);
	// "tools": a tool, opened on its own from Tools (switched on and off there).
	Group string `json:"group,omitempty"`
}

// Modules, in the order the console shows them. Keep ids stable: they're stored.
var allModules = []ModuleInfo{
	{"thereabouts", "Map", "Family map, SOS, check-ins, fences and trips.", true, true, "", ""},
	{"chat", "Chat", "Family, group and one-to-one chat.", true, true, "", ""},
	{"calendar", "Calendar", "The family's shared calendar, with outside calendars too.", true, true, "", ""},
	{"tasks", "Tasks", "Everything to do in one place: to-dos and checklists, chores with points, and routines that come round at their times.", true, true, "", ""},
	{"todos", "Checklists", "One-off jobs, errands and projects, and shared lists.", true, true, "tasks", ""},
	{"chores", "Chores", "Chores, with optional stars.", true, true, "tasks", ""},
	{"routines", "Routines", "Checklists that change with the day.", true, true, "tasks", ""},
	{"meals", "Meals", "Meal plans and recipes.", true, false, "", ""},
	{"display", "Family Display", "The family's day on the TV or a wall tablet: what's on, routines, meals, quiet time and messages from a phone.", true, false, "", ""},
	{"agents", "Steward", "Your family's built-in AI helper: tell it what to add, change or remove.", true, false, "", ""},
	// 0.93: keys for an agent of your own (Hermes, OpenClaw, Claude Desktop…) over MCP and the
	// HTTP API, on their own switch, so they work with Steward off.
	{"api", "AI & API access", "Keys for your own AI agent (Hermes, OpenClaw, Claude Desktop, any MCP client) or scripts, with or without Steward.", true, false, "", ""},
	// Coming soon: they can be switched on now (a placeholder, and Assistant can keep
	// their notes in the vault already) and fill in as each is built.
	{"outings", "Health", "Walks, runs and rides, steps, meals and macros, and health data from phones and watches.", false, false, "", ""},
	{"garage", "Vehicles", "Each vehicle, RV, boat or trailer: its services, costs and reminders.", true, false, "", "maintenance"},
	{"ledger", "Budget", "Bills, spending, groceries and paying off debt.", false, false, "", ""},
	{"profiles", "Profiles", "Everyone's allergies, medicines, sleep, likes and emergency contacts, the pets, and the family's address book; a page for sitters.", true, false, "", ""},
	{"meetings", "Family Meetings", "Family meetings: a short agenda to click through together on the TV, handing out jobs (or asking for volunteers) and keeping notes.", true, false, "", "tools"},
	{"homestead", "Home Care", "What your home has, and the upkeep it needs: trash day, filters, alarms, gutters, as chores and on the calendar.", true, false, "", "maintenance"},
	// 0.91: Maintenance gathers Home care, Vehicles and everything else the family looks after
	// (appliances, computers, servers, their own kinds). It's on whenever either of those is.
	{"maintenance", "Maintenance", "Everything the family looks after in one place: homes, vehicles, appliances, computers and more, with what's coming up, costs and history.", true, false, "", ""},
	// Tools: small things opened on their own.
	{"fuel", "Fuel & Mileage", "Log fill-ups and see mileage, economy and fuel spending for each vehicle.", true, false, "", "tools"},
	{"progress", "Progress Tracker", "Track numbers over time toward a goal: savings, reading minutes, weight, practice.", true, false, "", "tools"},
	// 0.99.7: alerts from the US National Weather Service for places each person chooses.
	{"weatheralerts", "Weather Alerts", "Official weather warnings for where you are, your places and family who share their location with you (United States).", true, false, "", "tools"},
	// 0.99.14: how long each kids' tablet's apps were used, and questions for more time (parents).
	{"screentime", "Screen Time", "Each kids' tablet's minutes per app, the last 30 days, and answering \"Ask for more time\".", true, false, "", "tools"},
}

func moduleCatalogByID(id string) (ModuleInfo, bool) {
	for _, m := range allModules {
		if m.ID == id {
			return m, true
		}
	}
	return ModuleInfo{}, false
}

// ModuleSettings are the family's choices.
type ModuleSettings struct {
	Enabled   map[string]bool `json:"enabled"`
	SetupDone bool            `json:"setupDone"`
	// APISwitch: saved since "AI & API access" had its own switch. Before, Steward's switch also
	// let keys in, so a family that had it on keeps its keys working.
	APISwitch bool `json:"apiSwitch,omitempty"`
}

func moduleKnown(id string) bool {
	return slices.ContainsFunc(allModules, func(m ModuleInfo) bool { return m.ID == id })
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
		if on && moduleKnown(id) {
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
		out = append(out, moduleView{m, set.Enabled[m.ID]})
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
