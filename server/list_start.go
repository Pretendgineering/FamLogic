package main

// A list that starts on arriving somewhere: "Cabin opening" starts once someone it's for gets
// to the cabin; until then it waits (its items aren't in Mine, and their own place reminders
// don't go off). It starts once: the day is kept (front matter started), so leaving and coming
// back doesn't start it again. Starting isn't a reminder or a presence notice: nothing is sent,
// the list is simply there to do. (Routines have their own starts: routine_conditions.go.)

import (
	"net/http"
	"slices"
	"strings"
	"time"
)

// listsArrive: someone arrived at a place: start the lists waiting for them to get there.
func (s *Server) listsArrive(memberID, placeName string) {
	if s.lists == nil || !s.store.Modules().Enabled["todos"] {
		return
	}
	members := s.store.Members()
	i := slices.IndexFunc(members, func(m Member) bool { return m.ID == memberID })
	if i < 0 || members[i].Display {
		return
	}
	me := &members[i]
	all := s.lists.all(members)
	for _, l := range all {
		if !l.Waiting || !placeIn(l.StartArrive, placeName) || !s.listStartsFor(me, l, all) {
			continue
		}
		s.startList(l.ID, me.ID)
	}
}

// listStartsFor: whether m's arriving starts the list: it's for them (or for everyone, and they
// can see it), not someone else's own list.
func (s *Server) listStartsFor(m *Member, l List, all []List) bool {
	if !l.forAnyone() && !slices.Contains(l.Who, m.ID) {
		return false
	}
	if len(l.Who) == 0 && (m.role() == RoleDependent || m.role() == RoleFriend) {
		return false
	}
	return canSeeList(m, l) && !s.othersOwnList(m, l, all)
}

// startList marks a waiting list started (once: a list started already is left alone).
func (s *Server) startList(id, by string) {
	s.lists.mu.Lock()
	n, _, err := s.lists.find(id)
	if err == nil {
		if v, _ := n.field("started"); v == "" {
			err = noteWriteFront(n, [][2]string{{"started", familyDay(time.Now()).Format("2006-01-02")}, {"started_by", by}})
		}
	}
	s.lists.mu.Unlock()
	if err == nil {
		taskChanges.ring()
	}
}

// startIfThere starts a waiting list if someone it's for is at one of its places already.
func (s *Server) startIfThere(id string) {
	members := s.store.Members()
	l, err := s.lists.get(id, members)
	if err != nil || !l.Waiting {
		return
	}
	all := s.lists.all(members)
	for i := range members {
		if s.listStartsFor(&members[i], l, all) && s.atPlace(members[i], l.StartArrive) {
			s.startList(l.ID, members[i].ID)
			return
		}
	}
}

// PUT /api/lists/{id}/start {arrive?, ends?, endLeave?}: when the list starts and ends (each
// left out stays as it is). arrive: it waits until someone it's for gets to one of these places
// (empty: it doesn't wait); setting it makes it wait again, unless one of them is there already:
// then it starts now. ends (YYYY-MM-DD or YYYY-MM-DD HH:MM, "" for none) and endLeave (places):
// it ends then, or when someone it's for leaves one of them, its items not done ending with it
// (task_conditions.go); changing either opens it again. Whoever may change the list sets them,
// from places they can see.
func (s *Server) handleListStart(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.listsSetup(w, me) {
		return
	}
	l, ok := s.visibleList(w, r, me)
	if !ok || !sharedMayChange(w, l) {
		return
	}
	if !me.may("todos/edit_shared") {
		writeError(w, http.StatusForbidden, "ask a grown-up")
		return
	}
	if l.Kind == "routine" {
		writeError(w, http.StatusBadRequest, "a routine has its own starts and ends")
		return
	}
	var body struct {
		Arrive   *[]string `json:"arrive"`
		Ends     *string   `json:"ends"`
		EndLeave *[]string `json:"endLeave"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	var fields [][2]string
	if body.Arrive != nil {
		names, msg := s.placeNames(me, *body.Arrive)
		if msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
		fields = append(fields, [2]string{"start_arrive", placesField(names)}, [2]string{"started", ""}, [2]string{"started_by", ""})
	}
	if body.Ends != nil {
		v := strings.Join(strings.Fields(*body.Ends), " ")
		if !validCond(v) {
			writeError(w, http.StatusBadRequest, "ends is a day (YYYY-MM-DD), or a day and a time (YYYY-MM-DD HH:MM)")
			return
		}
		fields = append(fields, [2]string{"ends", v}, [2]string{"ended", ""})
	}
	if body.EndLeave != nil {
		names, msg := s.placeNames(me, *body.EndLeave)
		if msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
		fields = append(fields, [2]string{"end_leave", placesField(names)}, [2]string{"ended", ""})
	}
	if len(fields) > 0 {
		s.lists.mu.Lock()
		n, _, err := s.lists.find(l.ID)
		if err == nil {
			err = noteWriteFront(n, fields)
		}
		s.lists.mu.Unlock()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "couldn't save")
			return
		}
	}
	// Someone it's for is there already: it starts now.
	members := s.store.Members()
	got, _ := s.lists.get(l.ID, members)
	if got.Waiting && body.Arrive != nil {
		s.startIfThere(l.ID)
	}
	s.taskEndsAt(time.Now()) // an end already gone by
	got, _ = s.lists.get(l.ID, members)
	taskChanges.ring()
	s.writeList(w, me, got)
}
