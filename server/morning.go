package main

// The morning summary: one notification, at a time each person chooses for themselves, with their
// own day in it. Off until they choose one. Each module says what it has for someone, beside its
// own code and by its own rules about what they may see; this file only asks and sends.

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// morningPart is one line of someone's summary. Items say nothing when there's nothing.
type morningPart struct {
	Module string // asked only while it's on
	Label  string
	Items  func(me *Member, now time.Time) []string
}

func (s *Server) morningParts() []morningPart {
	return []morningPart{
		{"calendar", "Calendar", s.eventsThisMorning},
		{"chores", "Chores", s.choresThisMorning},
		{"todos", "To do", s.todosThisMorning},
		{"meals", "Dinner", s.dinnerThisMorning},
	}
}

const (
	morningMost = 5         // things named on a line, before "and 2 more"
	morningLate = time.Hour // still sent if the server was off at the time, but no later than this
)

// morningText is someone's day, a line for each part; "" if there's nothing in it.
func (s *Server) morningText(me *Member, now time.Time) string {
	var lines []string
	for _, p := range s.morningParts() {
		if !s.store.ModuleOn(p.Module) {
			continue
		}
		items := p.Items(me, now)
		if len(items) == 0 {
			continue
		}
		more := ""
		if n := len(items) - morningMost; n > 0 {
			items, more = items[:morningMost], fmt.Sprintf(" and %d more", n)
		}
		lines = append(lines, p.Label+": "+strings.Join(items, ", ")+more)
	}
	return strings.Join(lines, "\n")
}

// GET/PUT /api/morning {time: "07:30" or ""}: when you get your own morning summary. The answer
// also has what it would say now.
func (s *Server) handleMorning(w http.ResponseWriter, r *http.Request, me *Member) {
	if _, ok := s.store.MemberByID(me.ID); !ok || me.Display {
		writeError(w, http.StatusForbidden, "the morning summary is for people with their own sign-in")
		return
	}
	if r.Method == http.MethodPut {
		var body struct {
			Time string `json:"time"`
		}
		if !readJSON(w, r, &body) {
			return
		}
		if body.Time != "" && !clockOnly.MatchString(body.Time) {
			writeError(w, http.StatusBadRequest, "a time like 07:30, or nothing to switch it off")
			return
		}
		if err := s.store.setMorning(me.ID, body.Time, time.Now()); err != nil {
			writeError(w, http.StatusInternalServerError, "couldn't save")
			return
		}
	}
	m, ok := s.store.MemberByID(me.ID)
	if !ok {
		writeError(w, http.StatusNotFound, "no such person")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"time": m.MorningAt, "today": s.morningText(m, time.Now())})
}

// morningTime: when someone's summary goes out on now's day.
func morningTime(at string, now time.Time) time.Time {
	mins := clockMinutes(at)
	return time.Date(now.Year(), now.Month(), now.Day(), mins/60, mins%60, 0, 0, now.Location())
}

func (s *Store) setMorning(id, at string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.d.Members[id]
	if m == nil || m.MorningAt == at {
		return nil
	}
	m.MorningAt = at
	// A time that's already gone today starts tomorrow.
	if at != "" && morningTime(at, now).Before(now) {
		m.MorningSent = now.Format(dayLayout)
	}
	return s.saveLocked()
}

// takeMornings returns who should get their summary now, each once a day.
func (s *Store) takeMornings(now time.Time) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var ids []string
	day := now.Format(dayLayout)
	for id, m := range s.d.Members {
		if m.MorningAt == "" || m.MorningSent == day || m.Display {
			continue
		}
		if late := now.Sub(morningTime(m.MorningAt, now)); late < 0 || late > morningLate {
			continue
		}
		m.MorningSent = day
		ids = append(ids, id)
	}
	if len(ids) > 0 {
		_ = s.saveLocked()
	}
	return ids
}

func (s *Server) morningJob() Job {
	return Job{Name: "morning summaries", Every: 30 * time.Second, Start: true, Run: func(_ context.Context, now time.Time) { s.sendMornings(now) }}
}

// sendMornings: a day with nothing in it sends nothing.
func (s *Server) sendMornings(now time.Time) {
	for _, id := range s.store.takeMornings(now) {
		if m, ok := s.store.MemberByID(id); ok {
			if text := s.morningText(m, now); text != "" {
				s.store.ChoreEvents([]string{id}, Event{Type: EventMorning, Title: "Your day", Note: text})
			}
		}
	}
}
