package main

// Calendar layers: everyone has the family calendar and their own, plus any outside
// calendars the family added, and the routines of the day. Each can be ticked on or off in
// Calendar, and what's unticked is kept with the person's account, so it's the same on their
// phone, tablet and the web. Hiding a calendar only hides it from that person's view: it
// never changes who may see an event (calendar_personal.go decides that, before this).

import (
	"net/http"
	"slices"
	"strings"
)

// layerOf: the calendar an event is on.
func layerOf(o Occurrence) string {
	switch {
	case o.Layer != "":
		return o.Layer
	case o.Personal:
		return "personal:" + o.by
	}
	return "family"
}

// calendarLayers sets each event's layer and lists the calendars [me] can tick on or off:
// the family's, their own, the outside ones, other people's they can see something on here,
// and routines; with the ones they've hidden.
func (s *Server) calendarLayers(me *Member, events []Occurrence) ([]map[string]string, []string) {
	cals := []map[string]string{{"id": "family", "name": "Family"}}
	if !me.Display && me.ID != "admin" {
		cals = append(cals, map[string]string{"id": "personal:" + me.ID, "name": "My calendar"})
	}
	seen := map[string]bool{"family": true, "personal:" + me.ID: true}
	for _, f := range s.store.Feeds() {
		id := "feed:" + f.ID
		seen[id] = true
		cals = append(cals, map[string]string{"id": id, "name": f.Name, "color": f.Color})
	}
	for i := range events {
		events[i].Layer = layerOf(events[i])
		if id := events[i].Layer; !seen[id] {
			seen[id] = true
			name := "Someone's calendar"
			if m, ok := s.store.MemberByID(strings.TrimPrefix(id, "personal:")); ok {
				name = m.Name + "'s calendar"
			}
			cals = append(cals, map[string]string{"id": id, "name": name})
		}
	}
	if s.store.Modules().Enabled["routines"] || s.store.Modules().Enabled["tasks"] {
		cals = append(cals, map[string]string{"id": "routines", "name": "Routines"})
	}
	hidden := []string{}
	if m, ok := s.store.MemberByID(me.ID); ok && m.CalHidden != nil {
		hidden = m.CalHidden
	}
	return cals, hidden
}

// PUT /api/me/calendars {id, shown}: tick one calendar on or off for this person. One at a
// time, so two devices changing different calendars don't undo each other.
func (s *Server) handleCalendarShown(w http.ResponseWriter, r *http.Request, me *Member) {
	var body struct {
		ID    string `json:"id"`
		Shown bool   `json:"shown"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	id := strings.TrimSpace(body.ID)
	if id == "" || len(id) > 120 || !(id == "family" || id == "routines" || strings.HasPrefix(id, "personal:") || strings.HasPrefix(id, "feed:")) {
		writeError(w, http.StatusBadRequest, "no such calendar")
		return
	}
	hidden, ok := s.store.setCalHidden(me.ID, id, !body.Shown)
	if !ok {
		writeError(w, http.StatusForbidden, "only people with their own sign-in keep calendar choices")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"hidden": hidden})
}

func (s *Store) setCalHidden(member, id string, hide bool) ([]string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.d.Members[member]
	if !ok {
		return nil, false
	}
	m.CalHidden = slices.DeleteFunc(m.CalHidden, func(x string) bool { return x == id })
	if hide && len(m.CalHidden) < 100 {
		m.CalHidden = append(m.CalHidden, id)
	}
	_ = s.saveLocked()
	return append([]string{}, m.CalHidden...), true
}
