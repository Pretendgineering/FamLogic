package main

// Progress Tracker (a tool): numbers over time toward a goal. Savings toward a bike, minutes of
// reading, practice, a weight. Each tracker is a note in the vault's Trackers folder: the goal
// and how it counts in the front matter, and an Entries table (date, amount, note).
//
// A tracker is the family's (anyone with the tool sees it) or one person's own. Someone's own is
// theirs alone, like their own To-Do list: an admin in Admin Mode reaches a child's, never
// another grown-up's. Removing goes by who made it, as everywhere, and only puts it away (front
// matter archived: true, entries kept): whoever could remove it brings it back.

import (
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
)

const trackerFolder = "Trackers"

type TrackerEntry struct {
	Date  string  `json:"date"`
	Value float64 `json:"value"`
	Note  string  `json:"note,omitempty"`
}

type Tracker struct {
	ID    string  `json:"id"`
	Title string  `json:"title"`
	Unit  string  `json:"unit,omitempty"` // "$", "minutes", "kg"
	Goal  float64 `json:"goal,omitempty"`
	// Count: "total" adds the entries up (minutes read, money saved); "latest" takes the last one
	// as where things stand (a weight, a high score).
	Count   string         `json:"count"`
	Who     string         `json:"who,omitempty"` // whose own it is ("" = the family's)
	By      string         `json:"-"`
	Entries []TrackerEntry `json:"entries"` // oldest first
	// Worked out: where it stands, and how far to the goal (0-100).
	Current   float64 `json:"current"`
	Percent   float64 `json:"percent,omitempty"`
	CanEdit   bool    `json:"canEdit"`
	CanDelete bool    `json:"canDelete"`
	PutAway   bool    `json:"putAway,omitempty"`
	path      string
}

var trackerWrites sync.Mutex

func (s *Server) trackers() []Tracker {
	dir := filepath.Join(s.vault.dir, trackerFolder)
	entries, _ := os.ReadDir(dir)
	out := []Tracker{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		n, err := readNote(path)
		if err != nil {
			continue
		}
		front := "---\n" + strings.Join(n.front, "\n") + "\n---\n"
		id := frontValue(front, "famlogic_id")
		if !cardID.MatchString(id) {
			id = plainID()
			n.front = append(n.front, "famlogic_id: "+id)
			writeAtomic(path, []byte("---\n"+strings.Join(n.front, "\n")+"\n---\n"+n.body))
		}
		t := Tracker{ID: id, Title: strings.TrimSuffix(e.Name(), ".md"), Unit: frontValue(front, "unit"), Count: frontValue(front, "count"),
			Who: frontValue(front, "who_id"), By: frontValue(front, "added_by"), Entries: []TrackerEntry{}, path: path,
			PutAway: frontValue(front, "archived") == "true"}
		t.Goal, _ = strconv.ParseFloat(frontValue(front, "goal"), 64)
		if t.Count != "latest" {
			t.Count = "total"
		}
		secs := readSections(n.body, []string{"Entries"})
		for _, r := range tableRows("x\n" + secs["Entries"]) {
			if len(r) >= 2 && dateRe.MatchString(r[0]) {
				te := TrackerEntry{Date: r[0], Value: num(r[1])}
				if len(r) >= 3 {
					te.Note = r[2]
				}
				t.Entries = append(t.Entries, te)
			}
		}
		sort.SliceStable(t.Entries, func(i, j int) bool { return t.Entries[i].Date < t.Entries[j].Date })
		for _, x := range t.Entries {
			if t.Count == "latest" {
				t.Current = x.Value
			} else {
				t.Current += x.Value
			}
		}
		if t.Goal > 0 {
			t.Percent = math.Round(min(100, max(0, t.Current/t.Goal*100))*10) / 10
		}
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title) })
	return out
}

// trackerSees: whether me may see a tracker: the family's, their own, or (an admin in Admin
// Mode) a child's.
func (s *Server) trackerSees(me *Member, t Tracker) bool {
	if t.Who == "" || t.Who == me.ID {
		return true
	}
	o, ok := s.store.MemberByID(t.Who)
	return ok && actingAdmin(me) && adminReachesPrivate(me, o)
}

