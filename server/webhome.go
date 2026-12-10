package main

// The web console's home: a grid of tiles each person arranges for themselves, like
// the app's home screen. Stored on their member record (or, for the admin password
// login, on the family's data), as "id:WxH@X,Y": a tile stays where it's put on a
// 6-column grid. "4/id:..." and "2/id:..." are the same person's layouts for
// narrower screens, once they've arranged one there. Older "id:WxH" tiles (no
// place) are laid out in order by the console.

import (
	"net/http"
	"regexp"
	"slices"
)

var webTile = regexp.MustCompile(`^((?:[24]/)?[a-z][a-z0-9_.-]{0,40}):[1-6]x[1-5](?:@[0-5],[0-9]{1,3})?$`)

const maxWebTiles = 500

// WebHome is someone's web home: nil if they've never arranged it (an empty one stays empty).
func (s *Store) WebHome(sess Session) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if sess.Member != nil {
		if m := s.d.Members[sess.Member.ID]; m != nil {
			return slices.Clone(m.WebHome)
		}
		return nil
	}
	return slices.Clone(s.d.OwnerWebHome)
}

func (s *Store) SetWebHome(sess Session, tiles []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess.Member != nil {
		m := s.d.Members[sess.Member.ID]
		if m == nil {
			return ErrNotFound
		}
		m.WebHome = tiles
		return s.saveLocked()
	}
	s.d.OwnerWebHome = tiles
	return s.saveLocked()
}

// SetListPinned pins (or unpins) a list for one person.
func (s *Store) SetListPinned(memberID, listID string, pinned bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := &s.d.OwnerPinnedLists // "admin": the main admin, signed in without a family member
	if memberID != "admin" {
		m := s.d.Members[memberID]
		if m == nil {
			return ErrNotFound
		}
		cur = &m.PinnedLists
	}
	keep := []string{}
	for _, id := range *cur {
		if id != listID {
			keep = append(keep, id)
		}
	}
	if pinned {
		keep = append(keep, listID)
	}
	*cur = keep
	return s.saveLocked()
}

// SetListOrder saves the order one person keeps their lists in.
func (s *Store) SetListOrder(memberID string, order []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.d.Members[memberID]
	if m == nil {
		return ErrNotFound
	}
	m.ListOrder = order
	return s.saveLocked()
}

// ListOrder: the order one person keeps their lists in.
func (s *Store) ListOrder(memberID string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m := s.d.Members[memberID]; m != nil {
		return append([]string(nil), m.ListOrder...)
	}
	return nil
}

// ListPins: the lists one person pinned ("admin": the main admin).
func (s *Store) ListPins(memberID string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if memberID == "admin" {
		return append([]string(nil), s.d.OwnerPinnedLists...)
	}
	if m := s.d.Members[memberID]; m != nil {
		return append([]string(nil), m.PinnedLists...)
	}
	return nil
}

// GET /api/console/home: this person's tiles, and whether they've arranged them ("set": false
// means the usual home). PUT {tiles}: save them ([] is an empty home; null goes back to the usual).
func (s *Server) handleWebHome(w http.ResponseWriter, r *http.Request) {
	sess := s.session(r)
	if !sess.Valid() {
		writeError(w, http.StatusUnauthorized, "please log in")
		return
	}
	if r.Method == http.MethodGet {
		t := s.store.WebHome(sess)
		set := t != nil
		if t == nil {
			t = []string{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"tiles": t, "set": set})
		return
	}
	var body struct {
		Tiles []string `json:"tiles"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if len(body.Tiles) > maxWebTiles {
		writeError(w, http.StatusBadRequest, "too many tiles")
		return
	}
	seen := map[string]bool{}
	for _, t := range body.Tiles {
		m := webTile.FindStringSubmatch(t)
		if m == nil {
			writeError(w, http.StatusBadRequest, "a tile is \"name:WxH@X,Y\"")
			return
		}
		id := m[1]
		if seen[id] {
			writeError(w, http.StatusBadRequest, "each tile once")
			return
		}
		seen[id] = true
	}
	if err := s.store.SetWebHome(sess, body.Tiles); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tiles": body.Tiles})
}
