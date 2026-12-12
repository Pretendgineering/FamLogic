package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

// PATCH /api/lists/{id} {title?, kind?, who?}: a list's name, kind (a shared list or to-dos)
// and who it's for, changed after it was made, by whoever may make lists. Someone's own list
// keeps its owner and kind (only its name changes), so it never stops being private.
func (s *Server) handleListDetails(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.listsSetup(w, me) {
		return
	}
	l, ok := s.visibleList(w, r, me)
	if !ok || !sharedMayChange(w, l) {
		return
	}
	if !isAdult(me) && !levelAtLeast(s.listsLevel(me), LevelFull) {
		writeError(w, http.StatusForbidden, "ask a grown-up to change that list")
		return
	}
	var body struct {
		Title *string   `json:"title"`
		Kind  *string   `json:"kind"`
		Who   *[]string `json:"who"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if l.Kind == "routine" {
		writeError(w, http.StatusBadRequest, "change a routine in Routines")
		return
	}
	members := s.store.Members()
	all := s.lists.all(members)
	own := false
	for _, m := range members {
		own = own || personalOf(all, m.ID) == l.ID
	}
	if own && (body.Kind != nil && *body.Kind != l.Kind || body.Who != nil && !sameSet(*body.Who, l.Who)) {
		writeError(w, http.StatusBadRequest, "someone's own list stays theirs: only its name can change")
		return
	}
	fields := [][2]string{}
	if body.Who != nil {
		who := []string{}
		for _, id := range *body.Who {
			m := memberByIDIn(members, id)
			if m == nil { // a family display may be tagged, as when a list is made (Everyone)
				writeError(w, http.StatusBadRequest, "pick people in the family")
				return
			}
			if !containsStr(who, id) {
				who = append(who, id)
			}
		}
		v := whoLinksKeeping(who, members, l.Lost) // naming nobody keeps tags for people who've left

		fields = append(fields, [2]string{"who", v})
	}
	kind := l.Kind
	if body.Kind != nil {
		if *body.Kind != "list" && *body.Kind != "todos" {
			writeError(w, http.StatusBadRequest, "a list is a shared list or to-dos")
			return
		}
		kind = *body.Kind
		fields = append(fields, [2]string{"type", kind})
	}
	title := ""
	if body.Title != nil {
		title = strings.TrimSpace(*body.Title)
		if title == "" || utf8.RuneCountInString(title) > 60 || strings.ContainsAny(title, "\n\r") {
			writeError(w, http.StatusBadRequest, "a list needs a name (60 characters at most)")
			return
		}
	}
	s.lists.mu.Lock()
	err := func() error {
		n, _, err := s.lists.find(l.ID)
		if err != nil {
			return err
		}
		if title != "" {
			lines := strings.Split(n.body, "\n")
			done := false
			for i, line := range lines {
				if strings.HasPrefix(line, "# ") {
					lines[i], done = "# "+title, true
					break
				}
			}
			if !done {
				lines = append([]string{"# " + title, ""}, lines...)
			}
			n.body = strings.Join(lines, "\n")
		}
		if len(fields) > 0 || title != "" {
			if err := noteWriteFront(n, fields); err != nil {
				return err
			}
		}
		// A new kind lives in that kind's folder (the note keeps its name, unless one is there).
		if kind != l.Kind {
			dir := filepath.Join(s.lists.root, s.lists.folders[kind])
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
			base := strings.TrimSuffix(filepath.Base(n.path), ".md")
			to := filepath.Join(dir, base+".md")
			for i := 2; fileExists(to); i++ {
				to = filepath.Join(dir, base+" ("+strconv.Itoa(i)+").md")
			}
			return os.Rename(n.path, to)
		}
		return nil
	}()
	s.lists.mu.Unlock()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save")
		return
	}
	got, err := s.lists.get(l.ID, members)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save")
		return
	}
	s.writeList(w, me, got)
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for _, x := range a {
		if !containsStr(b, x) {
			return false
		}
	}
	return true
}