// trackerEdits: whether me may add to and change it: a grown-up (or a child allowed to add
// things) on the family's; on someone's own, they (if allowed) or an admin who reaches it.
func (s *Server) trackerEdits(me *Member, t Tracker) bool {
	allowed := isAdult(me) || me.ID == "admin" || levelAtLeast(me.level("progress"), LevelAdd)
	if t.Who == "" {
		return allowed && !me.Display
	}
	return s.trackerSees(me, t) && (t.Who != me.ID || allowed)
}

func (s *Server) trackerOwner(t Tracker) *Member {
	if t.Who == "" {
		return nil
	}
	if o, ok := s.store.MemberByID(t.Who); ok {
		return o
	}
	return nil
}

func (s *Server) writeTracker(t Tracker) error {
	text := "# " + t.Title + "\n"
	front := []string{"type: tracker", "famlogic_id: " + t.ID}
	fields := []string{"unit", "goal", "count", "who_id", "added_by"}
	if t.path != "" {
		if n, err := readNote(t.path); err == nil {
			text = n.body
			front = nil
			for _, l := range n.front {
				k, _, _ := strings.Cut(l, ":")
				if !containsStr(fields, k) {
					front = append(front, l)
				}
			}
		}
	}
	goal := ""
	if t.Goal > 0 {
		goal = strconv.FormatFloat(t.Goal, 'f', -1, 64)
	}
	for _, kv := range [][2]string{{"unit", t.Unit}, {"goal", goal}, {"count", t.Count}, {"who_id", t.Who}, {"added_by", t.By}} {
		if kv[1] != "" {
			front = append(front, kv[0]+": "+strings.ReplaceAll(kv[1], "\n", " "))
		}
	}
	tab := "| Date | Amount | Note |\n|---|---|---|\n"
	for _, e := range t.Entries {
		tab += fmt.Sprintf("| %s | %s | %s |\n", e.Date, strconv.FormatFloat(e.Value, 'f', -1, 64), strings.ReplaceAll(e.Note, "|", "/"))
	}
	body := writeSections(text, map[string]string{"Entries": tab}, []string{"Entries"})
	path := filepath.Join(s.vault.dir, trackerFolder, t.Title+".md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := writeAtomic(path, []byte("---\n"+strings.Join(front, "\n")+"\n---\n"+body)); err != nil {
		return err
	}
	if t.path != "" && t.path != path {
		journalBefore(t.path)
		os.Remove(t.path)
	}
	return nil
}

func (s *Server) progressSetup(w http.ResponseWriter, me *Member) bool {
	if !s.moduleOn(w, me, "progress", s.vault != nil) {
		return false
	}
	if me.role() == RoleDependent {
		writeError(w, http.StatusForbidden, "that isn't switched on for you")
		return false
	}
	return true
}

func (s *Server) withRights(me *Member, t Tracker) Tracker {
	t.CanEdit = s.trackerEdits(me, t)
	t.CanDelete = mayDeleteOwn(me, t.By, s.trackerOwner(t)) || (t.Who != "" && t.Who == me.ID)
	return t
}

// visibleTracker finds the tracker in the path, if me may see it (404 otherwise: a private one
// isn't said to exist).
func (s *Server) visibleTracker(w http.ResponseWriter, r *http.Request, me *Member) (Tracker, bool) {
	for _, t := range s.trackers() {
		if t.ID == r.PathValue("id") && !t.PutAway && s.trackerSees(me, t) {
			return t, true
		}
	}
	writeError(w, http.StatusNotFound, "no such tracker")
	return Tracker{}, false
}

// GET /api/progress: the trackers I may see.
func (s *Server) handleTrackers(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.progressSetup(w, me) {
		return
	}
	// ?putAway=1: the ones put away that I could bring back.
	away := r.URL.Query().Get("putAway") == "1"
	out := []Tracker{}
	for _, t := range s.trackers() {
		if t.PutAway == away && s.trackerSees(me, t) && (!away || s.withRights(me, t).CanDelete) {
			out = append(out, s.withRights(me, t))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"trackers": out, "canAdd": isAdult(me) || me.ID == "admin" || levelAtLeast(me.level("progress"), LevelAdd)})
}

