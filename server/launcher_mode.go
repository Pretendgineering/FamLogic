package main

import (
	"net/http"
	"slices"
)

// What a display is (FamLogic Launcher, phase 3): a TV, a shared display (a kitchen or hallway
// screen) or a kids' tablet. A kids' tablet is for one child (Single child) or several (Shared
// tablet). Only grown-ups who may control displays set this, from the web or their phone.
//
// A kids' tablet sees what any display sees (the family's shared things) and also its
// children's own chores, routines, lists and events: never a grown-up's, never another
// child's, and never anything someone kept personal.

const (
	ModeTV      = "tv"
	ModeDisplay = "display"
	ModeKids    = "kids"
)

func validLauncherMode(m string) bool { return m == ModeTV || m == ModeDisplay || m == ModeKids }

// tabletKids: the children a kids' tablet is for, as they are now (someone who has since
// become a grown-up, left, or become a display no longer counts).
func tabletKids(display *Member, members []Member) []string {
	if display == nil || !display.Display || display.LauncherApps == nil || display.LauncherApps.Mode != ModeKids {
		return nil
	}
	out := []string{}
	for _, id := range display.LauncherApps.ForChildren {
		i := slices.IndexFunc(members, func(m Member) bool { return m.ID == id })
		if i >= 0 && isTabletChild(&members[i]) {
			out = append(out, id)
		}
	}
	return out
}

func isTabletChild(m *Member) bool { return m != nil && !m.Display && m.role() == RoleChild }

// forTabletKids: whether everyone something is for is one of this kids' tablet's children.
func forTabletKids(display *Member, who []string, members []Member) bool {
	if len(who) == 0 {
		return false
	}
	kids := tabletKids(display, members)
	if len(kids) == 0 {
		return false
	}
	for _, id := range who {
		if !slices.Contains(kids, id) {
			return false
		}
	}
	return true
}

type launcherModeBody struct {
	Mode        string   `json:"mode"`
	ForChildren []string `json:"forChildren"`
}

// PUT /api/launcher/{id}/mode {mode, forChildren}: what a display is, and whose (grown-ups).
func (s *Server) handleLauncherMode(w http.ResponseWriter, r *http.Request, me *Member) {
	if me.Display || !mayControlDisplays(me) {
		writeError(w, http.StatusForbidden, "only grown-ups set what a display is")
		return
	}
	var b launcherModeBody
	if !readJSON(w, r, &b) {
		return
	}
	if !validLauncherMode(b.Mode) {
		writeError(w, http.StatusBadRequest, "a display is a tv, a display or a kids' tablet")
		return
	}
	kids := []string{}
	if b.Mode == ModeKids {
		members := s.store.Members()
		for _, id := range b.ForChildren {
			i := slices.IndexFunc(members, func(m Member) bool { return m.ID == id })
			if i < 0 || !isTabletChild(&members[i]) {
				writeError(w, http.StatusBadRequest, "a kids' tablet is only for children in the family")
				return
			}
			if !slices.Contains(kids, id) {
				kids = append(kids, id)
			}
		}
		if len(kids) == 0 {
			writeError(w, http.StatusBadRequest, "choose which child (or children) the tablet is for")
			return
		}
	}
	m, ok := s.store.updateLauncher(r.PathValue("id"), func(la *LauncherApps) {
		la.Mode = b.Mode
		la.ForChildren = kids
		if b.Mode == ModeDisplay || b.Mode == ModeTV {
			la.ForChildren = nil
		}
	})
	if !ok {
		writeError(w, http.StatusNotFound, "no such display")
		return
	}
	writeJSON(w, http.StatusOK, launcherView(m))
}
