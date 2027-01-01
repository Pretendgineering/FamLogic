package main

// The family's time zone and clock style. Event times in notes are plain local
// times ("2026-12-05T15:30"), so the server has to know which zone they're in. In
// Docker that's TZ when it's set; otherwise the family's own setting (picked up from
// the first grown-up's browser), so a server left on UTC still shows 3:30 as 3:30.

import (
	"log"
	"net/http"
	"os"
	"sync/atomic"
	"time"
)

// dayEndMin: when the family's day ends, in minutes after midnight (0: midnight; at most 06:00).
var dayEndMin atomic.Int32

// setDayEnds takes the family's "day ends" setting ("" or HH:MM, before 06:00).
func setDayEnds(v string) {
	m := 0
	if v != "" && clockOnly.MatchString(v) {
		m = clockMinutes(v)
	}
	if m > 6*60 {
		m = 0
	}
	dayEndMin.Store(int32(m))
}

func dayEndMinutes() int { return int(dayEndMin.Load()) }

// familyDay: the family's date at t (the day before until the day ends), at midnight.
func familyDay(t time.Time) time.Time {
	d := t.Add(-time.Duration(dayEndMinutes()) * time.Minute)
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, t.Location())
}

// dayMinutes: t as minutes into the family's day, counted from that day's midnight (so 1am,
// with the day ending at 3am, is 25:00 of the day before).
func dayMinutes(t time.Time) int {
	m := t.Hour()*60 + t.Minute()
	if m < dayEndMinutes() {
		m += 24 * 60
	}
	return m
}

// validDayEnds: "" or HH:MM no later than 06:00.
func validDayEnds(v string) bool {
	return v == "" || (clockOnly.MatchString(v) && clockMinutes(v) <= 6*60)
}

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
	return map[string]any{"timeZone": time.Local.String(), "saved": s.store.d.TimeZone, "fromEnv": zoneFromEnv(), "clock": s.store.d.Clock, "dayEnds": s.store.d.DayEnds}
}

// GET /api/family/time: the family's zone and clock style.
func (s *Server) handleFamilyTime(w http.ResponseWriter, r *http.Request, me *Member) {
	writeJSON(w, http.StatusOK, s.familyTime())
}

// PUT /api/family/time {timeZone?, clock?, dayEnds?}: grown-ups set these.
func (s *Server) handleSetFamilyTime(w http.ResponseWriter, r *http.Request, me *Member) {
	if !isAdult(me) {
		writeError(w, http.StatusForbidden, "a grown-up sets this")
		return
	}
	var body struct {
		TimeZone *string `json:"timeZone"`
		Clock    *string `json:"clock"`
		DayEnds  *string `json:"dayEnds"`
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
	if body.DayEnds != nil && !validDayEnds(*body.DayEnds) {
		writeError(w, http.StatusBadRequest, "the day ends at midnight or a time up to 06:00")
		return
	}
	s.store.mu.Lock()
	if body.DayEnds != nil {
		if *body.DayEnds == "00:00" {
			*body.DayEnds = ""
		}
		s.store.d.DayEnds = *body.DayEnds
		setDayEnds(*body.DayEnds)
	}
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

// clockText: a time of day as the family writes it: 16:00 if they chose the 24-hour clock, otherwise 4:00pm.
func clockText(t time.Time, style string) string {
	if style == "24" {
		return t.Format("15:04")
	}
	return t.Format("3:04pm")
}

func (s *Server) familyClock() string {
	s.store.mu.RLock()
	defer s.store.mu.RUnlock()
	return s.store.d.Clock
}