type trackerBody struct {
	Title *string  `json:"title"`
	Unit  *string  `json:"unit"`
	Goal  *float64 `json:"goal"`
	Count *string  `json:"count"`
	Mine  *bool    `json:"mine"` // my own (not the family's)
	For   *string  `json:"for"`  // a child's own (an admin in Admin Mode)
}

func (b trackerBody) apply(t *Tracker) string {
	if b.Title != nil {
		t.Title = cleanCardName(*b.Title)
	}
	if b.Unit != nil {
		t.Unit = strings.TrimSpace(*b.Unit)
	}
	if b.Goal != nil {
		t.Goal = *b.Goal
	}
	if b.Count != nil {
		t.Count = "total"
		if *b.Count == "latest" {
			t.Count = "latest"
		}
	}
	switch {
	case t.Title == "" || len([]rune(t.Title)) > 60:
		return "give it a name (up to 60 letters)"
	case len([]rune(t.Unit)) > 20:
		return "the unit is a short word"
	case t.Goal < 0 || t.Goal > 1e9:
		return "the goal is a number from 0"
	}
	return ""
}

// POST /api/progress {title, unit, goal, count, mine | for}
func (s *Server) handleAddTracker(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.progressSetup(w, me) {
		return
	}
	var body trackerBody
	if !readJSON(w, r, &body) {
		return
	}
	t := Tracker{ID: plainID(), Count: "total", By: me.ID}
	if body.Mine != nil && *body.Mine {
		if !hasOwnList(me) {
			writeError(w, http.StatusBadRequest, "one of your own needs your own sign-in")
			return
		}
		t.Who = me.ID
	} else if body.For != nil && *body.For != "" && *body.For != me.ID {
		o, ok := s.store.MemberByID(*body.For)
		if !ok || !actingAdmin(me) || !adminReachesPrivate(me, o) || o.role() != RoleChild {
			writeError(w, http.StatusForbidden, "only an admin in Admin Mode starts one for a child")
			return
		}
		t.Who = o.ID
	}
	if !s.trackerEdits(me, t) {
		writeError(w, http.StatusForbidden, "ask a grown-up to start one")
		return
	}
	if why := body.apply(&t); why != "" {
		writeError(w, http.StatusBadRequest, why)
		return
	}
	trackerWrites.Lock()
	defer trackerWrites.Unlock()
	if why := s.trackerNameTaken(t.Title); why != "" {
		writeError(w, http.StatusConflict, why)
		return
	}
	if err := s.writeTracker(t); err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save it")
		return
	}
	s.trackerReply(w, me, t.ID)
}

func (s *Server) trackerReply(w http.ResponseWriter, me *Member, id string) {
	for _, t := range s.trackers() {
		if t.ID == id {
			writeJSON(w, http.StatusOK, s.withRights(me, t))
			return
		}
	}
	writeError(w, http.StatusNotFound, "no such tracker")
}

// PUT /api/progress/{id} {title, unit, goal, count}; DELETE /api/progress/{id}
func (s *Server) handleTracker(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.progressSetup(w, me) {
		return
	}
	trackerWrites.Lock()
	defer trackerWrites.Unlock()
	t, ok := s.visibleTracker(w, r, me)
	if !ok {
		return
	}
	if r.Method == http.MethodDelete {
		if !s.withRights(me, t).CanDelete {
			writeError(w, http.StatusForbidden, cantDeleteWhy(t.By, s.nameOf(t.By)))
			return
		}
		if err := s.putAwayNote(t.path, nil); err != nil {
			writeError(w, http.StatusInternalServerError, "couldn't remove it")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "putAway": true})
		return
	}
	if !s.trackerEdits(me, t) {
		writeError(w, http.StatusForbidden, "you can look at this one, not change it")
		return
	}
	var body trackerBody
	if !readJSON(w, r, &body) {
		return
	}
	body.Mine, body.For = nil, nil // whose it is doesn't change here
	old := t.Title
	if why := body.apply(&t); why != "" {
		writeError(w, http.StatusBadRequest, why)
		return
	}
	if !strings.EqualFold(old, t.Title) {
		if why := s.trackerNameTaken(t.Title); why != "" {
			writeError(w, http.StatusConflict, why)
			return
		}
	}
	if err := s.writeTracker(t); err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save it")
		return
	}
	s.trackerReply(w, me, t.ID)
}

