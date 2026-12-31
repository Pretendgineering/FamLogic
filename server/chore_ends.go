package main

// A repeating chore can end each time without being done: at a cutoff ("ends: 20:00", on the
// day it's due) or when someone it's for leaves a place ("end_leave: [[School]]"). That day is
// then kept as missed ("- [-] 2026-12-07 missed (20:00)"), not done, and the chore moves on to
// the next time, so an evening chore isn't still waiting the next morning. Doing it later after
// all turns the missed line into a done one. Chores without ends stay due until done, as before.

import (
	"context"
	"slices"
	"strings"
	"time"
)

// miss marks the chore's date missed (why: the cutoff or the place left) and moves it on.
// Nothing for a one-off chore, or a date already done or missed. Returns whether it changed.
func (c *chores) miss(id, date, why string, members []Member) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n, err := c.find(id)
	if err != nil {
		return false, err
	}
	ch := c.parse(n, members)
	if ch.Every == "" || date == "" {
		return false, nil
	}
	if slices.ContainsFunc(ch.Done, func(d ChoreDone) bool { return d.Date == date }) ||
		slices.ContainsFunc(ch.Missed, func(d ChoreMissed) bool { return d.Date == date }) {
		return false, nil
	}
	line := "- [-] " + date + " missed"
	if why = strings.NewReplacer("(", "", ")", "", "\n", " ").Replace(strings.TrimSpace(why)); why != "" {
		line += " (" + why + ")"
	}
	lines := strings.Split(strings.TrimRight(n.body, "\n"), "\n")
	replaced := false
	for i, l := range lines {
		if m := choreLineRe.FindStringSubmatch(l); m != nil && m[1] == " " && m[2] == date {
			lines[i], replaced = line, true
			break
		}
	}
	if !replaced {
		lines = append(lines, line)
	}
	next := nextDue(ch.Every, max(date, ch.Due))
	if next != "" && !slices.ContainsFunc(lines, func(l string) bool {
		m := choreLineRe.FindStringSubmatch(l)
		return m != nil && m[2] == next
	}) {
		lines = append(lines, "- [ ] "+next)
	}
	n.body = strings.Join(lines, "\n") + "\n"
	if err := c.writeBody(n); err != nil {
		return false, err
	}
	if next != "" {
		if err := c.writeFront(n, [][2]string{{"due", next}}); err != nil {
			return false, err
		}
	}
	return true, nil
}

// endsMinutes: a chore's cutoff as minutes into the family's day (so 01:00, with the day
// ending at 03:00, is late that night, not early that morning).
func endsMinutes(ends string) int {
	m := clockMinutes(ends)
	if m < dayEndMinutes() {
		m += 24 * 60
	}
	return m
}

// choreEndsAt: chores whose cutoff has passed by now (or whose day went by without them being
// done, while the server was down) are marked missed for that day. At most a couple of months
// are caught up at once.
func (s *Server) choreEndsAt(now time.Time) bool {
	if s.chores == nil || !s.store.Modules().Enabled["chores"] {
		return false
	}
	members := s.store.Members()
	all, err := s.chores.list(members, false)
	if err != nil {
		return false
	}
	day := familyDay(now).Format("2006-01-02")
	changed := false
	for _, ch := range all {
		if ch.Every == "" || ch.Ends == "" || !clockOnly.MatchString(ch.Ends) {
			continue
		}
		for range 62 {
			if ch.Due == "" || ch.Due > day || (ch.Due == day && dayMinutes(now) < endsMinutes(ch.Ends)) {
				break
			}
			ok, err := s.chores.miss(ch.ID, ch.Due, ch.Ends, members)
			if err != nil || !ok {
				break
			}
			changed = true
			got, err := s.chores.list(members, false)
			if err != nil {
				break
			}
			i := slices.IndexFunc(got, func(c Chore) bool { return c.ID == ch.ID })
			if i < 0 {
				break
			}
			ch = got[i]
		}
	}
	if changed {
		taskChanges.ring()
	}
	return changed
}

// skipChoreDays moves chores with a cutoff on to their next day that isn't over, without marking
// the ones gone by as missed. For when Chores was off, so nobody could have done them.
func (s *Server) skipChoreDays(now time.Time) {
	members := s.store.Members()
	all, err := s.chores.list(members, false)
	if err != nil {
		return
	}
	day := familyDay(now).Format("2006-01-02")
	for _, ch := range all {
		if ch.Every == "" || !clockOnly.MatchString(ch.Ends) || ch.Due == "" {
			continue
		}
		due := ch.Due
		for due != "" && (due < day || (due == day && dayMinutes(now) >= endsMinutes(ch.Ends))) {
			next := nextDue(ch.Every, due)
			if next <= due {
				break
			}
			due = next
		}
		if due != ch.Due && due != "" {
			_, _ = s.chores.update(ch.ID, ChoreInput{Due: &due}, members)
		}
	}
}

// KeepChoreEnds looks once a minute for chores whose cutoff has passed (and to-dos and lists
// whose end time has: task_conditions.go).
func (s *Server) KeepChoreEnds(ctx context.Context) {
	s.choreEndsAt(time.Now()) // days that went by while the server was down
	s.taskEndsAt(time.Now())
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			s.choreEndsAt(now)
			s.taskEndsAt(now)
		}
	}
}

// choresLeave: someone left a place: chores for them that end on leaving it, and are due (today
// or before) and not done, are missed for that day.
func (s *Server) choresLeave(memberID, placeName string) {
	if s.chores == nil || !s.store.Modules().Enabled["chores"] || placeName == "" {
		return
	}
	members := s.store.Members()
	i := slices.IndexFunc(members, func(m Member) bool { return m.ID == memberID })
	if i < 0 || members[i].Display {
		return
	}
	all, err := s.chores.list(members, false)
	if err != nil {
		return
	}
	day := today()
	changed := false
	for _, ch := range all {
		if ch.Every == "" || ch.Due == "" || ch.Due > day || !placeIn(ch.EndLeave, placeName) {
			continue
		}
		if !ch.forAnyone() && !slices.Contains(ch.Who, memberID) {
			continue
		}
		if ok, _ := s.chores.miss(ch.ID, ch.Due, "left "+placeName, members); ok {
			changed = true
		}
	}
	if changed {
		taskChanges.ring()
	}
}
