package main

// What each family display (a TV or wall tablet) may do, set per display by a grown-up in
// Settings → Modules → Family display. A display is a shared screen, not a person: it never
// gets an admin's authority, and Steward on it acts only as far as the display itself may
// (nobody standing in front of it is assumed to be anyone in particular).
//
// Each part is Edit (tick off, add and change, as displays always could), View (show it, change
// nothing) or Off (not shown, not asked for). The server holds the line, for the display's own
// requests and for Steward's on it; the TV simply hides what it may not use.

import (
	"net/http"
	"slices"
	"strings"
)

// The parts a display's access can be set for, in the order the settings show them.
var displayParts = []struct{ ID, Name string }{
	{"calendar", "Calendar"},
	{"todos", "To-dos and lists"},
	{"chores", "Chores"},
	{"routines", "Routines"},
	{"meals", "Meals"},
	{"agents", "Steward"},
}

const (
	ScreenEdit = "edit"
	ScreenView = "view"
	ScreenOff  = "off"
)

// screenLevel: this display's setting for a part (Edit unless someone changed it).
func (m *Member) screenLevel(part string) string {
	if m == nil || !m.Display {
		return ScreenEdit
	}
	if l, ok := m.ScreenLevels[part]; ok && (l == ScreenView || l == ScreenOff) {
		return l
	}
	return ScreenEdit
}

// displayPartFor is the part a request belongs to ("" for anything else).
func displayPartFor(path string) string {
	under := func(p ...string) bool {
		return slices.ContainsFunc(p, func(x string) bool { return path == x || strings.HasPrefix(path, x+"/") })
	}
	switch {
	case under("/api/events", "/api/calendar"):
		return "calendar"
	case under("/api/lists", "/api/tasks"):
		return "todos"
	case under("/api/chores", "/api/rewards", "/api/habits", "/api/barters"):
		return "chores"
	case under("/api/routines"):
		return "routines"
	case under("/api/meals", "/api/recipes", "/api/pantry", "/api/mealplan"):
		return "meals"
	case under("/api/assistant", "/api/steward"):
		return "agents"
	}
	return ""
}

// displayRefuses is why a display may not make this request ("" if it may): Off parts aren't
// even read, View parts are read but not changed. Steward is a conversation: View lets the TV
// ask it things (Steward's own actions are then held to the other parts' settings).
func displayRefuses(me *Member, method, path string) string {
	if me == nil || !me.Display {
		return ""
	}
	part := displayPartFor(path)
	if part == "" {
		return ""
	}
	name := part
	for _, p := range displayParts {
		if p.ID == part {
			name = p.Name
		}
	}
	switch me.screenLevel(part) {
	case ScreenOff:
		return name + " is switched off for this display"
	case ScreenView:
		if method != http.MethodGet && method != http.MethodHead && part != "agents" {
			return "this display can show " + name + ", not change it (a grown-up can change that in Settings → Modules → Family display)"
		}
	}
	return ""
}

// The list for the settings: each display, with its setting for each part.
func (s *Store) displayAccessList() []map[string]any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []map[string]any{}
	for _, m := range s.d.Members {
		if !m.Display {
			continue
		}
		lv := map[string]string{}
		for _, p := range displayParts {
			lv[p.ID] = m.screenLevel(p.ID)
		}
		out = append(out, map[string]any{"id": m.ID, "name": m.Name, "levels": lv})
	}
	slices.SortFunc(out, func(a, b map[string]any) int { return strings.Compare(a["name"].(string), b["name"].(string)) })
	return out
}

func (s *Store) setScreenLevels(id string, levels map[string]string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.d.Members[id]
	if !ok || !m.Display {
		return false
	}
	if m.ScreenLevels == nil {
		m.ScreenLevels = map[string]string{}
	}
	for _, p := range displayParts {
		if l, ok := levels[p.ID]; ok {
			if l == ScreenEdit {
				delete(m.ScreenLevels, p.ID) // the usual: nothing to keep
			} else {
				m.ScreenLevels[p.ID] = l
			}
		}
	}
	_ = s.saveLocked()
	return true
}

// GET /api/display/access: each display's access, and the parts (grown-ups).
// PUT /api/display/access/{id} {levels: {part: edit|view|off}}: change one display's.
func (s *Server) handleDisplayAccess(w http.ResponseWriter, r *http.Request, me *Member) {
	if me.Display || !mayControlDisplays(me) {
		writeError(w, http.StatusForbidden, "only grown-ups set what a display may do")
		return
	}
	if r.Method == http.MethodGet {
		parts := []map[string]string{}
		for _, p := range displayParts {
			parts = append(parts, map[string]string{"id": p.ID, "name": p.Name})
		}
		writeJSON(w, http.StatusOK, map[string]any{"displays": s.store.displayAccessList(), "parts": parts})
		return
	}
	var body struct {
		Levels map[string]string `json:"levels"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	for part, l := range body.Levels {
		known := slices.ContainsFunc(displayParts, func(p struct{ ID, Name string }) bool { return p.ID == part })
		if !known || (l != ScreenEdit && l != ScreenView && l != ScreenOff) {
			writeError(w, http.StatusBadRequest, "each part is edit, view or off")
			return
		}
	}
	if !s.store.setScreenLevels(r.PathValue("id"), body.Levels) {
		writeError(w, http.StatusNotFound, "no such display")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"displays": s.store.displayAccessList()})
}

// displayAccess: this display's level for each part, for the TV to hide or lock what it may
// not change (nil for anyone who isn't a display).
func (m *Member) displayAccess() map[string]string {
	if m == nil || !m.Display {
		return nil
	}
	out := map[string]string{}
	for _, p := range displayParts {
		out[p.ID] = m.screenLevel(p.ID)
	}
	return out
}
