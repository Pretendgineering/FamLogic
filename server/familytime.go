package main

// The family's time zone and clock style. Event times in notes are plain local
// times ("2026-12-05T15:30"), so the server has to know which zone they're in. In
// Docker that's TZ when it's set; otherwise the family's own setting (picked up from
// the first grown-up's browser), so a server left on UTC still shows 3:30 as 3:30.

import (
	"log"
	"net/http"
	"os"
	"time"
)

// zoneFromEnv: TZ was given to the container, which always wins.
func zoneFromEnv() bool { return os.Getenv("TZ") != "" }

// applyFamilyZone makes the family's zone the server's local time. Only called at
// start-up and when a grown-up changes it.
func applyFamilyZone(name string) {
	if zoneFromEnv() || name == "" {
		return
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		log.Printf("time zone %q: %v", name, err)
		return
	}
	time.Local = loc
}

// clockStyle: "12", "24", or "" (each device follows its region).
func clockStyle(v string) string {
	if v == "12" || v == "24" {
		return v
	}
	return ""
}

func (s *Server) familyTime() map[string]any {
	s.store.mu.RLock()
	defer s.store.mu.RUnlock()
	return map[string]any{"timeZone": time.Local.String(), "saved": s.store.d.TimeZone, "fromEnv": zoneFromEnv(), "clock": s.store.d.Clock}
}

// GET /api/family/time: the family's zone and clock style.
func (s *Server) handleFamilyTime(w http.ResponseWriter, r *http.Request, me *Member) {
	writeJSON(w, http.StatusOK, s.familyTime())
}

// PUT /api/family/time {timeZone?, clock?}: grown-ups set these.
func (s *Server) handleSetFamilyTime(w http.ResponseWriter, r *http.Request, me *Member) {
	if !isAdult(me) {
		writeError(w, http.StatusForbidden, "a grown-up sets this")
		return
	}
	var body struct {
		TimeZone *string `json:"timeZone"`
		Clock    *string `json:"clock"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.TimeZone != nil && *body.TimeZone != "" {
		if _, err := time.LoadLocation(*body.TimeZone); err != nil {
			writeError(w, http.StatusBadRequest, "that isn't a time zone this server knows")
			return
		}
	}
	s.store.mu.Lock()
	if body.TimeZone != nil {
		s.store.d.TimeZone = *body.TimeZone
	}
	if body.Clock != nil {
		s.store.d.Clock = clockStyle(*body.Clock)
	}
	zone := s.store.d.TimeZone
	err := s.store.saveLocked()
	s.store.mu.Unlock()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save")
		return
	}
	if body.TimeZone != nil {
		applyFamilyZone(zone)
	}
	writeJSON(w, http.StatusOK, s.familyTime())
}

func (s *Server) familyClock() string {
	s.store.mu.RLock()
	defer s.store.mu.RUnlock()
	return s.store.d.Clock
}
