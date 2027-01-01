package main

// Starts and ends for to-dos, list items, lists and chores (routines have their own:
// routine_conditions.go). Each is optional, explained in plain words in the clients, and
// none of them is a reminder: nothing is sent when something starts or ends, it simply is
// (or stops being) something to do now. Reminders (📍 / 🚪, a chore's fence) stay separate.
//
// A to-do (any list's item):
//   - starts on a day, or at a time that day (🛫 2026-12-08 15:00), and/or once someone it's
//     for arrives somewhere (🛬 School; %%started%% once they have);
//   - ends at a time (⌛ 2026-12-08 18:00) and/or when someone it's for leaves somewhere
//     (🏁 School). Whichever comes first wins.
// Ending isn't doing: the item stays not done, kept with why (%%ended:left School%%), out of
// what's to do now; ticking it later after all is still done. Until it starts, or once it's
// ended, it's NotYet, so apps that don't know about ends (before 0.95) leave it out too.
//
// A list (not a routine) starts on arriving (list_start.go) and ends at a time (front matter
// ends: 2026-12-08 18:00) or on leaving (end_leave): its items not done then end with it
// (front matter ended: why).
//
// A chore starts, on the day it's due, at a time (starts: 15:00) and/or once someone it's for
// arrives somewhere (start_arrive; started: the day they did). Its ends are chore_ends.go's.

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"
)

