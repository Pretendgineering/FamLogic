package main

// Checklists that reset themselves: a packing or cleaning list unticks itself, to be used again.
// Front matter resets says when: a repeat as chores have (day, week, 2 weeks, month, mon,thu…),
// or done: the day after everything on it is done, so it's still there to see (and to take a tick
// back) until then. resets_on is the next day it will, as that day starts.
//
// A reset is a fresh time round: every tick goes, whoever's it was, points can be earned again
// (those already earned stay), what ended or started is as it was before, and days gone by move
// along with the list (or come off, if it has no repeat to move them by). Nothing is sent, and
// one that was due while the server or Tasks was off happens once, when they're back.
// (Routines come round on their own: resetRoutines.)

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
)

const resetsDone = "done"

// dayOn moves a day that's gone by along to the next one at or after day; "" if nothing says how.
func dayOn(every, d, day string) string {
	for d != "" && d < day {
		if every == "" || every == resetsDone {
			return ""
		}
		d = nextDue(every, d)
	}
	return d
}

// freshLines: a list's lines, all not done, for a time round that starts on day.
func freshLines(body, every, day string) string {
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		m := taskLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		text := m[3]
		for _, mark := range []*regexp.Regexp{doneMarkRe, earnMarkRe, doneByMarkRe, startedMarkRe, endedMarkRe} {
			text = mark.ReplaceAllString(text, "")
		}
		for _, mark := range []*regexp.Regexp{dueMarkRe, startMarkRe, endAtMarkRe} {
			text = mark.ReplaceAllStringFunc(text, func(s string) string {
				was := mark.FindStringSubmatch(s)[1][:len(dayLayout)]
				now := dayOn(every, was, day)
				if now == "" {
					return ""
				}
				return strings.Replace(s, was, now, 1)
			})
		}
		lines[i] = m[1] + "- [ ] " + strings.TrimSpace(text)
	}
	return strings.Join(lines, "\n")
}

// reset starts a list again, on day. Its next one (resets_on) moves along if this was it.
func (l *lists) reset(id, day string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	n, _, err := l.find(id)
	if err != nil {
		return err
	}
	every, _ := n.field("resets")
	next, _ := n.field("resets_on")
	ends, _ := n.field("ends")
	if every == resetsDone {
		next = ""
	} else if every != "" {
		next = nextAfter(every, next, day)
	}
	n.body = freshLines(n.body, every, day)
	fields := [][2]string{}
	if every != "" {
		fields = append(fields, [2]string{"resets_on", next})
	}
	for _, k := range []string{"points_to", "ended", "started", "started_by"} {
		if v, _ := n.field(k); v != "" {
			fields = append(fields, [2]string{k, ""})
		}
	}
	if len(ends) >= len(dayLayout) {
		if d := dayOn(every, ends[:len(dayLayout)], day); d != "" {
			ends = d + ends[len(dayLayout):]
		} else {
			ends = ""
		}
		fields = append(fields, [2]string{"ends", ends})
	}
	return noteWriteFront(n, fields) // (and its lines, in the one write)
}

func isDay(v string) bool {
	_, err := time.Parse(dayLayout, v)
	return err == nil
}

// nextAfter: the next day a repeat comes round after day, counting from the last one.
func nextAfter(every, last, day string) string {
	if every == resetsDone {
		return nextDue("day", day)
	}
	if !isDay(last) {
		last = day
	}
	for last <= day {
		last = nextDue(every, last)
	}
	return last
}

// resetLists starts again the lists whose day has come, and keeps track of when the others will.
func (s *Server) resetLists(now time.Time) {
	if s.lists == nil {
		return
	}
	day, changed := familyDay(now).Format(dayLayout), false
	for _, l := range s.lists.all(s.store.Members()) {
		next := l.ResetsOn
		switch {
		case l.Resets == "":
			continue
		case l.Resets == resetsDone && !allDone(l):
			next = "" // not finished, or something was added since
		case !isDay(next):
			next = nextAfter(l.Resets, "", day)
		case next <= day:
			if s.lists.reset(l.ID, day) == nil {
				s.startIfThere(l.ID)
				changed = true
			}
			continue
		}
		if next != l.ResetsOn {
			changed = s.lists.setFront(l.ID, [][2]string{{"resets_on", next}}) == nil || changed
		}
	}
	if changed {
		taskChanges.ring()
	}
}

