package main

import (
	"errors"
	"net/http"
	"slices"
)

// What a display is (FamLogic Launcher, phase 3): a TV, a shared display (a kitchen or hallway
// screen) or a kids' tablet. A kids' tablet is for one child (Single child) or several (Shared
// tablet). Only parents (and the console's admin) set this, from the web or their phone.
//
// A kids' tablet sees what any display sees (the family's shared things) and also its
// children's own chores, routines, lists and events: never a grown-up's, never another
// child's, and never anything someone kept personal.

const (
	ModeTV      = "tv"
	ModeDisplay = "display"
	ModeKids    = "kids"
)

// mayManageLaunchers: who sets what a display is, its apps, and resets it: parents and the
// console's admin. Not grandparents, children or the display itself.
func mayManageLaunchers(me *Member) bool {
	return me != nil && !me.Display && (me.ID == "admin" || me.role() == RoleParent)
}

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
	if !mayManageLaunchers(me) {
		writeError(w, http.StatusForbidden, "only parents set what a display is")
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

// POST /api/launcher/{id}/reset (parents): sign the display out at once (it finds out on its
// next request and wipes itself) and give a code to pair it again as the same display, so its
// mode, children, apps and settings come back.
func (s *Server) handleLauncherReset(w http.ResponseWriter, r *http.Request, me *Member) {
	if !mayManageLaunchers(me) {
		writeError(w, http.StatusForbidden, "only parents reset a display")
		return
	}
	id := r.PathValue("id")
	if err := s.store.signOutDisplay(id); err != nil {
		writeError(w, http.StatusNotFound, "no such display")
		return
	}
	inv, err := s.store.CreateResetInvite(id, s.cfg.InviteTTL)
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "no such display")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not save")
		return
	}
	writeJSON(w, http.StatusOK, inviteResponse{*inv, s.inviteLink(r, inv.Code)})
}

// signOutDisplay: every device of a display signed out, the display itself kept.
func (s *Store) signOutDisplay(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.d.Members[id]
	if !ok || !m.Display {
		return ErrNotFound
	}
	m.signOutAllLocked()
	return s.saveLocked()
}
