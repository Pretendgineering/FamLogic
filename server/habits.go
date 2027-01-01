package main

// Deductions: the other side of rewards. Parents list habits to work on, each with
// a number of points ("Left toys out: 5"); a parent taps one for a child and the
// points come off, with a note to the child saying why. Points never go below zero.

import (
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"
)

type Habit struct {
	ID     string   `json:"id"`
	Title  string   `json:"title"`
	Points int      `json:"points"`
	Who    []string `json:"who"` // the children it's for ([] = all of them)
}

// EventPointsTaken goes to the child: a parent took points off (Title says why).
const EventPointsTaken = "points_taken"

func (s *Store) Habits() []Habit {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := append([]Habit{}, s.d.Habits...)
	for i := range out {
		if out[i].Who == nil {
			out[i].Who = []string{}
		}
	}
	return out
}

func (s *Store) AddHabit(title string, points int, who []string) (Habit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if who == nil {
		who = []string{}
	}
	h := Habit{ID: "h" + randomString(8), Title: title, Points: points, Who: who}
	s.d.Habits = append(s.d.Habits, h)
	return h, s.saveLocked()
}

func (s *Store) DeleteHabit(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.d.Habits, func(h Habit) bool { return h.ID == id })
	if i < 0 {
		return ErrNotFound
	}
	s.d.Habits = slices.Delete(s.d.Habits, i, i+1)
	return s.saveLocked()
}

// mayChangePoints: who puts points on to-dos (parents). Goes when To-dos moves to Decide.
func mayChangePoints(me *Member) bool { return me.role() == RoleParent }

// POST /api/habits {title, points, who}: a parent adds a deduction.
func (s *Server) handleAddHabit(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.choreSetup(w, me) {
		return
	}
	if !me.may("chores/adjust_points") {
		writeError(w, http.StatusForbidden, "only a parent sets deductions")
		return
	}
	var body struct {
		Title  string   `json:"title"`
		Points int      `json:"points"`
		Who    []string `json:"who"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	title := strings.TrimSpace(body.Title)
	if title == "" || utf8.RuneCountInString(title) > 60 {
		writeError(w, http.StatusBadRequest, "a deduction needs a name (60 characters at most)")
		return
	}
	if body.Points < 1 || body.Points > 1000 {
		writeError(w, http.StatusBadRequest, "a deduction takes 1 to 1000 points")
		return
	}
	h, err := s.store.AddHabit(title, body.Points, body.Who)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not save")
		return
	}
	writeJSON(w, http.StatusOK, h)
}

// DELETE /api/habits/{id} (or POST …/delete).
func (s *Server) handleDeleteHabit(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.choreSetup(w, me) {
		return
	}
	if !me.may("chores/adjust_points") {
		writeError(w, http.StatusForbidden, "only a parent sets deductions")
		return
	}
	if err := s.store.DeleteHabit(r.PathValue("id")); err != nil {
		writeError(w, http.StatusNotFound, "no such deduction")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/habits/{id}/apply {memberId}: a parent takes the points off a child.
func (s *Server) handleApplyHabit(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.choreSetup(w, me) {
		return
	}
	if !me.may("chores/adjust_points") {
		writeError(w, http.StatusForbidden, "only a parent can take points away")
		return
	}
	var body struct {
		MemberID string `json:"memberId"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	habits := s.store.Habits()
	i := slices.IndexFunc(habits, func(h Habit) bool { return h.ID == r.PathValue("id") })
	if i < 0 {
		writeError(w, http.StatusNotFound, "no such deduction")
		return
	}
	h := habits[i]
	kid, ok := s.store.MemberByID(body.MemberID)
	if !ok || kid.Display || isAdult(kid) {
		writeError(w, http.StatusBadRequest, "points come off a child")
		return
	}
	if len(h.Who) > 0 && !slices.Contains(h.Who, kid.ID) {
		writeError(w, http.StatusBadRequest, "that deduction isn't for "+kid.Name)
		return
	}
	left, err := s.store.AddStars(kid.ID, -h.Points)
	if err != nil {
		writeError(w, http.StatusNotFound, "no such person")
		return
	}
	s.store.ChoreEvents([]string{kid.ID}, Event{Type: EventPointsTaken, MemberID: me.ID, Name: me.Name, Title: h.Title, Level: h.Points})
	writeJSON(w, http.StatusOK, map[string]any{"stars": left})
}
