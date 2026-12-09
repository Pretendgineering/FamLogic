package main

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// Who may delete what people add (calendar events, lists and to-dos, their items, place
// reminders, bills): the person who added it, and an admin in Admin Mode, within what Admin
// Mode reaches (below). Being in it, having it assigned to you, or being able to see it isn't
// enough. This is only about deleting: ticking things off and changing them follow each
// module's own rules, as before.
//
// Things added before FamLogic noted who adds them (0.79), or written by hand in the notes,
// have no creator. Nobody's ownership is guessed: only an admin in Admin Mode can delete
// those.
//
// Admin Mode: an admin's admin authority is used only when they ask for it, so with it off
// they're like any grown-up. Clients ask with the X-Admin-Mode: 1 header (or ?adminMode=1),
// which device() reads into this request's copy of the member, so the app, the console and
// Steward (which acts through the same handlers) all go by it. The main admin's console login
// isn't a person and always acts as admin.
//
// What Admin Mode reaches (adminReaches): children's accounts (older children and teens too)
// and what's shared or the family's. Another grown-up's own things (their own To-Do list, their
// own place reminders) stay theirs: being an admin, in Admin Mode or not, doesn't open them.

var errCantDelete = errors.New("only the person who added this, or an admin in Admin Mode, can delete it")

// isFamilyAdmin: a person with the Admin access, or the main admin's console. Whether they
// may use Admin Mode; actingAdmin is whether they're using it now.
func isFamilyAdmin(m *Member) bool { return m != nil && (m.Admin || m.ID == "admin") }

// actingAdmin: an admin using their admin authority on this request: in Admin Mode, or the
// main admin's console (or an admin without a To-Do list of their own: not a person, so
// there's no "own view" to keep them to).
func actingAdmin(m *Member) bool {
	return isFamilyAdmin(m) && (m.ID == "admin" || m.adminMode || !hasOwnList(m))
}

// withAdminMode is the member for this request, marked as in Admin Mode if an admin asked.
// Asked for by someone else, it's not granted (To-Do refuses it out loud; see adminModeFor).
func withAdminMode(r *http.Request, m *Member) *Member {
	if m == nil || !adminModeAsked(r) || !isFamilyAdmin(m) {
		return m
	}
	cp := *m
	cp.adminMode = true
	return &cp
}

// adminReaches: whether admin authority reaches someone's own things: a child's account (a
// younger or older child, whatever their access level), or the admin's own. Not another
// grown-up's (a parent, a grandparent, another admin), and not someone who doesn't use the app
// (who may be a grown-up: nobody's age is guessed).
func adminReaches(me, owner *Member) bool {
	if me == nil || owner == nil {
		return false
	}
	return owner.ID == me.ID || (owner.role() == RoleChild && !owner.Display)
}

// adminReachesPrivate is adminReaches for someone's private things (their own lists, calendar,
// trackers and reminders): a younger or older child's, but not a teen's, whose own things stay
// theirs like a grown-up's (Taylor's rule). Never another grown-up's.
func adminReachesPrivate(me, owner *Member) bool {
	return adminReaches(me, owner) && (owner.ID == me.ID || owner.Kid == nil || owner.Kid.Preset != "teen")
}

// mayDelete says whether me may delete something shared or the family's, added by `by`
// ("" = nobody knows who).
func mayDelete(me *Member, by string) bool { return mayDeleteOwn(me, by, nil) }

// mayDeleteOwn is mayDelete for something that is one person's own (whose; nil = shared):
// an admin's authority over it goes only as far as adminReaches.
func mayDeleteOwn(me *Member, by string, whose *Member) bool {
	if me != nil && by != "" && by == me.ID {
		return true
	}
	return actingAdmin(me) && (whose == nil || adminReachesPrivate(me, whose))
}

// cantDeleteWhy is the error to show, naming who added it when that's known.
func cantDeleteWhy(by, name string) string {
	switch {
	case by == "":
		return "this was added before FamLogic noted who adds things, so only an admin in Admin Mode can delete it"
	case name != "":
		return "only " + name + " (who added this) or an admin in Admin Mode can delete it"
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
