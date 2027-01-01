package main

// Routines' start and end conditions, besides their times.
//
//   start_arrive: [Home]  while it's on (its days and times, or all day), it only comes on for
//                         someone once they're at one of these places: at once if they already
//                         are, otherwise when they get there.
//   end_leave: [Home]     it ends for someone when they leave one of these places.
//   end_done: true        it ends for someone once they've done every step.
//
// Its end time is an end too. Whichever end comes first wins; the others don't matter after
// that. When it ends, why is kept (RoutineEnd), the steps that weren't done stay not done (it
// isn't counted as finished), and they're marked as missed when it next comes round
// (%%missed%%, or %%missed:<id>,…%% for one shared by several people), so a small sign shows
// what was missed last time. A child's routine ending goes on the family feed, for grown-ups.

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// routinesData is what Routines keeps in the data file (store.go).
type routinesData struct {
	// RoutineStarts: routines started by hand today (Routines), on top of the timed ones.
	RoutineStarts []RoutineStart `json:"routineStarts,omitempty"`
	// RoutineEnds: the last 60 days' routine ends, each with why (see routine_conditions.go).
	RoutineEnds []RoutineEnd `json:"routineEnds,omitempty"`
	// RoutinesOn: the routines on for each person at the last minute's look (person → routine →
	// when this time round began, ms), so an end while the server was down is still noticed.
	RoutinesOn map[string]map[string]int64 `json:"routinesOn,omitempty"`
}

// RoutineEnd: a routine ended for one person, and why ("left Home", "all done", "its time ended").
type RoutineEnd struct {
	RoutineID string `json:"routineId"`
	Who       string `json:"who"`
	At        int64  `json:"at"`
	Why       string `json:"why"`
	Left      int    `json:"left,omitempty"` // steps that weren't done
}

const EventRoutineEnd = "routine_end" // the timeline: a child's routine ended (Note: why; Level: steps left)

// placesNamed: whether name is one of names (case and spaces don't matter).
func placeIn(names []string, name string) bool {
	return slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(strings.TrimSpace(n), strings.TrimSpace(name)) })
}

// atPlace: whether m is at one of the named places now.
func (s *Server) atPlace(m Member, names []string) bool {
	for _, p := range s.store.PlacesFor(m.ID) {
		if !placeIn(names, p.Name) {
			continue
		}
		if pr := m.Presence[p.ID]; pr != nil {
			if pr.Near != nil && *pr.Near || pr.Near == nil && pr.Inside {
				return true
			}
		}
	}
	return false
}

// routineEnded: when the routine last ended for who, if that was at or after since.
func (s *Server) routineEnded(id, who string, since time.Time) (RoutineEnd, bool) {
	s.store.mu.RLock()
	defer s.store.mu.RUnlock()
	for i := len(s.store.d.RoutineEnds) - 1; i >= 0; i-- {
		e := s.store.d.RoutineEnds[i]
		if e.RoutineID == id && e.Who == who && e.At >= since.UnixMilli() {
			return e, true
		}
	}
	return RoutineEnd{}, false
}

// arrivedFor: whether the routine was started for who by their arriving somewhere, since since.
func (s *Server) arrivedFor(id, who string, since time.Time) bool {
	s.store.mu.RLock()
	defer s.store.mu.RUnlock()
	for _, st := range s.store.d.RoutineStarts {
		if st.RoutineID == id && st.By == "arrive" && st.At >= since.UnixMilli() && slices.Contains(st.Who, who) {
			return true
		}
	}
	return false
}

// stepsLeft: how many steps who hasn't done.
func stepsLeft(l List, who string) int {
	n := 0
	for _, it := range l.Items {
		if !it.Done && !slices.Contains(it.DoneBy, who) {
			n++
		}
	}
	return n
}

