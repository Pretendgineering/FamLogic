package main

// Snooze: put an alert off and have it come back later. Only your own alerts, and only the kinds
// that are something to do or answer: an SOS, a missed check-in or a weather warning can't be put
// off. The server keeps them, so one comes back even if the phone was restarted or swapped. It
// doesn't come back once it's dealt with (the chore done, the trade answered), or while its module
// is off.

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// SnoozedAlert is an alert someone put off.
type SnoozedAlert struct {
	Event Event `json:"event"` // as it was sent, to one person (Event.To)
	At    int64 `json:"at"`    // when it comes back (unix ms)
}

const (
	snoozeMorning = 8  // "tomorrow" is this hour
	maxSnoozed    = 50 // each person
)

// snoozable: the alerts that can be put off (the app shows the buttons for these: Snooze.kt).
func snoozable(e Event) bool {
	switch e.Type {
	case EventReminder, EventAskParent, EventPlacePrompt, EventBoard:
		return true
	case EventChore:
		return e.Kind == "new" || e.Kind == "due" || e.Kind == "barter"
	case EventReward:
		return e.Kind == "asked"
	}
	return false
}

// snoozeUntil: "hour" from now, or "tomorrow" morning (in the small hours, that's after you've slept).
func snoozeUntil(until string, now time.Time) (time.Time, bool) {
	switch until {
	case "hour":
		return now.Add(time.Hour), true
	case "tomorrow":
		at := time.Date(now.Year(), now.Month(), now.Day(), snoozeMorning, 0, 0, 0, now.Location())
		if at.Sub(now) <= 4*time.Hour {
			at = time.Date(now.Year(), now.Month(), now.Day()+1, snoozeMorning, 0, 0, 0, now.Location())
		}
		return at, true
	}
	return time.Time{}, false
}

// POST /api/alerts/{id}/snooze {until: "hour" | "tomorrow"}: one of your own alerts, for later.
func (s *Server) handleSnooze(w http.ResponseWriter, r *http.Request, me *Member) {
	var body struct {
		Until string `json:"until"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	at, ok := snoozeUntil(body.Until, time.Now())
	if !ok {
		writeError(w, http.StatusBadRequest, `until is "hour" or "tomorrow"`)
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err := s.store.snooze(me.ID, id, at.UnixMilli()); err != nil {
		if he, ok := err.(*httpError); ok {
			writeError(w, he.code, he.msg)
			return
		}
		writeError(w, http.StatusInternalServerError, "couldn't save")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"at": at.UnixMilli()})
}

func (s *Store) snooze(memberID string, eventID, at int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.d.Events, func(e Event) bool { return e.ID == eventID && e.To == memberID })
	if i < 0 {
		return &httpError{http.StatusNotFound, "that alert has gone"}
	}
	e := s.d.Events[i]
	if !snoozable(e) {
		return &httpError{http.StatusBadRequest, "that alert can't be put off"}
	}
	// Snoozed again, perhaps on another of their devices: the latest choice counts.
	s.d.Snoozed = slices.DeleteFunc(s.d.Snoozed, func(z SnoozedAlert) bool { return z.Event.ID == eventID })
	mine := 0
	for _, z := range s.d.Snoozed {
		if z.Event.To == memberID {
			mine++
		}
	}
	if mine >= maxSnoozed {
		return &httpError{http.StatusConflict, "you've put off too many alerts already"}
	}
	s.d.Snoozed = append(s.d.Snoozed, SnoozedAlert{Event: e, At: at})
	return s.saveLocked()
}

// snoozeJob brings snoozed alerts back when it's time.
func (s *Server) snoozeJob() Job {
	return Job{Name: "snoozed alerts", Every: 30 * time.Second, Start: true, Run: func(_ context.Context, now time.Time) {
		s.wakeSnoozed(now)
	}}
}

func (s *Server) wakeSnoozed(now time.Time) {
	for _, e := range s.store.takeSnoozed(now.UnixMilli()) {
		if s.stillWanted(e) {
			e.Time = 0 // it's news again
			s.store.ChoreEvents([]string{e.To}, e)
		}
	}
}

// takeSnoozed removes and returns the alerts whose time has come.
func (s *Store) takeSnoozed(now int64) []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	var due []Event
	s.d.Snoozed = slices.DeleteFunc(s.d.Snoozed, func(z SnoozedAlert) bool {
		if z.At <= now {
			due = append(due, z.Event)
		}
		return z.At <= now
	})
	if len(due) > 0 {
		_ = s.saveLocked()
	}
	return due
}

// stillWanted: there's still something to do about it. Each module answers for its own.
func (s *Server) stillWanted(e Event) bool {
	m, ok := s.member(e.To)
	if !ok || !anyOn(s.store.Modules().Enabled, eventModules[e.Type]) {
		return false
	}
	sent := familyDay(time.UnixMilli(e.Time)).Format(dayLayout)
	switch e.Type {
	case EventChore:
		if e.Kind == "barter" {
			return s.store.barterOpen(e.Note)
		}
		return s.choreStillTo(m, e.Note, sent)
	case EventReward:
		return s.store.rewardAskOpen(e.Note)
	case EventBoard:
		return s.store.boardPostUp(e.Kind)
	case EventReminder:
		if id, ok := strings.CutPrefix(e.Ref, "chore:"); ok {
			return s.choreStillTo(m, id, sent)
		}
		if ref, ok := strings.CutPrefix(e.Ref, "item:"); ok {
			list, item, _ := strings.Cut(ref, ":")
			return s.itemStillTo(m, list, item, e.Note)
		}
	}
	return true
}
