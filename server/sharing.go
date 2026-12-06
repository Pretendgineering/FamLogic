package main

// Sharing someone's own To-Do list. Its owner can let particular people look at it (View) or
// also change it (Edit, which includes looking). That's the only way into another person's own
// list besides Admin Mode for a child's (see othersOwnList), and it's the same for everyone:
// an admin shared with gets exactly what was shared, with Admin Mode on or off, and Admin Mode
// never adds to it.
//
//   - View: see it; not tick, add, change or delete anything.
//   - Edit: also tick, add and change items. Not give items to someone else, delete the
//     owner's items or the list, or share it on: those stay the owner's (deleting your own
//     additions is fine). A role still limits what a share gives: a younger child, or anyone
//     whose To-Do access is "view", gets View even when given Edit.
//
// Shares are kept in the list's note by member id (share_view, share_edit), so a share follows
// the person, not their name. Taking someone off takes effect on the next request.

import (
	"net/http"
	"slices"
	"strings"
)

// knownIDs keeps the ids that are family members, in order, once each.
func knownIDs(ids []string, members []Member) []string {
	out := []string{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if !slices.Contains(out, id) && slices.ContainsFunc(members, func(m Member) bool { return m.ID == id }) {
			out = append(out, id)
		}
	}
	return out
}

// shareGrant is what l's owner shared with me: "edit", "view" or "".
func shareGrant(me *Member, l List) string {
	if me == nil {
		return ""
	}
	switch {
	case slices.Contains(l.Edit, me.ID) && mayEditShared(me):
		return "edit"
	case slices.Contains(l.Edit, me.ID), slices.Contains(l.View, me.ID):
		return "view"
	}
	return ""
}

// mayEditShared: whether a role lets someone change a list shared with them (see the top).
func mayEditShared(m *Member) bool {
	return isAdult(m) || (m.access() != AccessYoungerChild && levelAtLeast(m.level("todos"), LevelAdd))
}

// shareView fills in, for the person asking, how they have l: Access when only through a share;
// and the share itself only for its owner.
func (s *Server) shareView(me *Member, l *List, all []List) {
	if s.othersOwnListUnshared(me, *l, all) {
		l.Access = shareGrant(me, *l)
	}
	if me == nil || len(l.Who) != 1 || l.Who[0] != me.ID {
		l.View, l.Edit = nil, nil
	}
}

// listOwner is the person whose own list l is, or nil for a list that isn't anyone's own.
func (s *Server) listOwner(l List) *Member {
	if len(l.Who) != 1 || !l.Personal && personalOf(s.lists.all(s.store.Members()), l.Who[0]) != l.ID {
		return nil
	}
	m, ok := s.store.MemberByID(l.Who[0])
	if !ok {
		return nil
	}
	return m
}

// sharedMayChange refuses a change from someone who has l only to look at.
func sharedMayChange(w http.ResponseWriter, l List) bool {
	if l.Access == "view" {
		writeError(w, http.StatusForbidden, "this list is shared with you to look at, not to change")
		return false
	}
	return true
}

// shareable: someone a list can be shared with (a person who uses the app, not a family
// display, an AI agent or someone who doesn't use the app).
func shareable(m Member) bool { return hasOwnList(&m) }

// PUT /api/lists/{id}/sharing {view: [ids], edit: [ids]}: the owner of their own list chooses
// who may look at it and who may also change it (the whole choice each time; [] for nobody).
func (s *Server) handleShareList(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.listsSetup(w, me) {
		return
	}
	l, ok := s.visibleList(w, r, me)
	if !ok {
		return
	}
	owner := s.listOwner(l)
	if owner == nil || owner.ID != me.ID {
		writeError(w, http.StatusForbidden, "only the person whose own list it is can share it")
		return
	}
	if !isAdult(me) && !levelAtLeast(s.listsLevel(me), LevelAdd) {
		writeError(w, http.StatusForbidden, "ask a grown-up")
		return
	}
	var body struct {
		View []string `json:"view"`
		Edit []string `json:"edit"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	members := s.store.Members()
	pick := func(ids []string) ([]string, bool) {
		out := []string{}
		for _, id := range ids {
			i := slices.IndexFunc(members, func(m Member) bool { return m.ID == id })
			if i < 0 || id == me.ID || !shareable(members[i]) {
				return nil, false
			}
			if !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
		return out, true
	}
	edit, ok1 := pick(body.Edit)
	view, ok2 := pick(body.View)
	if !ok1 || !ok2 {
		writeError(w, http.StatusBadRequest, "share with people in the family who use the app (not yourself)")
		return
	}
	view = slices.DeleteFunc(view, func(id string) bool { return slices.Contains(edit, id) }) // Edit includes View
	got, err := s.lists.setShare(l.ID, view, edit, members)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save")
		return
	}
	// Who a role keeps to looking, though given Edit: said, not silently changed.
	limited := []string{}
	for _, id := range edit {
		if m, ok := s.store.MemberByID(id); ok && !mayEditShared(m) {
			limited = append(limited, m.Name)
		}
	}
	got.Personal = true
	s.shareView(me, &got, s.lists.all(members))
	s.markDeletable(me, &got)
	writeJSON(w, http.StatusOK, map[string]any{"list": got, "viewOnly": limited})
}

// setShare saves who a list is shared with (the rest of the note is kept as it is).
func (l *lists) setShare(id string, view, edit []string, members []Member) (List, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	n, kind, err := l.find(id)
	if err != nil {
		return List{}, err
	}
	ids := func(xs []string) string {
		q := make([]string, len(xs))
		for i, x := range xs {
			q[i] = yamlString(x)
		}
		return "[" + strings.Join(q, ", ") + "]"
	}
	text := setFront("---\n"+strings.Join(n.front, "\n")+"\n---\n"+n.body, [][2]string{{"share_view", ids(view)}, {"share_edit", ids(edit)}})
	if err := writeAtomic(n.path, []byte(text)); err != nil {
		return List{}, err
	}
	n, kind, err = l.find(id)
	if err != nil {
		return List{}, err
	}
	return l.parse(n, id, kind, members), nil
}