var (
	arriveMarkRe  = regexp.MustCompile(`\s*🛬\s*(\S+)`)
	endAtMarkRe   = regexp.MustCompile(`\s*⌛\s*(\d{4}-\d{2}-\d{2}(?:\s+\d{2}:\d{2})?)`)
	leaveEndRe    = regexp.MustCompile(`\s*🏁\s*(\S+)`)
	startedMarkRe = regexp.MustCompile(`\s*%%started%%`)
	endedMarkRe   = regexp.MustCompile(`\s*%%ended:([^%]*)%%`)
	dateTimeRe    = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}(?: \d{2}:\d{2})?$`)
)

// condTime: a "YYYY-MM-DD" or "YYYY-MM-DD HH:MM" as a time (a day alone: the start of that
// family day for a start, its end for an end).
func condTime(v string, end bool) (time.Time, bool) {
	v = strings.TrimSpace(v)
	if t, err := time.ParseInLocation("2006-01-02 15:04", v, time.Local); err == nil {
		return t, true
	}
	t, err := time.ParseInLocation("2006-01-02", v, time.Local)
	if err != nil {
		return time.Time{}, false
	}
	t = t.Add(time.Duration(dayEndMinutes()) * time.Minute)
	if end {
		t = t.AddDate(0, 0, 1)
	}
	return t, true
}

// placeMark: a place's name as a mark (spaces as underscores, like a fence's).
func placeMark(mark, name string) string {
	if f := strings.Join(strings.Fields(name), "_"); f != "" {
		return " " + mark + " " + f
	}
	return ""
}

// parseConds reads an item's start and end marks (and their state) off its text.
func parseConds(it *ListItem, text string) string {
	if m := arriveMarkRe.FindStringSubmatch(text); m != nil {
		it.StartArrive = strings.ReplaceAll(m[1], "_", " ")
		text = arriveMarkRe.ReplaceAllString(text, "")
	}
	if startedMarkRe.MatchString(text) {
		it.started = true
		text = startedMarkRe.ReplaceAllString(text, "")
	}
	if m := endAtMarkRe.FindStringSubmatch(text); m != nil {
		it.EndsAt = strings.Join(strings.Fields(m[1]), " ")
		text = endAtMarkRe.ReplaceAllString(text, "")
	}
	if m := leaveEndRe.FindStringSubmatch(text); m != nil {
		it.EndLeave = strings.ReplaceAll(m[1], "_", " ")
		text = leaveEndRe.ReplaceAllString(text, "")
	}
	if m := endedMarkRe.FindStringSubmatch(text); m != nil {
		it.Ended = strings.TrimSpace(m[1])
		if it.Ended == "" {
			it.Ended = "ended"
		}
		text = endedMarkRe.ReplaceAllString(text, "")
	}
	return text
}

// settleNotYet: whether the item is out of what's to do now: before its start, waiting for
// someone to arrive, or ended.
func (it *ListItem) settleNotYet(now time.Time) {
	if it.Starts != "" {
		at := it.Starts
		if it.StartTime != "" {
			at += " " + it.StartTime
		}
		if t, ok := condTime(at, false); ok && now.Before(t) {
			it.NotYet = true
		}
	}
	if it.StartArrive != "" && !it.started {
		it.NotYet = true
	}
	if it.Ended != "" && !it.Done {
		it.NotYet = true
	}
}

// condMarks writes an item's start on arriving and its ends, and how they stand.
func condMarks(it ListItem) string {
	s := placeMark("🛬", it.StartArrive) // (its start day and time: startMark)
	if it.EndsAt != "" {
		s += " ⌛ " + it.EndsAt
	}
	s += placeMark("🏁", it.EndLeave)
	if it.started && it.StartArrive != "" {
		s += " %%started%%"
	}
	if it.Ended != "" {
		s += " %%ended:" + strings.NewReplacer("%", "", "\n", " ").Replace(it.Ended) + "%%"
	}
	return s
}

// validCond: "" or a day, optionally with a time.
func validCond(v string) bool { return v == "" || dateTimeRe.MatchString(v) }

// itemFor: whether m's arriving or leaving counts for an item: it's for them, or for nobody in
// particular on a list that's for them.
func (s *Server) itemFor(m *Member, l List, it ListItem, all []List) bool {
	if it.Who != "" {
		return it.Who == m.ID && canSeeList(m, l) && !s.othersOwnList(m, l, all)
	}
	return s.listStartsFor(m, l, all)
}

// itemsPlace: someone arrived at (or left) a place: to-dos waiting for them to get there start;
// those that end when they leave it end. Lists that end on leaving end too.
func (s *Server) itemsPlace(memberID, placeName string, leaving bool) {
	if s.lists == nil || !s.store.Modules().Enabled["todos"] || placeName == "" {
		return
	}
	members := s.store.Members()
	i := slices.IndexFunc(members, func(m Member) bool { return m.ID == memberID })
	if i < 0 || members[i].Display {
		return
	}
	me := &members[i]
	all := s.lists.all(members)
	changed := false
	for _, l := range all {
		if l.Kind == "routine" {
			continue
		}
		if leaving && l.EndedWhy == "" && !l.Waiting && placeIn(l.EndLeave, placeName) && s.listStartsFor(me, l, all) {
			changed = s.endList(l.ID, "left "+placeName) || changed
			continue
		}
		for _, it := range l.Items {
			if it.Done || it.Ended != "" || !s.itemFor(me, l, it, all) {
				continue
			}
			switch {
			case !leaving && !it.started && it.StartArrive != "" && strings.EqualFold(it.StartArrive, placeName):
				changed = s.markItem(l.ID, it.ID, func(x *ListItem) { x.started = true }) || changed
			case leaving && it.EndLeave != "" && strings.EqualFold(it.EndLeave, placeName) && (it.StartArrive == "" || it.started):
				changed = s.markItem(l.ID, it.ID, func(x *ListItem) { x.Ended = "left " + placeName }) || changed
			}
		}
	}
	if changed {
		taskChanges.ring()
	}
}

// markItem changes how an item stands (started, ended), keeping everything else on its line.
func (s *Server) markItem(listID, itemID string, f func(*ListItem)) bool {
	members := s.store.Members()
	_, err := s.lists.edit(listID, members, func(lines []string) ([]string, error) {
		i := lineOf(lines, itemID)
		if i < 0 {
			return nil, errNoItem
		}
		m := taskLineRe.FindStringSubmatch(lines[i])
		if m == nil || m[2] != " " {
			return nil, errNoItem
		}
		var cur ListItem
		rest := parseConds(&cur, m[3])
		before := condMarks(cur)
		f(&cur)
		rest = parseWaits(&cur, rest)
		if condMarks(cur) == before {
			return nil, errNoItem
		}
		by := ""
		if b := byMarkRe.FindStringSubmatch(rest); b != nil {
			by = b[1]
			rest = byMarkRe.ReplaceAllString(rest, "")
		}
		lines[i] = withBy(m[1]+"- [ ] "+strings.TrimSpace(rest)+condMarks(cur)+waitMarks(cur), by)
		return lines, nil
	})
	return err == nil
}

// endList ends a list (not a routine) with why; its items not done end with it.
func (s *Server) endList(id, why string) bool {
	s.lists.mu.Lock()
	defer s.lists.mu.Unlock()
	n, _, err := s.lists.find(id)
	if err != nil {
		return false
	}
	if v, _ := n.field("ended"); v != "" {
		return false
	}
	return noteWriteFront(n, [][2]string{{"ended", why}}) == nil
}

// taskEndsAt: to-dos and lists whose end time has passed end (once; days the server was down
// are caught up the first time it looks).
func (s *Server) taskEndsAt(now time.Time) bool {
	if s.lists == nil {
		return false
	}
	members := s.store.Members()
	changed := false
	for _, l := range s.lists.all(members) {
		if l.Kind == "routine" {
			continue
		}
		if l.EndedWhy == "" && l.Ends != "" {
			if t, ok := condTime(l.Ends, true); ok && !now.Before(t) {
				changed = s.endList(l.ID, "its time ended") || changed
				continue
			}
		}
		for _, it := range l.Items {
			if it.Done || it.Ended != "" || it.EndsAt == "" {
				continue
			}
			if t, ok := condTime(it.EndsAt, true); ok && !now.Before(t) {
				changed = s.markItem(l.ID, it.ID, func(x *ListItem) { x.Ended = "its time ended" }) || changed
			}
		}
	}
	if changed {
		taskChanges.ring()
	}
	return changed
}

// todoEndsJob looks once a minute for to-dos and lists whose end time has passed, and as the
// server starts for those that ended while it was down.
func (s *Server) todoEndsJob() Job {
	return Job{Name: "to-dos' end times", Module: "todos", Every: time.Minute, Start: true,
		Run: func(_ context.Context, now time.Time) { s.taskEndsAt(now) }}
}

// choreNotYet: a chore due today that hasn't started yet: before its start time, or before
// someone it's for has arrived where it starts.
func choreNotYet(ch Chore, now time.Time) bool {
	day := familyDay(now).Format("2006-01-02")
	if ch.Finished || ch.Due != day {
		return false
	}
	if ch.Starts != "" && clockOnly.MatchString(ch.Starts) && dayMinutes(now) < endsMinutes(ch.Starts) {
		return true
	}
	return len(ch.StartArrive) > 0 && ch.Started != day
}

// choresArrive: someone arrived at a place: chores for them due today that start there start.
func (s *Server) choresArrive(memberID, placeName string) {
	if s.chores == nil || !s.store.Modules().Enabled["chores"] || placeName == "" {
		return
	}
	members := s.store.Members()
	all, err := s.chores.list(members, false)
	if err != nil {
		return
	}
	day := today()
	changed := false
	for _, ch := range all {
		if ch.Finished || ch.Due != day || ch.Started == day || !placeIn(ch.StartArrive, placeName) {
			continue
		}
		if !ch.forAnyone() && !slices.Contains(ch.Who, memberID) {
			continue
		}
		s.chores.mu.Lock()
		if n, err := s.chores.find(ch.ID); err == nil && s.chores.writeFront(n, [][2]string{{"started", day}}) == nil {
			changed = true
		}
		s.chores.mu.Unlock()
	}
	if changed {
		taskChanges.ring()
	}
}

// condInput: an item's other starts and ends as sent (nil: as it is). Times are HH:MM; EndsAt a
// day, or a day and a time; places are names the person sending them can see.
type condInput struct {
	StartTime   *string `json:"startTime"`
	StartArrive *string `json:"startArrive"`
	EndsAt      *string `json:"endsAt"`
	EndLeave    *string `json:"endLeave"`
	// After: items on the same list it waits for ([] for none; waits.go).
	After *[]string `json:"after"`
}

func (c condInput) any() bool {
	return c.StartTime != nil || c.StartArrive != nil || c.EndsAt != nil || c.EndLeave != nil || c.After != nil
}

// check tidies them (places by their own names) or says what's wrong.
func (s *Server) checkConds(me *Member, c *condInput) string {
	if c.StartTime != nil && *c.StartTime != "" && !clockOnly.MatchString(*c.StartTime) {
		return "startTime is a time of day: HH:MM"
	}
	if c.EndsAt != nil {
		v := strings.Join(strings.Fields(*c.EndsAt), " ")
		if !validCond(v) {
			return "endsAt is a day (YYYY-MM-DD), or a day and a time (YYYY-MM-DD HH:MM)"
		}
		c.EndsAt = &v
	}
	for _, p := range []*string{c.StartArrive, c.EndLeave} {
		if p == nil || strings.TrimSpace(*p) == "" {
			if p != nil {
				*p = ""
			}
			continue
		}
		names, msg := s.placeNames(me, []string{*p})
		if msg != "" {
			return msg
		}
		*p = names[0]
	}
	return ""
}

// placeNames: places by their own names, from those me can see, or what's wrong.
func (s *Server) placeNames(me *Member, in []string) ([]string, string) {
	places := s.store.PlacesFor(me.ID)
	var names []string
	for _, a := range in {
		if a = strings.TrimSpace(a); a == "" {
			continue
		}
		j := slices.IndexFunc(places, func(p Place) bool { return strings.EqualFold(p.Name, a) })
		if j < 0 {
			return nil, "no place called " + a
		}
		if !slices.Contains(names, places[j].Name) {
			names = append(names, places[j].Name)
		}
	}
	return names, ""
}