// endRoutine records that a routine ended for who (once for each time it's on), and tells the
// family feed. since: when this time round began (an end before it is from an earlier time).
func (s *Server) endRoutine(l List, who, why string, since time.Time) {
	left := stepsLeft(l, who)
	now := time.Now()
	keep := familyDay(now).AddDate(0, 0, -routineEndDays)
	s.store.mu.Lock()
	// Whether it already ended this time round is looked at under the same lock as the end is
	// kept, so two noticing it at once (leaving a place as its time runs out) keep it once.
	for _, e := range s.store.d.RoutineEnds {
		if e.RoutineID == l.ID && e.Who == who && e.At >= since.UnixMilli() {
			s.store.mu.Unlock()
			return
		}
	}
	ends := s.store.d.RoutineEnds[:0]
	for _, e := range s.store.d.RoutineEnds {
		if !familyDay(time.UnixMilli(e.At)).Before(keep) {
			ends = append(ends, e)
		}
	}
	if len(ends) >= maxRoutineEnds {
		ends = append(ends[:0], ends[len(ends)-maxRoutineEnds+1:]...)
	}
	s.store.d.RoutineEnds = append(ends, RoutineEnd{RoutineID: l.ID, Who: who, At: now.UnixMilli(), Why: why, Left: left})
	_ = s.store.saveLocked()
	m := s.store.d.Members[who]
	s.store.mu.Unlock()
	taskChanges.ring()
	if m != nil && m.role() == RoleChild {
		s.store.AddTimeline(Event{Type: EventRoutineEnd, MemberID: who, Name: m.Name, Title: l.Title, Note: why, Level: left})
	}
}

// How long routine ends are kept (for the history), and at most how many.
const (
	routineEndDays = 60
	maxRoutineEnds = 5000
)

// routineArrive and routineLeave: someone came into, or left, a place (see fenceTasks).
func (s *Server) routinePlace(memberID, placeName string, leaving bool) {
	if s.routines == nil || !s.store.Modules().Enabled["routines"] {
		return
	}
	members := s.store.Members()
	i := slices.IndexFunc(members, func(m Member) bool { return m.ID == memberID })
	if i < 0 {
		return
	}
	me := members[i]
	all := s.routines.all(members)
	now := time.Now()
	if leaving {
		cur := map[string]string{}
		for id, c := range s.currentRoutines(all, members, now) {
			cur[id] = c.ID
		}
		for _, id := range s.activeRoutines(all, members, cur)[memberID] {
			j := slices.IndexFunc(all, func(l List) bool { return l.ID == id })
			if j >= 0 && placeIn(all[j].EndLeave, placeName) {
				s.endRoutine(all[j], memberID, "left "+placeName, s.routineSince(all[j], memberID, all, members, now))
			}
		}
		return
	}
	for _, l := range all {
		if l.Paused || !placeIn(l.StartArrive, placeName) || (!l.forAnyone() && !slices.Contains(l.Who, memberID)) {
			continue
		}
		if len(l.Who) == 0 && !me.inFamily() {
			continue
		}
		since, open := s.routineWindow(l, members, now)
		if !open {
			continue
		}
		if _, ended := s.routineEnded(l.ID, memberID, since); ended || s.arrivedFor(l.ID, memberID, since) {
			continue
		}
		s.addArrivalStart(l.ID, memberID, now)
		taskChanges.ring()
	}
}

// routineWindow: whether the routine may be on now (its days and times, or all day; or, with
// neither, any time: started by hand or by arriving), and since when.
func (s *Server) routineWindow(l List, members []Member, now time.Time) (time.Time, bool) {
	fd := familyDay(now)
	dayStart := time.Date(fd.Year(), fd.Month(), fd.Day(), 0, dayEndMinutes(), 0, 0, now.Location())
	if !l.AllDay && l.Starts == "" {
		return dayStart, len(l.Days) == 0 || containsStr(lower(l.Days), weekdayKeys[fd.Weekday()])
	}
	day := weekdayKeys[fd.Weekday()]
	mins := dayMinutes(now)
	for _, sl := range s.routineSlots([]List{l}, members) {
		if sl.routineID != l.ID || (len(sl.days) > 0 && !containsStr(sl.days, day)) {
			continue
		}
		at, until := slotSpan(sl)
		if until < 0 {
			until = 24*60 + dayEndMinutes()
		}
		if at <= mins && mins < until {
			return time.Date(fd.Year(), fd.Month(), fd.Day(), 0, at, 0, 0, now.Location()), true
		}
	}
	return time.Time{}, false
}

