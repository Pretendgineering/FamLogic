package main

import (
	"errors"
	"slices"
	"strconv"
	"strings"
)

// Who may delete what people add (calendar events, lists and to-dos, their items, place
// reminders): the person who added it, and admins. Being in it, having it assigned to you,
// or being able to see it isn't enough. This is only about deleting: ticking things off and
// changing them follow each module's own rules, as before.
//
// Things added before FamLogic noted who adds them (0.79), or written by hand in the notes,
// have no creator. Nobody's ownership is guessed: only an admin can delete those (an admin
// can also delete anything else).

var errCantDelete = errors.New("only the person who added this, or an admin, can delete it")

// isFamilyAdmin: a person with the Admin access, or the main admin's console.
func isFamilyAdmin(m *Member) bool { return m != nil && (m.Admin || m.ID == "admin") }

// mayDelete says whether me may delete something added by `by` ("" = nobody knows who).
func mayDelete(me *Member, by string) bool {
	return isFamilyAdmin(me) || (me != nil && by != "" && by == me.ID)
}

// cantDeleteWhy is the error to show, naming who added it when that's known.
func cantDeleteWhy(by, name string) string {
	switch {
	case by == "":
		return "this was added before FamLogic noted who adds things, so only an admin can delete it"
	case name != "":
		return "only " + name + " (who added this) or an admin can delete it"
	}
	return errCantDelete.Error()
}

// nameOf is a family member's name ("" if they're not in the family).
func (s *Server) nameOf(id string) string {
	if id == "" {
		return ""
	}
	if m, ok := s.store.MemberByID(id); ok {
		return m.Name
	}
	return ""
}

// takesShowingsOut says whether a calendar app's change to a repeating event deletes some of
// its showings: a showing skipped that wasn't, a repeat that now ends sooner, or one that no
// longer repeats.
func takesShowingsOut(old CalEvent, skip []string, rrule string) bool {
	for _, k := range skip {
		if !slices.Contains(old.Skip, k) {
			return true
		}
	}
	if old.RRule == "" {
		return false
	}
	if rrule == "" {
		return true
	}
	oldUntil, oldCount := rruleEnd(old.RRule)
	until, count := rruleEnd(rrule)
	switch {
	case until != "" && (oldUntil == "" && oldCount == 0 || oldUntil != "" && until < oldUntil):
		return true
	case count > 0 && (oldUntil == "" && oldCount == 0 || oldCount > 0 && count < oldCount):
		return true
	}
	return false
}

// rruleEnd is a repeat rule's UNTIL (as comparable text) and COUNT.
func rruleEnd(rr string) (until string, count int) {
	for _, p := range strings.Split(rr, ";") {
		k, v, _ := strings.Cut(p, "=")
		switch strings.ToUpper(k) {
		case "UNTIL":
			until = v
			if len(until) == 8 { // a date: the end of that day
				until += "T235959Z"
			}
		case "COUNT":
			count, _ = strconv.Atoi(v)
		}
	}
	return
}