// trackerNameTaken: why a tracker can't be called that ("" if it can): each is a note by its name,
// put away ones too.
func (s *Server) trackerNameTaken(title string) string {
	for _, t := range s.trackers() {
		if strings.EqualFold(t.Title, title) {
			if t.PutAway {
				return "there's one called that put away: bring it back instead"
			}
			return "there's a tracker called that already"
		}
	}
	if _, err := os.Stat(filepath.Join(s.vault.dir, trackerFolder, title+".md")); err == nil {
		return "there's a tracker called that already"
	}
	return ""
}

// POST /api/progress/{id}/restore: bring back a tracker that was put away (whoever could remove it).
func (s *Server) handleRestoreTracker(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.progressSetup(w, me) {
		return
	}
	trackerWrites.Lock()
	defer trackerWrites.Unlock()
	for _, t := range s.trackers() {
		if t.ID != r.PathValue("id") || !t.PutAway || !s.trackerSees(me, t) {
			continue
		}
		if !s.withRights(me, t).CanDelete {
			writeError(w, http.StatusForbidden, cantDeleteWhy(t.By, s.nameOf(t.By)))
			return
		}
		if err := s.bringBackNote(t.path); err != nil {
			writeError(w, http.StatusInternalServerError, "couldn't bring it back")
			return
		}
		s.trackerReply(w, me, t.ID)
		return
	}
	writeError(w, http.StatusNotFound, "nothing put away with that id")
}

// POST /api/progress/{id}/entries {date, value, note}: add an entry.
func (s *Server) handleTrackerEntry(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.progressSetup(w, me) {
		return
	}
	trackerWrites.Lock()
	defer trackerWrites.Unlock()
	t, ok := s.visibleTracker(w, r, me)
	if !ok {
		return
	}
	if !s.trackerEdits(me, t) {
		writeError(w, http.StatusForbidden, "you can look at this one, not add to it")
		return
	}
	var body struct {
		Date  string   `json:"date"`
		Value *float64 `json:"value"`
		Note  string   `json:"note"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Date == "" {
		body.Date = today()
	}
	body.Note = strings.TrimSpace(strings.ReplaceAll(body.Note, "\n", " "))
	if body.Value == nil || !dateRe.MatchString(body.Date) || *body.Value < -1e9 || *body.Value > 1e9 || len([]rune(body.Note)) > 120 {
		writeError(w, http.StatusBadRequest, "an entry is a number, a day (YYYY-MM-DD) and an optional short note")
		return
	}
	t.Entries = append(t.Entries, TrackerEntry{Date: body.Date, Value: *body.Value, Note: body.Note})
	sort.SliceStable(t.Entries, func(i, j int) bool { return t.Entries[i].Date < t.Entries[j].Date })
	if err := s.writeTracker(t); err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save it")
		return
	}
	s.trackerReply(w, me, t.ID)
}

// DELETE /api/progress/{id}/entries/{i}: take an entry back (by its place, oldest first).
func (s *Server) handleDeleteTrackerEntry(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.progressSetup(w, me) {
		return
	}
	trackerWrites.Lock()
	defer trackerWrites.Unlock()
	t, ok := s.visibleTracker(w, r, me)
	if !ok {
		return
	}
	if !s.trackerEdits(me, t) {
		writeError(w, http.StatusForbidden, "you can look at this one, not change it")
		return
	}
	i, err := strconv.Atoi(r.PathValue("i"))
	if err != nil || i < 0 || i >= len(t.Entries) {
		writeError(w, http.StatusNotFound, "no such entry")
		return
	}
	t.Entries = append(t.Entries[:i], t.Entries[i+1:]...)
	if err := s.writeTracker(t); err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save it")
		return
	}
	s.trackerReply(w, me, t.ID)
}
