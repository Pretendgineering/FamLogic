package main

// Personal events: on someone's own calendar, not the family's. A family event is the family's,
// as always. A personal event is seen by:
//   - the one who made it,
//   - whoever is tagged in it (tagging someone shares it with them, like any share),
//   - an admin, unless it's another standard (not admin) account's: admins don't see children's
//     or other grown-ups' personal events, unless they're tagged in them.
//
// Nobody else is told it exists: it's not listed, not found by id (404), not on the TV, not in
// Steward's or an agent's answers, not in the Calendar notes Steward reads, and not over CalDAV,
// where each person has their own calendar for it beside the family's. No "busy" markers: this
// isn't an office suite.

// personalBy: whose a personal event is (shown with it), or "" for a family event.
func personalBy(ev CalEvent) string {
	if ev.Personal {
		return ev.By
	}
	return ""
}

// eventSees: whether me may see an event (made by by, tagged who, personal or not).
func (s *Server) eventSees(me *Member, by string, who []string, personal bool) bool {
	if !personal || me == nil {
		return !personal
	}
	if me.ID == by || containsStr(who, me.ID) {
		return true
	}
	if me.ID != "admin" && me.access() != AccessAdmin {
		return false
	}
	// An admin: not another standard account's (one who's left counts as nobody's: admins tidy up).
	o, ok := s.store.MemberByID(by)
	return !ok || o.access() == AccessAdmin
}

func (s *Server) seesEvent(me *Member, ev CalEvent) bool {
	return s.eventSees(me, ev.By, ev.Who, ev.Personal)
}

// mayKeepPersonal: whether me may make an event personal (theirs), or change whether it is: the
// one who made it, a person (not the console's owner login, a display or the family's agent).
func mayKeepPersonal(me *Member, by string) bool {
	return me != nil && !me.Display && me.ID != "admin" && !isAgentID(me.ID) && (by == "" || by == me.ID)
}

func isAgentID(id string) bool { return len(id) > 6 && id[:6] == "agent:" }
