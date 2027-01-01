package main

import (
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// The apps on a display's launcher (FamLogic Launcher, phase 2): the display says which apps
// are installed, and each has a place: on the home row, in the app drawer, or hidden. Places
// are kept here, so a grown-up can set them from the web console, and they survive a reinstall.
// A grown-up sets them (web, or their phone); on the display itself only with the parent PIN.
// The one exception: a display that has no place yet for an app may say where it already was
// (so what a TV had arranged before this carries over), never change an existing one.

const (
	PlaceHome   = "home"
	PlaceDrawer = "drawer"
	PlaceHidden = "hidden"
)

type LauncherApps struct {
	Installed []DisplayApp      `json:"installed,omitempty"`
	Places    map[string]string `json:"places,omitempty"`
	NewApps   string            `json:"newApps,omitempty"` // where an app with no place goes: drawer (default) or hidden
	// What the display is (launcher_mode.go): tv, display or kids; and, for a kids' tablet, whose.
	Mode        string   `json:"mode,omitempty"`
	ForChildren []string `json:"forChildren,omitempty"`
	// Screen time and bedtime (screen_time.go).
	Screen *ScreenTime `json:"screen,omitempty"`
	// The home row's order, as a grown-up arranged it on the web (up to maxHomeRow apps).
	Home []string `json:"home,omitempty"`
}

const maxHomeRow = 6

const maxLauncherApps = 300

func validAppPlace(p string) bool { return p == PlaceHome || p == PlaceDrawer || p == PlaceHidden }

// launcherView: what a display (or a grown-up looking at it) sees.
func launcherView(m *Member) map[string]any {
	la := m.LauncherApps
	if la == nil {
		la = &LauncherApps{}
	}
	installed := la.Installed
	if installed == nil {
		installed = []DisplayApp{}
	}
	places := map[string]string{}
	for k, v := range la.Places {
		places[k] = v
	}
	newApps := la.NewApps
	if newApps == "" {
		newApps = PlaceDrawer
		if la.Mode == ModeKids {
			newApps = PlaceHidden // a kids' tablet: apps installed later wait for a parent
		}
	}
	mode := la.Mode
	if mode == "" {
		mode = ModeDisplay
	}
	kids := la.ForChildren
	if kids == nil {
		kids = []string{}
	}
	return map[string]any{"id": m.ID, "name": m.Name, "installed": installed, "places": places, "newApps": newApps,
		"mode": mode, "modeSet": la.Mode != "", "forChildren": kids, "screen": screenView(la, time.Now()),
		"home": homeRow(la, places), "homeSet": len(la.Home) > 0}
}

// homeRow: the home row's apps in order: as arranged, then any other app placed on it.
func homeRow(la *LauncherApps, places map[string]string) []string {
	out := []string{}
	for _, pkg := range la.Home {
		if places[pkg] == PlaceHome && !slices.Contains(out, pkg) {
			out = append(out, pkg)
		}
	}
	rest := []string{}
	for pkg, p := range places {
		if p == PlaceHome && !slices.Contains(out, pkg) {
			rest = append(rest, pkg)
		}
	}
	slices.Sort(rest)
	return append(out, rest...)
}

func (s *Store) updateLauncher(id string, f func(la *LauncherApps)) (*Member, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.d.Members[id]
	if !ok || !m.Display {
		return nil, false
	}
	if m.LauncherApps == nil {
		m.LauncherApps = &LauncherApps{}
	}
	f(m.LauncherApps)
	_ = s.saveLocked()
	cp := *m
	return &cp, true
}

type launcherBody struct {
	Installed *[]DisplayApp     `json:"installed"`
	Places    map[string]string `json:"places"`
	Seed      map[string]string `json:"seed"` // the display's own places from before: only for apps with none
	NewApps   string            `json:"newApps"`
	PIN       string            `json:"pin"`
	// The home row in order (a grown-up): these apps go on it, in this order; others on it move to the drawer.
	Home *[]string `json:"home"`
	// What the display says it was set up as, kept only if nobody has set it yet (never kids:
	// a kids' tablet needs a parent to say whose it is).
	ModeSeed string `json:"modeSeed"`
}

func checkPlaces(places map[string]string) bool {
	if len(places) > maxLauncherApps {
		return false
	}
	for pkg, p := range places {
		if !pkgRe.MatchString(pkg) || !validAppPlace(p) {
			return false
		}
	}
	return true
}

func applyLauncher(la *LauncherApps, b launcherBody, mayChange bool) {
	if b.Installed != nil {
		out := []DisplayApp{}
		for _, a := range *b.Installed {
			a.Label = strings.TrimSpace(a.Label)
			if !pkgRe.MatchString(a.Pkg) || a.Label == "" || utf8.RuneCountInString(a.Label) > 60 ||
				slices.ContainsFunc(out, func(x DisplayApp) bool { return x.Pkg == a.Pkg }) {
				continue
			}
			out = append(out, DisplayApp{Pkg: a.Pkg, Label: a.Label})
			if len(out) == maxLauncherApps {
				break
			}
		}
		la.Installed = out
	}
	if la.Places == nil {
		la.Places = map[string]string{}
	}
	for pkg, p := range b.Seed {
		if _, has := la.Places[pkg]; !has && len(la.Places) < maxLauncherApps {
			la.Places[pkg] = p
		}
	}
	if la.Mode == "" && (b.ModeSeed == ModeTV || b.ModeSeed == ModeDisplay) {
		la.Mode = b.ModeSeed
	}
	if !mayChange {
		return
	}
	hiddenFirst := la.NewApps == PlaceHidden || (la.NewApps == "" && la.Mode == ModeKids)
	for pkg, p := range b.Places {
		if p == PlaceDrawer && !hiddenFirst {
			delete(la.Places, pkg) // the usual place: nothing to keep
		} else if len(la.Places) < maxLauncherApps || la.Places[pkg] != "" {
			la.Places[pkg] = p
		}
	}
	if b.NewApps == PlaceDrawer || b.NewApps == PlaceHidden {
		la.NewApps = b.NewApps
	}
	if b.Home != nil {
		for pkg, p := range la.Places {
			if p == PlaceHome && !slices.Contains(*b.Home, pkg) {
				if hiddenFirst {
					la.Places[pkg] = PlaceDrawer
				} else {
					delete(la.Places, pkg)
				}
			}
		}
		for _, pkg := range *b.Home {
			la.Places[pkg] = PlaceHome
		}
		la.Home = slices.Clone(*b.Home)
	} else {
		// An app put somewhere else leaves the row; one put on it joins the end.
		la.Home = slices.DeleteFunc(la.Home, func(pkg string) bool { return la.Places[pkg] != PlaceHome })
		for pkg, p := range b.Places {
			if p == PlaceHome && !slices.Contains(la.Home, pkg) && len(la.Home) > 0 {
				la.Home = append(la.Home, pkg)
			}
		}
	}
}

// checkHomeRow: package names, no repeats, at most maxHomeRow.
func checkHomeRow(home *[]string) bool {
	if home == nil {
		return true
	}
	if len(*home) > maxHomeRow {
		return false
	}
	seen := map[string]bool{}
	for _, pkg := range *home {
		if !pkgRe.MatchString(pkg) || seen[pkg] {
			return false
		}
		seen[pkg] = true
	}
	return true
}

// GET /api/launcher/apps (the display), or /api/launcher/{id}/apps (a grown-up).
// PUT the same: {installed?, places?, seed?, newApps?, pin?}.
func (s *Server) handleLauncherApps(w http.ResponseWriter, r *http.Request, me *Member) {
	id := r.PathValue("id")
	grownUp := me.may("display/manage")
	switch {
	case id == "" && !me.Display:
		writeError(w, http.StatusForbidden, "only a display has launcher apps")
		return
	case id != "" && !grownUp:
		writeError(w, http.StatusForbidden, "only parents set a display's apps")
		return
	case id == "":
		id = me.ID
	}
	if r.Method == http.MethodGet {
		m, ok := s.store.MemberByID(id)
		if !ok || !m.Display {
			writeError(w, http.StatusNotFound, "no such display")
			return
		}
		writeJSON(w, http.StatusOK, launcherView(m))
		return
	}
	var b launcherBody
	if !readJSON(w, r, &b) {
		return
	}
	if !checkPlaces(b.Places) || !checkPlaces(b.Seed) || (b.NewApps != "" && b.NewApps != PlaceDrawer && b.NewApps != PlaceHidden) {
		writeError(w, http.StatusBadRequest, "each app is home, drawer or hidden")
		return
	}
	if !checkHomeRow(b.Home) {
		writeError(w, http.StatusBadRequest, "the home row holds up to 6 different apps")
		return
	}
	if b.Home != nil && !grownUp {
		writeError(w, http.StatusForbidden, "only parents arrange a display's home row")
		return
	}
	if b.Installed != nil && me.ID != id {
		writeError(w, http.StatusBadRequest, "only the display says what's installed on it")
		return
	}
	mayChange := grownUp
	if !mayChange && (len(b.Places) > 0 || b.NewApps != "") {
		// On the display itself: the parent PIN, checked here, not only on the screen.
		if st, msg := s.checkParentPIN(me, b.PIN); st != 0 {
			writeError(w, st, msg)
			return
		}
		mayChange = true
	}
	m, ok := s.store.updateLauncher(id, func(la *LauncherApps) { applyLauncher(la, b, mayChange) })
	if !ok {
		writeError(w, http.StatusNotFound, "no such display")
		return
	}
	writeJSON(w, http.StatusOK, launcherView(m))
}

// GET /api/launcher: every display's apps, for the console (grown-ups).
func (s *Server) handleLauncherList(w http.ResponseWriter, r *http.Request, me *Member) {
	if !me.may("display/manage") {
		writeError(w, http.StatusForbidden, "only parents set a display's apps")
		return
	}
	out := []map[string]any{}
	for _, m := range s.store.Members() {
		if m.Display {
			out = append(out, launcherView(&m))
		}
	}
	slices.SortFunc(out, func(a, b map[string]any) int { return strings.Compare(a["name"].(string), b["name"].(string)) })
	writeJSON(w, http.StatusOK, map[string]any{"displays": out})
}