// routineSince: when this time round of a routine began for who (its slot today, or when it
// was started), for telling an end this time from one an earlier time.
func (s *Server) routineSince(l List, who string, all []List, members []Member, now time.Time) time.Time {
	if c, ok := s.currentRoutines(all, members, now)[who]; ok && c.ID == l.ID {
		return c.Since
	}
	since := time.Time{}
	s.store.mu.RLock()
	for _, st := range s.store.d.RoutineStarts {
		if st.RoutineID == l.ID && slices.Contains(st.Who, who) && time.UnixMilli(st.At).After(since) {
			since = time.UnixMilli(st.At)
		}
	}
	s.store.mu.RUnlock()
	if since.IsZero() {
		since, _ = s.routineWindow(l, members, now)
	}
	return since
}

// routineDoneBy: after a tick, a routine that ends once it's done ends for whoever has now
// done every step.
func (s *Server) routineDoneBy(l List, people []string) {
	if !l.EndDone {
		return
	}
	members := s.store.Members()
	all := s.routines.all(members)
	now := time.Now()
	for _, who := range people {
		if stepsLeft(l, who) == 0 && len(l.Items) > 0 {
			s.endRoutine(l, who, "all done", s.routineSince(l, who, all, members, now))
		}
	}
}

// routineEndsJob notices, once a minute, routines that went off for someone by their end
// time (the other ends are noticed as they happen), so why is kept and the feed hears of it.
// While Routines is off, what was on is let go, so switching it on again ends nothing days late.
func (s *Server) routineEndsJob() Job {
	prev := s.store.RoutinesOn() // person → routine → since, as it was before a restart
	keep := func(next map[string]map[string]time.Time) {
		if !sameRoutinesOn(prev, next) {
			s.store.SetRoutinesOn(next)
		}
		prev = next
	}
	return Job{Name: "routines' ends", Module: "routines", Every: time.Minute,
		Run: func(_ context.Context, now time.Time) { keep(s.noticeRoutineEnds(prev, now)) },
		Off: func(time.Time) { keep(nil) }}
}

func sameRoutinesOn(a, b map[string]map[string]time.Time) bool {
	if len(a) != len(b) {
		return false
	}
	for who, ids := range a {
		if len(ids) != len(b[who]) {
			return false
		}
		for id, since := range ids {
			if o, ok := b[who][id]; !ok || !o.Equal(since) {
				return false
			}
		}
	}
	return true
}

// RoutinesOn: the routines on at the last look (see routineEndsJob).
func (s *Store) RoutinesOn() map[string]map[string]time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := map[string]map[string]time.Time{}
	for who, ids := range s.d.RoutinesOn {
		out[who] = map[string]time.Time{}
		for id, ms := range ids {
			out[who][id] = time.UnixMilli(ms)
		}
	}
	return out
}

func (s *Store) SetRoutinesOn(on map[string]map[string]time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.d.RoutinesOn = map[string]map[string]int64{}
	for who, ids := range on {
		if len(ids) == 0 {
			continue
		}
		s.d.RoutinesOn[who] = map[string]int64{}
		for id, t := range ids {
			s.d.RoutinesOn[who][id] = t.UnixMilli()
		}
	}
	_ = s.saveLocked()
}

func (s *Server) noticeRoutineEnds(prev map[string]map[string]time.Time, now time.Time) map[string]map[string]time.Time {
	if s.routines == nil {
		return prev
	}
	members := s.store.Members()
	all := s.routines.all(members)
	curNow := map[string]string{}
	for id, c := range s.currentRoutines(all, members, now) {
		curNow[id] = c.ID
	}
	next := map[string]map[string]time.Time{}
	for who, ids := range s.activeRoutines(all, members, curNow) {
		next[who] = map[string]time.Time{}
		for _, id := range ids {
			if j := slices.IndexFunc(all, func(l List) bool { return l.ID == id }); j >= 0 {
				if since, ok := prev[who][id]; ok {
					next[who][id] = since
				} else {
					next[who][id] = s.routineSince(all[j], who, all, members, now)
				}
			}
		}
	}
	for who, was := range prev {
		for id, since := range was {
			if _, still := next[who][id]; still {
				continue
			}
			j := slices.IndexFunc(all, func(l List) bool { return l.ID == id })
			if j < 0 {
				continue
			}
			why := "its time ended"
			if stepsLeft(all[j], who) == 0 {
				why = "all done"
			}
			s.endRoutine(all[j], who, why, since)
		}
	}
	return next
}

