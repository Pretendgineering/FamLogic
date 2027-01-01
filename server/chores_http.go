package main

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// ---- stars

// AddStars changes someone's stars (never below 0) and returns the new total.
func (s *Store) AddStars(id string, delta int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.d.Members[id]
	if !ok {
		return 0, ErrNotFound
	}
	m.Stars = max(0, m.Stars+delta)
	return m.Stars, s.saveLocked()
}

// SetStars sets someone's stars (a parent resetting or spending them).
func (s *Store) SetStars(id string, n int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.d.Members[id]
	if !ok {
		return ErrNotFound
	}
	m.Stars = max(0, n)
	return s.saveLocked()
}

// ChoreEvents tells people about a chore (alerts to one person each).
func (s *Store) ChoreEvents(to []string, e Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range to {
		if _, ok := s.d.Members[id]; ok {
			ev := e
			ev.To = id
			s.addEventLocked(ev)
		}
	}
	_ = s.saveLocked()
}

// ---- who may do what

func (s *Server) choreSetup(w http.ResponseWriter, me *Member) bool {
	if s.chores == nil {
		writeError(w, http.StatusServiceUnavailable, "chores need the notes vault, which isn't available on this server")
		return false
	}
	if !me.may("chores/view") {
		writeError(w, http.StatusForbidden, "Chores isn't switched on for you")
		return false
	}
	return true
}

func (s *Server) chorePeople() []Member { return s.store.Members() }

func validChoreInput(in ChoreInput, members []Member, creating bool) string {
	if creating && (in.Title == nil || strings.TrimSpace(*in.Title) == "") {
		return "a chore needs a name"
	}
	if in.Title != nil && utf8.RuneCountInString(strings.TrimSpace(*in.Title)) > 80 {
		return "keep the name to 80 characters"
	}
	if in.Every != nil && !validEvery(*in.Every) {
		return `"every" is day, weekdays, week, month, "2 weeks", "3 days" or days like "mon,thu" (or empty for once)`
	}
	if in.Due != nil && *in.Due != "" && !dateRe.MatchString(*in.Due) {
		return "due is a date: YYYY-MM-DD"
	}
	if in.Stars != nil && (*in.Stars < 0 || *in.Stars > 100) {
		return "stars: 0 to 100"
	}
	if in.Notes != nil && utf8.RuneCountInString(*in.Notes) > 2000 {
		return "notes: 2000 characters at most"
	}
	if in.Who != nil {
		for _, id := range *in.Who {
			if !slices.ContainsFunc(members, func(m Member) bool { return m.ID == id }) {
				return "who: unknown person " + id
			}
		}
	}
	if in.Ends != nil && *in.Ends != "" && !clockOnly.MatchString(*in.Ends) {
		return "ends is a time of day: HH:MM"
	}
	if in.Starts != nil && *in.Starts != "" && !clockOnly.MatchString(*in.Starts) {
		return "starts is a time of day: HH:MM"
	}
	if deref(in.Starts) != "" && deref(in.Ends) != "" && endsMinutes(*in.Starts) >= endsMinutes(*in.Ends) {
		return "it can't start after it ends"
	}
	if creating && (deref(in.Ends) != "" || len(derefList(in.EndLeave)) > 0) && deref(in.Every) == "" {
		return "only a repeating chore ends without being done"
	}
	return ""
}

// ---- HTTP

// choreAuth: phones, agents and parents' console logins as usual; the main admin's
// console login (which isn't a family member) acts as a grown-up called "Admin".
func (s *Server) choreAuth(h deviceHandler) http.HandlerFunc {
	dev := s.device(h)
	h = s.gated(h)
	return func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			if sess := s.session(r); sess.Valid() && sess.Member == nil && sess.Admin() {
				if m := s.ownerAsMember(); m != nil {
					h(w, r, m)
					return
				}
				h(w, r, &Member{ID: "admin", Name: "Admin", Role: RoleParent})
				return
			}
		}
		dev(w, r)
	}
}

// seesChore: a younger child sees only the chores given to them by name: "everyone" leaves them
// out (unless an admin gave them Chores in full).
func seesChore(me *Member, c Chore) bool {
	return me.may("chores/view_all") || slices.Contains(c.Who, me.ID)
}

