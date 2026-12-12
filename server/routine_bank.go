package main

// Routines, built and banked: a routine can be changed, switched off (kept in the bank
// for later), and started by hand for someone (from the app, the console, a home
// tile or Assistant), as well as coming round at its time. Several can be on at once:
// a person's routines now are the timed one plus any started today and not finished.

import (
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type RoutineStart struct {
	RoutineID string   `json:"routineId"`
	Who       []string `json:"who"`
	At        int64    `json:"at"`
	By        string   `json:"by,omitempty"`
	Stopped   bool     `json:"stopped,omitempty"`
}

func sameDay(a, b time.Time) bool {
	y1, m1, d1 := a.Date()
	y2, m2, d2 := b.Date()
	return y1 == y2 && m1 == m2 && d1 == d2
}

// activeRoutines: for each person, every routine on for them now.
func (s *Server) activeRoutines(all []List, members []Member, now map[string]string) map[string][]string {
	out := map[string][]string{}
	for id, r := range now {
		out[id] = []string{r}
	}
	// Started by hand: on until every step is ticked, or its end time (if it was started
	// before then), or the end of the day.
	unfinished := func(id string) bool {
		i := slices.IndexFunc(all, func(l List) bool { return l.ID == id })
		return i >= 0 && slices.ContainsFunc(all[i].Items, func(it ListItem) bool { return !it.Done })
	}
	ended := func(id string, at time.Time) bool {
		i := slices.IndexFunc(all, func(l List) bool { return l.ID == id })
		if i < 0 {
			return false
		}
		if endMinutes(all[i]) < 0 {
			return false
		}
		_, e := slotSpan(routineSlot{at: clockMinutes(all[i].Starts), until: endMinutes(all[i])})
		if all[i].Starts == "" { // started by hand, with only an end time
			_, e = slotSpan(routineSlot{at: dayEndMinutes(), until: endMinutes(all[i])})
		}
		return dayMinutes(at) < e && dayMinutes(time.Now()) >= e
	}
	s.store.mu.RLock()
	starts := append([]RoutineStart(nil), s.store.d.RoutineStarts...)
	s.store.mu.RUnlock()
	today := familyDay(time.Now())
	for _, st := range starts {
		if st.Stopped || !sameDay(familyDay(time.UnixMilli(st.At)), today) || !unfinished(st.RoutineID) || ended(st.RoutineID, time.UnixMilli(st.At)) {
			continue
		}
		for _, who := range st.Who {
			if _, over := s.routineEnded(st.RoutineID, who, time.UnixMilli(st.At)); over {
				continue // it ended for them since (they left, or did it all)
			}
			if !slices.Contains(out[who], st.RoutineID) {
				out[who] = append(out[who], st.RoutineID)
			}
		}
	}
	return out
}

func (s *Server) canEditRoutines(me *Member) bool {
	return isAdult(me) || levelAtLeast(me.level("routines"), LevelFull)
}

// PUT /api/routines/{id} {title?, who?, starts?, ends?, allDay?, days?, items?, paused?}
func (s *Server) handleUpdateRoutine(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.moduleOn(w, me, "routines", s.routines != nil) {
		return
	}
	if !s.canEditRoutines(me) {
		writeError(w, http.StatusForbidden, "ask a grown-up")
		return
	}
	var body struct {
		Title  *string   `json:"title"`
		Who    *[]string `json:"who"`
		Starts *string   `json:"starts"`
		Ends   *string   `json:"ends"`
		AllDay *bool     `json:"allDay"`
		Days   *[]string `json:"days"`
		Items  *[]string `json:"items"`
		Paused *bool     `json:"paused"`
		// Other starts and ends (see routine_conditions.go).
		StartArrive *[]string `json:"startArrive"`
		EndLeave    *[]string `json:"endLeave"`
		EndDone     *bool     `json:"endDone"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	members := s.store.Members()
	n, _, err := s.routines.find(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "no such routine")
		return
	}
	// A routine that repeats is on all day, or has a start and an end time: checked when
	// any of those change, so routines saved before this rule keep working.
	if body.Starts != nil || body.Ends != nil || body.AllDay != nil || body.Days != nil {
		cur, _ := s.routines.get(r.PathValue("id"), members)
		starts, ends, allDay, days := cur.Starts, cur.Ends, cur.AllDay, cur.Days
		if body.Starts != nil {
			starts = *body.Starts
		}
		if body.Ends != nil {
			ends = *body.Ends
		}
		if body.AllDay != nil {
			allDay = *body.AllDay
		}
		if body.Days != nil {
			days = *body.Days
		}
		if msg := routineTimesProblem(starts, ends, allDay, days); msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
	}
	fields := [][2]string{}
	if body.AllDay != nil {
		v := "false"
		if *body.AllDay {
			v = "true"
		}
		fields = append(fields, [2]string{"all_day", v})
	}
	if body.Starts != nil {
		if *body.Starts != "" && !clockOnly.MatchString(*body.Starts) {
			writeError(w, http.StatusBadRequest, "starts is a time, HH:MM")
			return
		}
		fields = append(fields, [2]string{"starts", yamlString(*body.Starts)})
	}
	if body.Ends != nil {
		if *body.Ends != "" && !clockOnly.MatchString(*body.Ends) {
			writeError(w, http.StatusBadRequest, "ends is a time, HH:MM")
			return
		}
		fields = append(fields, [2]string{"ends", yamlString(*body.Ends)})
	}
	if body.Days != nil {
		fields = append(fields, [2]string{"days", "[" + strings.Join(lower(*body.Days), ", ") + "]"})
	}
	if body.Who != nil {
		cur, _ := s.routines.get(r.PathValue("id"), members)
		fields = append(fields, [2]string{"who", whoLinksKeeping(*body.Who, members, cur.Lost)})
	}
	if body.Paused != nil {
		v := "false"
		if *body.Paused {
			v = "true"
		}
		fields = append(fields, [2]string{"paused", v})
	}
	fields = append(fields, routineConditionFields(body.StartArrive, body.EndLeave, body.EndDone)...)
	if len(fields) > 0 {
		if err := noteWriteFront(n, fields); err != nil {
			writeError(w, http.StatusInternalServerError, "couldn't save")
			return
		}
	}
	if body.Title != nil || body.Items != nil {
		lines := strings.Split(n.body, "\n")
		var keep []string
		for _, l := range lines {
			if body.Items != nil && taskLineRe.MatchString(l) {
				continue
			}
			if body.Title != nil && strings.HasPrefix(l, "# ") {
				t := strings.TrimSpace(*body.Title)
				if t == "" || utf8.RuneCountInString(t) > 60 {
					writeError(w, http.StatusBadRequest, "a routine needs a name")
					return
				}
				l = "# " + t
			}
			keep = append(keep, l)
		}
		body2 := strings.TrimRight(strings.Join(keep, "\n"), "\n") + "\n"
		if body.Items != nil {
			body2 += "\n"
			for _, it := range *body.Items {
				if t := strings.TrimSpace(strings.ReplaceAll(it, "\n", " ")); t != "" {
					body2 += "- [ ] " + t + "\n"
				}
			}
		}
		n.body = body2
		if err := noteWriteBody(n); err != nil {
			writeError(w, http.StatusInternalServerError, "couldn't save")
			return
		}
	}
	l, _ := s.routines.get(r.PathValue("id"), members)
	writeJSON(w, http.StatusOK, l)
}

// POST /api/routines/{id}/start {who}: start a routine now for these people (their
// ticks start fresh), on top of whatever's on. A display's id puts it on that TV.
// POST /api/routines/{id}/stop {who?}: take it off again.
func (s *Server) handleStartRoutine(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.moduleOn(w, me, "routines", s.routines != nil) {
		return
	}
	if a := r.PathValue("action"); a != "start" && a != "stop" {
		http.NotFound(w, r)
		return
	}
	members := s.store.Members()
	l, err := s.routines.get(r.PathValue("id"), members)
	if err != nil {
		writeError(w, http.StatusNotFound, "no such routine")
		return
	}
	var body struct {
		Who []string `json:"who"`
	}
	if r.ContentLength != 0 && !readJSON(w, r, &body) {
		return
	}
	who := []string{}
	for _, id := range body.Who {
		if slices.ContainsFunc(members, func(m Member) bool { return m.ID == id }) {
			who = append(who, id)
		}
	}
	if len(who) == 0 {
		who = []string{me.ID}
	}
	// Children start their own; grown-ups start anyone's.
	if !s.canEditRoutines(me) && (len(who) != 1 || who[0] != me.ID) {
		writeError(w, http.StatusForbidden, "you can start a routine for yourself")
		return
	}
	stop := r.PathValue("action") == "stop"
	s.store.mu.Lock()
	today := familyDay(time.Now())
	starts := s.store.d.RoutineStarts[:0]
	for _, st := range s.store.d.RoutineStarts {
		if sameDay(familyDay(time.UnixMilli(st.At)), today) { // only today's are kept
			starts = append(starts, st)
		}
	}
	if stop {
		for i := range starts {
			if starts[i].RoutineID == l.ID {
				starts[i].Who = slices.DeleteFunc(starts[i].Who, func(id string) bool { return slices.Contains(who, id) })
				if len(starts[i].Who) == 0 {
					starts[i].Stopped = true
				}
			}
		}
	} else {
		starts = append(starts, RoutineStart{RoutineID: l.ID, Who: who, At: time.Now().UnixMilli(), By: me.ID})
	}
	s.store.d.RoutineStarts = starts
	err = s.store.saveLocked()
	s.store.mu.Unlock()
	taskChanges.ring()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save")
		return
	}
	if !stop {
		// A fresh start: the ticks clear.
		if n, _, err := s.routines.find(l.ID); err == nil {
			last, _ := n.field("famlogic_reset")
			ticked := slices.ContainsFunc(l.Items, func(it ListItem) bool { return it.Done || len(it.DoneBy) > 0 })
			n.body = clearTicks(n.body, l.Who, last != "" || ticked)
			_ = noteWriteBody(n)
			_ = noteWriteFront(n, [][2]string{{"famlogic_reset", time.Now().Format(timeLayout)}})
		}
		var to []string
		for _, id := range who {
			if id != me.ID {
				to = append(to, id)
			}
		}
		s.store.ChoreEvents(to, Event{Type: EventRoutineStart, MemberID: me.ID, Name: me.Name, Title: l.Title, Note: l.ID})
	}
	l, _ = s.routines.get(l.ID, members)
	writeJSON(w, http.StatusOK, l)
}

// routineTimesProblem: what's wrong with when a routine comes round ("" if nothing). A
// routine either is started by hand (no days, no times), or repeats on some days: all
// day, or from a start time to an end time (an end before the start is after midnight,
// as long as it's before the family's day ends).
func routineTimesProblem(starts, ends string, allDay bool, days []string) string {
	if starts != "" && !clockOnly.MatchString(starts) {
		return "starts is a time, HH:MM"
	}
	if ends != "" && !clockOnly.MatchString(ends) {
		return "ends is a time, HH:MM"
	}
	if allDay {
		return ""
	}
	if starts == "" && ends == "" {
		if len(days) > 0 {
			return "a routine that repeats is on all day, or has a start and an end time"
		}
		return "" // started by hand
	}
	if starts == "" || ends == "" {
		return "a routine that repeats is on all day, or has a start and an end time"
	}
	if starts == ends {
		return "the end time needs to be after the start time"
	}
	b := dayEndMinutes()
	norm := func(m int) int {
		if m < b {
			m += 24 * 60
		}
		return m
	}
	at, until := norm(clockMinutes(starts)), norm(clockMinutes(ends))
	if until <= at {
		until += 24 * 60
	}
	if until > 24*60+b {
		return "it would run past the end of the family's day (Settings → Server and backup → Time)"
	}
	return ""
}