// lastEnd: why a routine last ended for who (today or yesterday), for showing beside it.
func (s *Server) lastEnds(id string) map[string]RoutineEnd {
	out := map[string]RoutineEnd{}
	s.store.mu.RLock()
	defer s.store.mu.RUnlock()
	for _, e := range s.store.d.RoutineEnds {
		if e.RoutineID == id {
			out[e.Who] = e
		}
	}
	return out
}

// endWords: a routine's end, in a few words ("Ended at 8:12: left Home, 2 steps not done").
func endWords(e RoutineEnd) string {
	s := "Ended " + time.UnixMilli(e.At).Format("3:04pm") + ": " + e.Why
	if e.Left == 1 {
		s += ", 1 step not done"
	} else if e.Left > 1 {
		s += fmt.Sprintf(", %d steps not done", e.Left)
	}
	return s
}

// fieldList: a front-matter field that's a list ([a, b]), or one plain value.
func fieldList(n *note, key string) []string {
	v, list := n.field(key)
	if list == nil && v != "" && !strings.HasPrefix(v, "[") {
		return []string{v}
	}
	return list
}

// placesField: place names for the front matter ([], to clear).
func placesField(names []string) string {
	var q []string
	for _, n := range names {
		if n = strings.TrimSpace(n); n != "" && !slices.Contains(q, yamlString(n)) {
			q = append(q, yamlString(n))
		}
	}
	return "[" + strings.Join(q, ", ") + "]"
}

// routineConditionFields: the front matter for a routine's place starts and ends, and ending
// once done (nil: not changed).
func routineConditionFields(startArrive, endLeave *[]string, endDone *bool) [][2]string {
	var f [][2]string
	if startArrive != nil {
		f = append(f, [2]string{"start_arrive", placesField(*startArrive)})
	}
	if endLeave != nil {
		f = append(f, [2]string{"end_leave", placesField(*endLeave)})
	}
	if endDone != nil {
		v := "false"
		if *endDone {
			v = "true"
		}
		f = append(f, [2]string{"end_done", v})
	}
	return f
}

// addArrivalStart: a routine came on for who by their arriving (or being there when it came
// round). Starts from before today are let go at the same time.
func (s *Server) addArrivalStart(id, who string, now time.Time) {
	today := familyDay(now)
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	starts := s.store.d.RoutineStarts[:0]
	for _, st := range s.store.d.RoutineStarts {
		if sameDay(familyDay(time.UnixMilli(st.At)), today) {
			starts = append(starts, st)
		}
	}
	s.store.d.RoutineStarts = append(starts, RoutineStart{RoutineID: id, Who: []string{who}, At: now.UnixMilli(), By: "arrive"})
	_ = s.store.saveLocked()
}

// GET /api/routines/ends?days=14: how routines ended lately (newest first), for the routines
// the asker may see, and only their own ends unless they're a grown-up or the family display
// (as on the feed). Up to routineEndDays days back.
func (s *Server) handleRoutineEnds(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.routineSetup(w, me) {
		return
	}
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	if days <= 0 || days > routineEndDays {
		days = 14
	}
	members := s.store.Members()
	seen := map[string]List{}
	for _, l := range s.routines.all(members) {
		if seesRoutine(me, l) {
			seen[l.ID] = l
		}
	}
	from := familyDay(time.Now()).AddDate(0, 0, -days+1).UnixMilli()
	s.store.mu.RLock()
	ends := slices.Clone(s.store.d.RoutineEnds)
	s.store.mu.RUnlock()
	out := []map[string]any{}
	for i := len(ends) - 1; i >= 0; i-- {
		e := ends[i]
		l, ok := seen[e.RoutineID]
		if !ok || e.At < from || (e.Who != me.ID && !me.may("routines/complete_others")) {
			continue
		}
		name := ""
		if m := memberByIDIn(members, e.Who); m != nil {
			name = m.Name
		}
		out = append(out, map[string]any{"routineId": e.RoutineID, "title": l.Title, "who": e.Who, "name": name,
			"at": e.At, "why": e.Why, "left": e.Left, "words": endWords(e)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"ends": out, "days": days})
}

func memberByIDIn(members []Member, id string) *Member {
	for i := range members {
		if members[i].ID == id {
			return &members[i]
		}
	}
	return nil
}