// choresThisMorning: chores for me, or for anyone, due today or before and still to do.
func (s *Server) choresThisMorning(me *Member, now time.Time) []string {
	if s.chores == nil || !me.may("chores/view") {
		return nil
	}
	list, err := s.chores.list(s.chorePeople(), false)
	if err != nil {
		return nil
	}
	day := familyDay(now).Format(dayLayout)
	var out []string
	for _, c := range list {
		if !seesChore(me, c) || !(c.forAnyone() || slices.Contains(c.Who, me.ID)) || c.Finished || c.Due > day ||
			slices.ContainsFunc(c.Done, func(d ChoreDone) bool { return d.Date == day }) {
			continue
		}
		out = append(out, lateText(c.Title, c.Due, day))
	}
	return out
}

// lateText marks something that was due before today.
func lateText(title, due, day string) string {
	if due != "" && due < day {
		return title + " (overdue)"
	}
	return title
}

// GET /api/chores: every chore, and everyone's stars.
func (s *Server) handleChores(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.choreSetup(w, me) {
		return
	}
	people := s.chorePeople()
	list, err := s.chores.list(people, r.URL.Query().Get("archived") == "1")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't read the chores")
		return
	}
	list = slices.DeleteFunc(list, func(c Chore) bool { return !seesChore(me, c) })
	// A family display shows the whole family's chores, not one person's.
	if me.Display {
		members := s.store.Members()
		list = slices.DeleteFunc(list, func(c Chore) bool { return !sharedWithHouse(me, c.Who, members) })
	}
	stars := map[string]int{}
	for _, m := range people {
		if m.Stars > 0 {
			stars[m.ID] = m.Stars
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"chores": list, "stars": stars, "today": today(),
		"canEdit": me.may("chores/edit_shared"), "level": me.levelWord("chores", "create_own", "edit_shared")})
}

// POST /api/chores: a new chore. Children allowed to "add" may only make their own.
func (s *Server) handleCreateChore(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.choreSetup(w, me) {
		return
	}
	var in ChoreInput
	if !readJSON(w, r, &in) {
		return
	}
	people := s.chorePeople()
	if msg := validChoreInput(in, people, true); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if msg := s.choreEndPlaces(me, &in); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if msg := s.checkChoreAfter(me, "", in.After); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if !me.may("chores/create_shared") {
		own := in.Who != nil && len(*in.Who) == 1 && (*in.Who)[0] == me.ID
		if !me.may("chores/create_own") || !own {
			writeError(w, http.StatusForbidden, "you can only add chores for yourself")
			return
		}
		in.Stars = nil // stars are for parents to give
	}
	ch, err := s.chores.create(in, people)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save the chore")
		return
	}
	// Tell the people it's for (not whoever made it).
	var to []string
	for _, id := range ch.Who {
		if id != me.ID {
			to = append(to, id)
		}
	}
	s.store.ChoreEvents(to, Event{Type: EventChore, Kind: "new", MemberID: me.ID, Name: me.Name, Title: ch.Title, Note: ch.ID})
	s.writeChore(w, ch)
}

// writeChore answers with a chore as it stands among the others (what it waits for).
func (s *Server) writeChore(w http.ResponseWriter, ch Chore) {
	if c, ok := s.choreByID(ch.ID); ok {
		ch = c
	}
	writeJSON(w, http.StatusOK, ch)
}

// PATCH /api/chores/{id}
func (s *Server) handleUpdateChore(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.choreSetup(w, me) {
		return
	}
	if !me.may("chores/edit_shared") {
		writeError(w, http.StatusForbidden, "only a parent can change chores")
		return
	}
	var in ChoreInput
	if !readJSON(w, r, &in) {
		return
	}
	people := s.chorePeople()
	if msg := validChoreInput(in, people, false); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if msg := s.choreEndPlaces(me, &in); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if msg := s.checkChoreAfter(me, r.PathValue("id"), in.After); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	// A chore Home care keeps: its name and how often it comes round belong to Home
	// care (changing them here would drift out of step); who does it, points,
	// reminders and notes can still change here.
	if c, ok := s.choreByID(r.PathValue("id")); ok && fromHomeCare(c) {
		if (in.Title != nil && *in.Title != c.Title) || (in.Every != nil && *in.Every != c.Every) || (in.Due != nil && *in.Due != c.Due) {
			writeError(w, http.StatusConflict, "this chore comes from Home care: change its name or how often it repeats there")
			return
		}
		in.Title, in.Every, in.Due = nil, nil, nil
	}
	before := s.chores.copy(r.PathValue("id"))
	ch, err := s.chores.update(r.PathValue("id"), in, people)
	if errors.Is(err, errNoChore) {
		writeError(w, http.StatusNotFound, "no such chore")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save the chore")
		return
	}
	if after := s.chores.copy(ch.ID); after != before {
		s.offerUndo(w, me, "chores", said("Changed", ch.Title), func() error { return s.chores.putBack(ch.ID, before, after) })
	}
	s.writeChore(w, ch)
}