func allDone(l List) bool {
	return len(l.Items) > 0 && !slices.ContainsFunc(l.Items, func(it ListItem) bool { return !it.Done })
}

func (l *lists) setFront(id string, fields [][2]string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	n, _, err := l.find(id)
	if err != nil {
		return err
	}
	return noteWriteFront(n, fields)
}

// listResetJob looks once a minute, and as the server starts for those due while it was down.
func (s *Server) listResetJob() Job {
	return Job{Name: "checklists that reset", Module: "todos", Every: time.Minute, Start: true,
		Run: func(_ context.Context, now time.Time) { s.resetLists(now) }}
}

// resettable is the list asked for, if me may say when it starts again: whoever may change the
// list and, as its points would be earned again, may give points if it has any.
func (s *Server) resettable(w http.ResponseWriter, r *http.Request, me *Member) (List, bool) {
	if !s.listsSetup(w, me) {
		return List{}, false
	}
	l, ok := s.visibleList(w, r, me)
	if !ok || !sharedMayChange(w, l) {
		return List{}, false
	}
	pays := l.Points > 0 || slices.ContainsFunc(l.Items, func(it ListItem) bool { return it.Points > 0 })
	switch {
	case !me.may("todos/edit_shared"):
		writeError(w, http.StatusForbidden, "ask a grown-up")
	case pays && !me.may("todos/set_points"):
		writeError(w, http.StatusForbidden, "it has points to earn, so a parent says when it starts again")
	default:
		return l, true
	}
	return List{}, false
}

// PUT /api/lists/{id}/resets {every, on?}: when it resets itself ("" for never). on: the first
// day it does (default: one repeat from today).
func (s *Server) handleListResets(w http.ResponseWriter, r *http.Request, me *Member) {
	l, ok := s.resettable(w, r, me)
	if !ok {
		return
	}
	var body struct {
		Every string `json:"every"`
		On    string `json:"on"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	body.Every, body.On = strings.TrimSpace(body.Every), strings.TrimSpace(body.On)
	if body.Every != resetsDone && !validEvery(body.Every) {
		writeError(w, http.StatusBadRequest, "it resets every day, weekdays, week, 2 weeks, month or days like mon,thu, or once it's done")
		return
	}
	// Someone's own To-Do list is where one-off things go: they'd all come back.
	if body.Every != "" && s.listOwner(l) != nil {
		writeError(w, http.StatusBadRequest, "someone's own To-Do list doesn't reset: make a checklist for this")
		return
	}
	switch {
	case body.Every == "" || body.Every == resetsDone:
		body.On = "" // for done, worked out once it is
	case body.On == "":
		body.On = nextDue(body.Every, today())
	case !isDay(body.On) || body.On <= today():
		writeError(w, http.StatusBadRequest, "the first day it resets is a day after today (YYYY-MM-DD)")
		return
	}
	if err := s.lists.setFront(l.ID, [][2]string{{"resets", body.Every}, {"resets_on", body.On}}); err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save")
		return
	}
	s.resetLists(time.Now()) // done already: it says when
	s.writeListNow(w, me, l.ID)
}

// POST /api/lists/{id}/reset: untick everything now. It can be undone.
func (s *Server) handleResetList(w http.ResponseWriter, r *http.Request, me *Member) {
	l, ok := s.resettable(w, r, me)
	if !ok {
		return
	}
	before := s.lists.copy(l.ID)
	if err := s.lists.reset(l.ID, today()); err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save")
		return
	}
	s.startIfThere(l.ID)
	if after := s.lists.copy(l.ID); after != before {
		s.offerUndo(w, me, "todos", said("Unticked", l.Title), func() error { return s.lists.putBack(l.ID, before, after) })
	}
	s.writeListNow(w, me, l.ID)
}

// writeListNow answers with a list as it is after a change, and tells open apps.
func (s *Server) writeListNow(w http.ResponseWriter, me *Member, id string) {
	got, _ := s.lists.get(id, s.store.Members())
	taskChanges.ring()
	s.writeList(w, me, got)
}

func (l *lists) noteOf(id string) (*note, error) {
	n, _, err := l.find(id)
	return n, err
}

func (l *lists) copy(id string) noteCopy { return copyNote(&l.mu, l.noteOf, id) }
func (l *lists) putBack(id string, before, after noteCopy) error {
	return putNoteBack(&l.mu, l.noteOf, id, before, after)
}
