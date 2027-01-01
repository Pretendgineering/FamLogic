package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Admin Mode is entered with a password and ends by itself. What it allows is in deletes.go
// (actingAdmin, adminReaches) and phoneadmin.go; this file is only about being in it.
//
// An admin gives their password (POST /api/me/admin-mode), and the sign-in they gave it on, one
// phone or one browser, may act in Admin Mode for adminModeTime. A request is in Admin Mode only
// if it asks (the X-Admin-Mode: 1 header, or ?adminMode=1) and its sign-in may. The time isn't
// stretched by use: apps refresh by themselves, so it would never run out. It's kept in memory,
// so a restart ends it too.

const adminModeTime = 30 * time.Minute

// adminModeEnded is a response header: this request asked for Admin Mode, and it has ended. The
// app and the console then show it as off.
const adminModeEnded = "X-Admin-Mode"

type adminModes struct {
	mu sync.Mutex
	on map[string]adminGrant // by sign-in (signInKey)
}

type adminGrant struct {
	member string
	until  time.Time
}

// signInKey names the phone or browser a request comes from, without keeping its secret ("" for
// neither). AI agents' keys aren't sign-ins.
func signInKey(r *http.Request) string {
	if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		if token = strings.TrimSpace(token); token == "" || strings.HasPrefix(token, keyPrefix) {
			return ""
		}
		return "phone:" + hashToken(token)
	}
	if c, err := r.Cookie(adminCookie); err == nil && c.Value != "" {
		return "web:" + hashToken(c.Value)
	}
	return ""
}

func (a *adminModes) start(key, member string, until time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.on == nil {
		a.on = map[string]adminGrant{}
	}
	now := time.Now()
	for k, g := range a.on {
		if now.After(g.until) {
			delete(a.on, k)
		}
	}
	a.on[key] = adminGrant{member, until}
}

func (a *adminModes) end(key string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.on, key)
}

// endFor ends it everywhere for someone, when their password changes.
func (a *adminModes) endFor(member string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for k, g := range a.on {
		if g.member == member {
			delete(a.on, k)
		}
	}
}

func (a *adminModes) has(key, member string) bool {
	if key == "" {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	g, ok := a.on[key]
	return ok && g.member == member && time.Now().Before(g.until)
}

// inAdminMode: this request asked for Admin Mode, and its sign-in may act in it. If it asked and
// may not any more, the reply says so.
func (s *Server) inAdminMode(w http.ResponseWriter, r *http.Request, m *Member) bool {
	if m == nil || !adminModeAsked(r) || !isFamilyAdmin(m) {
		return false
	}
	if !s.adminModes.has(signInKey(r), m.ID) {
		w.Header().Set(adminModeEnded, "ended")
		return false
	}
	return true
}

// withAdminMode is the member for this request, marked as in Admin Mode if they are. Asked for by
// someone who isn't an admin, it's not granted (To-Do refuses it out loud; see adminModeFor).
func (s *Server) withAdminMode(w http.ResponseWriter, r *http.Request, m *Member) *Member {
	if !s.inAdminMode(w, r, m) {
		return m
	}
	cp := *m
	cp.adminMode = true
	return &cp
}

// POST /api/me/admin-mode {password}: into Admin Mode, on this phone or in this browser. Gives
// the seconds it lasts. DELETE: out of it.
func (s *Server) handleAdminMode(w http.ResponseWriter, r *http.Request, me *Member) {
	key := signInKey(r)
	if r.Method == http.MethodDelete {
		s.adminModes.end(key)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if me.Display || key == "" || !(Session{Member: me}).Admin() {
		writeError(w, http.StatusForbidden, "Admin Mode is only for admins")
		return
	}
	// A browser logged in with the server's admin password may use that one here too.
	web := strings.HasPrefix(key, "web:") && s.session(r).AdminPassword
	if me.PasswordHash == "" && !web {
		writeError(w, http.StatusBadRequest, "Set a password for your account first (Settings, You), then switch on Admin Mode")
		return
	}
	who := me.Username
	if who == "" {
		who = "admin mode:" + me.ID
	}
	if d := s.limiter.Locked(who); d > 0 {
		writeError(w, http.StatusTooManyRequests, "Too many wrong passwords. Try again in "+minutesText(d)+".")
		return
	}
	ok := me.PasswordHash != "" && VerifyPassword(req.Password, me.PasswordHash)
	if !ok && web {
		a, b := sha256.Sum256([]byte(req.Password)), sha256.Sum256([]byte(s.cfg.AdminPassword))
		ok = subtle.ConstantTimeCompare(a[:], b[:]) == 1
	}
	if !ok {
		s.wrongPassword(who)
		writeError(w, http.StatusForbidden, "That password is wrong")
		return
	}
	s.limiter.Succeed(who)
	s.adminModes.start(key, me.ID, time.Now().Add(adminModeTime))
	writeJSON(w, http.StatusOK, map[string]any{"seconds": int(adminModeTime.Seconds())})
}