// DELETE /api/chores/{id}: retired (kept in the vault, hidden in the apps).
func (s *Server) handleArchiveChore(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.choreSetup(w, me) {
		return
	}
	if !me.may("chores/edit_shared") {
		writeError(w, http.StatusForbidden, "only a parent can remove chores")
		return
	}
	c, ok := s.choreByID(r.PathValue("id"))
	if ok && fromHomeCare(c) {
		writeError(w, http.StatusConflict, "this chore comes from Home care: switch it off there")
		return
	}
	before := s.chores.copy(r.PathValue("id"))
	if err := s.chores.archive(r.PathValue("id")); err != nil {
		writeError(w, http.StatusNotFound, "no such chore")
		return
	}
	if after := s.chores.copy(r.PathValue("id")); ok {
		s.offerUndo(w, me, "chores", said("Removed", c.Title), func() error { return s.chores.putBack(c.ID, before, after) })
	}
	w.WriteHeader(http.StatusNoContent)
}

// fromHomeCare: a chore Home care made and keeps in step with the home's profile.
func fromHomeCare(c Chore) bool {
	return strings.HasPrefix(c.Source, "home:") || strings.HasPrefix(c.Source, "home/")
}

// choreStillTo: m still has the chore to do. One done on or after since (YYYY-MM-DD) isn't.
func (s *Server) choreStillTo(m Member, id, since string) bool {
	if s.chores == nil || !s.store.ModuleOn("chores") {
		return false
	}
	c, ok := s.choreByID(id)
	return ok && !c.Finished && (c.forAnyone() || slices.Contains(c.Who, m.ID)) &&
		!slices.ContainsFunc(c.Done, func(d ChoreDone) bool { return d.Date >= since })
}

func (s *Server) choreByID(id string) (Chore, bool) {
	all, err := s.chores.list(s.chorePeople(), false)
	if err != nil {
		return Chore{}, false
	}
	for _, c := range all {
		if c.ID == id {
			return c, true
		}
	}
	return Chore{}, false
}

// POST /api/chores/{id}/done {date?, by?}: ticked off. By someone it's for (or
// anyone, if it's for nobody in particular); adults and agents can tick for others.
func (s *Server) handleChoreDone(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.choreSetup(w, me) {
		return
	}
	var body struct {
		Date string `json:"date"`
		By   string `json:"by"`
	}
	if r.ContentLength != 0 && !readJSON(w, r, &body) {
		return
	}
	if body.Date != "" && !dateRe.MatchString(body.Date) {
		writeError(w, http.StatusBadRequest, "date is YYYY-MM-DD")
		return
	}
	people := s.chorePeople()
	by := me
	if body.By != "" && body.By != me.ID {
		if !me.may("chores/complete_others") {
			writeError(w, http.StatusForbidden, "you can only tick off your own chores")
			return
		}
		i := slices.IndexFunc(people, func(m Member) bool { return m.ID == body.By })
		if i < 0 {
			writeError(w, http.StatusBadRequest, "by: unknown person")
			return
		}
		by = &people[i]
	}
	list, _ := s.chores.list(people, false)
	i := slices.IndexFunc(list, func(c Chore) bool { return c.ID == r.PathValue("id") })
	if i < 0 || (me.Display && !sharedWithHouse(me, withLost(list[i].Who, len(list[i].Unknown) > 0), s.store.Members())) { // a display: the family's only
		writeError(w, http.StatusNotFound, "no such chore")
		return
	}
	if !me.may("chores/complete_others") && !list[i].forAnyone() && !slices.Contains(list[i].Who, me.ID) {
		writeError(w, http.StatusForbidden, "that chore is someone else's")
		return
	}
	if !me.may("chores/complete") || (!me.may("chores/view_all") && !slices.Contains(list[i].Who, me.ID)) {
		writeError(w, http.StatusForbidden, "that chore isn't given to you; ask a grown-up")
		return
	}
	before, began := s.chores.copy(r.PathValue("id")), time.Now().UnixMilli()
	ch, day, changed, err := s.chores.tick(r.PathValue("id"), body.Date, by.Name, people)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save the chore")
		return
	}
	if changed {
		if ch.Stars > 0 {
			s.store.AddStars(by.ID, ch.Stars)
		}
		settled := s.settleBarters(ch.ID, by.ID, ch.Every != "")
		s.logUpkeepDone(ch, day) // a vehicle's or thing's upkeep: in its history too
		s.store.AddTimeline(Event{Type: EventChoreDone, MemberID: by.ID, Name: by.Name, Title: ch.Title, Level: ch.Stars, Note: ch.ID})
		// Parents hear about it (not the one who did it).
		var to []string
		for _, m := range people {
			if m.role() == RoleParent && m.ID != by.ID && m.ID != me.ID {
				to = append(to, m.ID)
			}
		}
		s.store.ChoreEvents(to, Event{Type: EventChore, Kind: "done", MemberID: by.ID, Name: by.Name, Title: ch.Title, Level: ch.Stars, Note: ch.ID})
		after, byID := s.chores.copy(ch.ID), by.ID
		s.offerUndo(w, me, "chores", said("Ticked off", ch.Title)+earned(ch.Stars), func() error {
			if err := s.chores.putBack(ch.ID, before, after); err != nil {
				return err
			}
			if ch.Stars > 0 {
				s.store.AddStars(byID, -ch.Stars)
			}
			s.unsettleBarters(settled)
			s.unlogUpkeepDone(ch, day)
			s.store.forgetChoreDone(ch.ID, began)
			return nil
		})
	}
	writeJSON(w, http.StatusOK, ch)
}

