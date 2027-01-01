package main

import (
	"context"
	"net/http"
	"strings"
)

// Family admin from a phone: the people pages (invites, roles, a person's details, signing
// them out) used to need the web console. A family admin's phone may use them too, but only
// in Admin Mode, so the same account acts as an ordinary grown-up until they switch it on.
// Displays, AI agents' keys and everyone else are refused here, whatever the app shows.

type phoneSessionKey struct{}

// phoneAdmin wraps a console admin handler. Without a Bearer token it is the console's own
// check (s.admin); with one, the phone's person must be a family admin who is a parent, and
// the request must be in Admin Mode.
func (s *Server) phoneAdmin(h http.HandlerFunc) http.HandlerFunc {
	console := s.admin(h)
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok {
			console(w, r)
			return
		}
		token = strings.TrimSpace(token)
		if strings.HasPrefix(token, keyPrefix) {
			writeError(w, http.StatusForbidden, "this needs an admin on their own phone or the web console")
			return
		}
		me, devID, _ := s.store.lookupDevice(token)
		if me == nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{
				"error": "unknown device; it may have been removed", "reason": "removed"})
			return
		}
		s.store.Touch(me.ID, devID)
		sess := Session{Member: me, Owner: s.store.OwnerMember() == me.ID}
		if me.Display || !sess.Admin() {
			writeError(w, http.StatusForbidden, "this needs an admin")
			return
		}
		if !adminModeAsked(r) {
			writeError(w, http.StatusForbidden, "switch on Admin Mode to manage people")
			return
		}
		if !s.inAdminMode(w, r, me) {
			writeError(w, http.StatusForbidden, "Admin Mode has ended. Switch it on again with your password.")
			return
		}
		if s.moduleOff(w, r) {
			return
		}
		h(w, r.WithContext(context.WithValue(r.Context(), phoneSessionKey{}, sess)))
	}
}
