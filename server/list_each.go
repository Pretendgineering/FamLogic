package main

// A list each person does: one list for several people (packing for camp, for Sam and Mia), kept
// in one note, so an item added shows for all of them at once (live, see tasks_live.go); each
// ticks their own (%%done:<id>,…%% on the line, as on a routine for several people), and an
// item is ticked for the family once everyone has done it. An item given to one person (@Sam)
// is theirs alone and ticks as usual. Points on an item go to each person who does it, once
// each; ticking it again pays nothing, and taking the tick back takes theirs back.
// Off by default: a list for two grown-ups (the shopping) is still done once, by either.

import (
	"net/http"
	"slices"
)

// eachPeople: the people a list each person does is for.
func eachPeople(l List) []string {
	return slices.DeleteFunc(slices.Clone(l.Who), func(w string) bool { return w == "everyone" })
}

// eachList: whether the list is one each person does (and is for more than one).
func eachList(l List) bool { return l.Each && len(eachPeople(l)) >= 2 }

// eachFor: the list as one of its people sees it: their own ticks.
func eachFor(l List, me *Member) List {
	if !eachList(l) || me == nil || !slices.Contains(l.Who, me.ID) {
		return l
	}
	items := make([]ListItem, len(l.Items))
	for i, it := range l.Items {
		if it.Who == "" {
			it.Done = it.Done || slices.Contains(it.DoneBy, me.ID)
		}
		items[i] = it
	}
	settleWaits(items) // what I've done is what mine wait for
	l.Items = items
	return l
}

// eachPerson: whose tick this is, on a list each person does (each false: an ordinary tick).
// Someone it's for ticks their own; a grown-up or a display may tick for one of them (for), or,
// without for, for everyone at once. msg: why it isn't allowed.
func eachPerson(me *Member, l List, it ListItem, forWho string) (person string, each bool, msg string) {
	if !eachList(l) || it.Who != "" {
		return "", false, ""
	}
	switch {
	case forWho != "" && forWho != me.ID:
		if !me.may("todos/complete_others") || !slices.Contains(l.Who, forWho) {
			return "", false, "you tick it for yourself (a grown-up can for anyone it's for)"
		}
		return forWho, true, ""
	case slices.Contains(l.Who, me.ID):
		return me.ID, true, ""
	}
	return "", false, "" // for everyone at once
}

// eachPoints: an item's points for one person's tick on a list each person does: paid when they
// tick it and hadn't, taken back when they take the tick back.
func eachPoints(it ListItem, person string, done bool) pointsChange {
	if it.Points <= 0 {
		return pointsChange{}
	}
	had := slices.Contains(it.DoneBy, person) || it.Done
	switch {
	case done && !had:
		return pointsChange{To: person, Points: it.Points}
	case !done && slices.Contains(it.DoneBy, person):
		return pointsChange{From: person, Points: it.Points}
	}
	return pointsChange{}
}

// PUT /api/lists/{id}/each {each}: whether each person the list is for does it (a grown-up, or
// whoever may change the list).
func (s *Server) handleListEach(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.listsSetup(w, me) {
		return
	}
	l, ok := s.visibleList(w, r, me)
	if !ok || !sharedMayChange(w, l) {
		return
	}
	if !me.may("todos/edit_shared") {
		writeError(w, http.StatusForbidden, "ask a grown-up")
		return
	}
	var body struct {
		Each bool `json:"each"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	v := "false"
	if body.Each {
		v = "true"
	}
	s.lists.mu.Lock()
	n, _, err := s.lists.find(l.ID)
	if err == nil {
		err = noteWriteFront(n, [][2]string{{"each", v}})
	}
	s.lists.mu.Unlock()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save")
		return
	}
	got, _ := s.lists.get(l.ID, s.store.Members())
	s.writeList(w, me, got)
}