// POST /api/chores/{id}/undo {date?}: a parent takes a tick back (and its stars).
func (s *Server) handleChoreUndo(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.choreSetup(w, me) {
		return
	}
	var body struct {
		Date string `json:"date"`
	}
	if r.ContentLength != 0 && !readJSON(w, r, &body) {
		return
	}
	people := s.chorePeople()
	// Grown-ups can take back anyone's tick; a child, only their own (a misclick,
	// or not quite done after all). The family display acts for everyone.
	if me.Display { // the family's chores only
		list, _ := s.chores.list(people, false)
		if i := slices.IndexFunc(list, func(c Chore) bool { return c.ID == r.PathValue("id") }); i < 0 || !sharedWithHouse(me, withLost(list[i].Who, len(list[i].Unknown) > 0), s.store.Members()) {
			writeError(w, http.StatusNotFound, "no such chore")
			return
		}
	}
	if !me.may("chores/complete_others") {
		list, _ := s.chores.list(people, false)
		mine := false
		for _, c := range list {
			if c.ID != r.PathValue("id") || len(c.Done) == 0 {
				continue
			}
			date := body.Date
			if date == "" {
				date = c.Done[0].Date
			}
			for _, d := range c.Done {
				if d.Date == date && d.By == me.ID {
					mine = true
				}
			}
		}
		if !mine {
			writeError(w, http.StatusForbidden, "only the person who ticked it, or a grown-up, can take it back")
			return
		}
	}
	ch, by, day, err := s.chores.untick(r.PathValue("id"), body.Date, people)
	if errors.Is(err, errNoChore) {
		writeError(w, http.StatusNotFound, "no such chore")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save the chore")
		return
	}
	if by != "" && ch.Stars > 0 {
		s.store.AddStars(by, -ch.Stars)
	}
	if by != "" {
		s.unlogUpkeepDone(ch, day)
	}
	writeJSON(w, http.StatusOK, ch)
}

// POST /api/members/{id}/stars {add?, set?}: a parent gives, spends or resets stars.
func (s *Server) handleStars(w http.ResponseWriter, r *http.Request, me *Member) {
	if !me.may("chores/adjust_points") {
		writeError(w, http.StatusForbidden, "only a parent can change stars")
		return
	}
	var body struct {
		Add *int `json:"add"`
		Set *int `json:"set"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	id := r.PathValue("id")
	if m, ok := s.store.MemberByID(id); ok && m.Display {
		writeError(w, http.StatusBadRequest, "a display is a screen, not a person: it doesn't earn points")
		return
	}
	var err error
	switch {
	case body.Set != nil:
		err = s.store.SetStars(id, *body.Set)
	case body.Add != nil:
		_, err = s.store.AddStars(id, *body.Add)
	default:
		writeError(w, http.StatusBadRequest, "send add or set")
		return
	}
	if err != nil {
		writeError(w, http.StatusNotFound, "no such person")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// choreEndPlaces: the places a chore ends on leaving (and starts on arriving), by their own
// names, from places the person setting it can see.
func (s *Server) choreEndPlaces(me *Member, in *ChoreInput) string {
	for _, p := range []**[]string{&in.EndLeave, &in.StartArrive} {
		if *p == nil {
			continue
		}
		got, msg := s.placeNames(me, **p)
		if msg != "" {
			return msg
		}
		if got == nil {
			got = []string{}
		}
		*p = &got
	}
	return ""
}
