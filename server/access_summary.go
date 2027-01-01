package main

import (
	"net/http"
	"strings"
)

// accessSummary says in plain words what someone can see and do, from their role, their
// switches (children) and the family's privacy rules, so a parent (or the person) can check it
// at a glance. Each line is one sentence. Only modules the family has switched on are mentioned.
func (s *Server) accessSummary(m *Member) []string {
	name := m.Name
	if strings.TrimSpace(name) == "" {
		name = "They"
	}
	on := s.store.Modules().Enabled
	var out []string
	switch m.access() {
	case AccessDisplay:
		return []string{
			name + " is a family display (a TV or wall tablet), not a person: it shares no location and earns no points.",
			"It shows only the family's things: lists, chores and routines for everyone or for the display, never one person's.",
			"It can tick those off for whoever did them; it can't post, add, change or delete.",
		}
	case AccessDependent:
		return []string{
			name + " doesn't use the app (a baby, say). Events and reminders can be about them, and grown-ups can keep their profile.",
			"Because their age isn't known, they're never treated as a child: Admin Mode doesn't reach anything of theirs the way it reaches a child's.",
		}
	case AccessAdmin:
		out = append(out, name+" is a grown-up and an admin: the whole app, the console's admin pages, and admin authority, used only in Admin Mode.",
			"In Admin Mode they can see and manage children's own lists and reminders, and delete what others added to the family's and children's things.")
	case AccessParent:
		out = append(out, name+" is a grown-up: the whole app and the console's family tools, but not the admin pages or Admin Mode.")
	case AccessGrandparent:
		out = append(out, name+" is a grandparent: the whole app for themselves (chat, the map, nudges), without the admin pages or the children's chats.")
	case AccessFriend:
		out = append(out, name+" is a friend of the family: the map, the calendar and the chats they're added to, with the people in the groups they're in. They aren't in the family chat, and \"everyone\" doesn't include them.")
	case AccessOlderChild:
		if presetFor(m) == "teen" {
			out = append(out, name+" is an older child with the teen defaults: their own sign-in and password; they add to and change the calendar and keep a budget of their own, with the switches a parent set.")
		} else {
			out = append(out, name+" is an older child: their own sign-in and password, with the switches a parent set.")
		}
	case AccessYoungerChild:
		out = append(out, name+" is a younger child: signed in on their own device with a code from a parent, with the switches below.")
	}
	out = append(out, presetLines(m)...)
	if isAdult(m) || m.role() == RoleGrandparent {
		out = append(out, "Their own To-Do list and place reminders are theirs: nobody else sees them, admins included and in Admin Mode too, unless they share a list with someone (to look at, or to look and change).")
		if on["ledger"] {
			out = append(out, "Budget: the family's bills (for grown-ups), and a budget of their own that only they see.")
		}
		if m.may("chores/adjust_points") {
			out = append(out, "They can put points on chores, list items and lists, and take points off for habits to work on.")
		}
		return out
	}
	if m.role() == RoleFriend {
		return out // their preset says it all
	}
	// Children: each module that's on, in plain words.
	for _, km := range kidModules {
		if !on[km.ID] {
			continue
		}
		lvl := m.level(km.ID)
		n := km.Name
		if rest, ok := strings.CutPrefix(n, "Tasks: "); ok { // "Tasks: chores" reads as Chores here
			n = strings.ToUpper(rest[:1]) + rest[1:]
		}
		switch {
		case lvl == LevelOff:
			out = append(out, "Doesn't see "+n+".")
		case (km.ID == "chores" || km.ID == "routines") && !m.may(km.ID+"/view_all"):
			out = append(out, "Sees "+n+" given to them and ticks only those.")
		case lvl == LevelView:
			out = append(out, "Sees "+n+" but can't change it.")
		case lvl == LevelAdd:
			out = append(out, "Can add their own things in "+n+", not change or delete other people's.")
		default:
			out = append(out, "Uses "+n+" fully.")
		}
	}
	v := m.kidSettings()
	var yes, no []string
	for _, f := range kidFeatures {
		if f.Module != "" && !on[f.Module] {
			continue
		}
		if v.Features[f.ID] {
			yes = append(yes, lowerFirst(f.Name))
		} else {
			no = append(no, lowerFirst(f.Name))
		}
	}
	if len(yes) > 0 {
		out = append(out, "Can: "+strings.Join(yes, "; ")+".")
	}
	if len(no) > 0 {
		out = append(out, "Can't: "+strings.Join(no, "; ")+".")
	}
	if on["ledger"] {
		out = append(out, "The family's bills are for grown-ups; a child sees only a budget of their own.")
	}
	out = append(out, "Their own lists, reminders and everything in their account can be seen and managed by an admin in Admin Mode; other grown-ups see only what's shared with them or the family.")
	return out
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	if len(r) > 1 && r[1] >= 'A' && r[1] <= 'Z' || strings.HasPrefix(s, "Steward") { // an abbreviation or a name: keep it
		return s
	}
	return strings.ToLower(string(r[:1])) + string(r[1:])
}

// GET /api/me/access: what I can see and do, in plain words.
func (s *Server) handleMyAccess(w http.ResponseWriter, r *http.Request, me *Member) {
	writeJSON(w, http.StatusOK, map[string]any{"summary": s.accessSummary(me)})
}
