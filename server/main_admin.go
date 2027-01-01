package main

import (
	"errors"
	"net/http"
)

// Main admins decide who is an admin. There can be several, each with their own sign-in, so
// getting back in doesn't hang on one shared password: one main admin makes another a new
// sign-in link. The one in data.OwnerMember is also who the server's admin password signs in as
// (owner.go), and always a main admin; the others have Member.MainAdmin.
//
// Being a main admin isn't a way to read anyone's private things: what they see is an admin's.

var (
	errMainNeedsAdmin    = errors.New("make them an admin first")
	errMainNeedsPassword = errors.New("they need a username and password of their own first")
	errMainIsOwner       = errors.New("the server's admin password signs in as them, so they stay a main admin")
)

func (s *Store) mainAdminLocked(m *Member) bool {
	return m != nil && (m.ID == s.d.OwnerMember || m.MainAdmin && m.Admin)
}

func (s *Store) IsMainAdmin(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.mainAdminLocked(s.d.Members[id])
}

func (s *Store) SetMainAdmin(id string, on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.d.Members[id]
	switch {
	case m == nil:
		return ErrNotFound
	case !on && id == s.d.OwnerMember:
		return errMainIsOwner
	case on && !m.Admin:
		return errMainNeedsAdmin
	case on && m.PasswordHash == "":
		return errMainNeedsPassword
	}
	m.MainAdmin = on
	return s.saveLocked()
}

// mayManageSignIn: whether an admin may remove someone, sign them out or make them a new sign-in
// link. For another admin that takes a main admin: the link signs in as them, so it would make
// whoever has it that admin. ("" is an invite for someone new.)
func (s *Server) mayManageSignIn(sess Session, id string) bool {
	if id == "" || sess.Owner || (sess.Member != nil && sess.Member.ID == id) {
		return true
	}
	m, ok := s.store.MemberByID(id)
	return !ok || !m.Admin && !s.store.IsMainAdmin(id)
}

// PUT /api/admin/members/{id}/main {on}: make an admin a main admin, or not. Main admins only.
func (s *Server) handleSetMainAdmin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		On bool `json:"on"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	sess, id := s.session(r), r.PathValue("id")
	if !sess.Owner {
		writeError(w, http.StatusForbidden, "Only a main admin can choose who is a main admin.")
		return
	}
	if !body.On && sess.Member != nil && sess.Member.ID == id {
		writeError(w, http.StatusBadRequest, "You can't take this from yourself. Ask another main admin.")
		return
	}
	switch err := s.store.SetMainAdmin(id, body.On); {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "no such member")
	case errors.Is(err, errMainNeedsAdmin), errors.Is(err, errMainNeedsPassword), errors.Is(err, errMainIsOwner):
		writeError(w, http.StatusBadRequest, capitalize(err.Error()))
	default:
		writeError(w, http.StatusInternalServerError, "could not save")
	}
}
