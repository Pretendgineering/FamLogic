package main

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

// The end-of-day wrap-up: how the day went, sent to grown-ups at the time the family chose.

// GET/PUT /api/wrapup {time: "20:30" or ""}: when grown-ups get the day's wrap-up.
func (s *Server) handleWrapUp(w http.ResponseWriter, r *http.Request, me *Member) {
	if r.Method == http.MethodPut {
		if me.role() != RoleParent {
			writeError(w, http.StatusForbidden, "a parent sets this")
			return
		}
		var body struct {
			Time string `json:"time"`
		}
		if !readJSON(w, r, &body) {
			return
		}
		if body.Time != "" && !clockOnly.MatchString(body.Time) {
			writeError(w, http.StatusBadRequest, "a time like 20:30, or nothing to switch it off")
			return
		}
		s.store.mu.Lock()
		s.store.d.WrapUp = body.Time
		err := s.store.saveLocked()
		s.store.mu.Unlock()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "couldn't save")
			return
		}
	}
	s.store.mu.RLock()
	t := s.store.d.WrapUp
	s.store.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{"time": t})
}

// wrapUpJob sends each grown-up the day's wrap-up at the family's time.
func (s *Server) wrapUpJob() Job {
	sent := ""
	return Job{Name: "the day's wrap-up", Every: time.Minute, Run: func(_ context.Context, now time.Time) {
		s.store.mu.RLock()
		at := s.store.d.WrapUp
		s.store.mu.RUnlock()
		if at == "" || now.Format("15:04") != at || sent == now.Format(dayLayout) {
			return
		}
		sent = now.Format(dayLayout)
		s.sendWrapUp(now)
	}}
}

// wrapUpText: the day in a sentence or two (chores done, what's still due, tomorrow's
// first events, whether tomorrow's dinner is planned).
func (s *Server) wrapUpText(now time.Time) string {
	members := s.store.Members()
	var parts []string
	if s.chores != nil && s.store.Modules().Enabled["chores"] {
		all, _ := s.chores.list(members, false)
		done, due := 0, 0
		day := now.Format(dayLayout)
		for _, c := range all {
			for _, d := range c.Done {
				if d.Date == day {
					done++
				}
			}
			if !c.Finished && c.Due != "" && c.Due <= day && !slices.ContainsFunc(c.Done, func(d ChoreDone) bool { return d.Date == day }) {
				due++
			}
		}
		parts = append(parts, fmt.Sprintf("%d %s done today", done, map[bool]string{true: "chore", false: "chores"}[done == 1]))
		if due > 0 {
			parts = append(parts, fmt.Sprintf("%d still to do", due))
		}
	}
	if s.cal != nil && s.store.Modules().Enabled["calendar"] {
		tom := now.AddDate(0, 0, 1).Format(dayLayout)
		var names []string
		people := eventPeople(members)
		for _, ev := range s.cal.all(members) {
			// (One-off family events: repeating ones aren't expanded here, and personal ones and
			// those for some people only are nobody else's.)
			if familyWide(people, withLost(ev.Who, len(ev.Lost) > 0), ev.Personal) && strings.HasPrefix(ev.Start, tom) && len(names) < 3 {
				names = append(names, ev.Title)
			}
		}
		if len(names) > 0 {
			parts = append(parts, "tomorrow: "+strings.Join(names, ", "))
		}
	}
	if s.vault != nil && s.store.Modules().Enabled["meals"] {
		tom := now.AddDate(0, 0, 1)
		planned := false
		for _, d := range s.readWeek(isoWeek(tom)) {
			if d.Date == tom.Format(dayLayout) && d.Meals["Dinner"] != "" {
				planned = true
			}
		}
		if !planned {
			parts = append(parts, "tomorrow's dinner isn't planned yet")
		}
	}
	if len(parts) == 0 {
		return ""
	}
	t := strings.Join(parts, "; ")
	return strings.ToUpper(t[:1]) + t[1:] + "."
}

func (s *Server) sendWrapUp(now time.Time) {
	text := s.wrapUpText(now)
	if text == "" {
		return
	}
	var to []string
	for _, m := range s.store.Members() {
		if m.role() == RoleParent || m.role() == RoleGrandparent {
			to = append(to, m.ID)
		}
	}
	s.store.ChoreEvents(to, Event{Type: EventWrapUp, Title: "How today went", Note: text})
}
