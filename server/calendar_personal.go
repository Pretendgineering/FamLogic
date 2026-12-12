package main

// Who sees an event. Tagging people says whose calendar it's on:
//   - A family event (nobody tagged, or everyone) is everyone's, and on the TV.
//   - An event tagged with some people is theirs: whoever added it and the people tagged see it;
//     nobody else does, and it's not on the TV.
//   - A personal event (on someone's own calendar) is the same, even with nobody tagged: whoever
//     made it and the people tagged.
// An admin is a person like anyone else, with Admin Mode for what needs it: in Admin Mode they
// see children's events too (one a child added or is tagged in), never another grown-up's. And
// once its maker has left, admins see a personal event nobody's tagged in, to tidy it up.
// Pets and others without the app (dependents) never narrow who sees an event.
//
// Nobody else is told it exists: it's not listed, not found by id (404), not on the TV, not in
// Steward's or an agent's answers, not in the Calendar notes Steward reads, not in the evening
// wrap-up and not over CalDAV, where each person has their own calendar for personal events
// beside the family's. No "busy" markers: this isn't an office suite.

// personalBy: whose a personal event is (shown with it), or "" for a family event.
func personalBy(ev CalEvent) string {
	if ev.Personal {
		return ev.By
	}
	return ""
}

// eventPeople: the family's people with the app (who tags can narrow an event to), by id.
func eventPeople(members []Member) map[string]*Member {
	out := map[string]*Member{}
	for i := range members {
		if m := &members[i]; m.role() != RoleDependent && !m.Display {
			out[m.ID] = m
		}
	}
	return out
}

// lostTag stands in a who list for tags that no longer match anyone (CalEvent.Lost): someone
// who left, or a name changed by hand in the notes. It's never a member id.
const lostTag = "?lost"

// withLost: who, plus lostTag when some of its tags no longer match anyone.
func withLost(who []string, lost bool) []string {
	if !lost {
		return who
	}
	return append(append([]string{}, who...), lostTag)
}

// familyWide: an event everyone sees (and the TV shows): not personal, and tagged with nobody
// who has the app, or with all of them. A tag that no longer matches anyone still counts as
// someone: it was for somebody, so it fails safe rather than showing to the whole family.
func familyWide(people map[string]*Member, who []string, personal bool) bool {
	if personal {
		return false
	}
	n := 0
	for id := range people {
		if containsStr(who, id) {
			n++
		}
	}
	return n == len(people) || (n == 0 && !containsStr(who, lostTag))
}

// eventSees: whether me may see an event (added by by, tagged who, personal or not).
func (s *Server) eventSees(me *Member, people map[string]*Member, by string, who []string, personal bool) bool {
	if familyWide(people, who, personal) {
		return true
	}
	if me == nil {
		return false
	}
	if me.ID == by || containsStr(who, me.ID) {
		return true
	}
	if me.Display && !personal && forTabletKids(me, who, s.store.Members()) {
		return true // a kids' tablet: its children's events (never ones kept personal)
	}
	if actingAdmin(me) {
		// Admin Mode reaches children's events.
		for _, id := range append([]string{by}, who...) {
			if m := people[id]; m != nil && adminReachesPrivate(me, m) && m.ID != me.ID {
				return true
			}
		}
	}
	// One nobody can see any more (its maker left, nobody's tagged, or only people who've left):
	// admins tidy it up.
	if isFamilyAdmin(me) && (personal || containsStr(who, lostTag)) && people[by] == nil {
		for _, id := range who {
			if people[id] != nil {
				return false
			}
		}
		return true
	}
	return false
}

func (s *Server) seesEvent(me *Member, ev CalEvent) bool {
	return s.eventSees(me, eventPeople(s.store.Members()), ev.By, withLost(ev.Who, len(ev.Lost) > 0), ev.Personal)
}

// mayKeepPersonal: whether me may make an event personal (theirs), or change whether it is: the
// one who made it, a person (not the console's owner login, a display or the family's agent).
func mayKeepPersonal(me *Member, by string) bool {
	return me != nil && !me.Display && me.ID != "admin" && !isAgentID(me.ID) && (by == "" || by == me.ID)
}

func isAgentID(id string) bool { return len(id) > 6 && id[:6] == "agent:" }
