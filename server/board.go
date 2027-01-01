package main

// Bulletin Board: the family's announcements (it grew out of the one sticky note on the
// fridge, which became its first post). A grown-up (a parent or grandparent) posts to the
// whole family or one group; everyone it's for sees it on Home and in Bulletin Board, the TV
// shows the family-wide ones, and, unless the poster says not to, each of them gets a
// notification. Children, the TV and people without the app read it; they never post or take
// anything down.
//
// Posts stay up until someone takes them down: whoever posted it, or an admin in Admin Mode.
// A post taken down is kept 30 days (its poster and admins can put it back), then dropped.
//
// Older apps still ask for /api/fridge: they see the newest family-wide post, and a grown-up
// changing the note there posts (quietly) or takes down the newest one of theirs.

import (
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	EventBoard = "board" // a new Bulletin Board post, one event per person it's for

	boardMaxPosts  = 200
	boardMaxText   = 500
	boardKeepTaken = 30 * 24 * time.Hour
)

// BoardPost is one announcement.
type BoardPost struct {
	ID      string `json:"id"`
	Text    string `json:"text"`
	By      string `json:"by"`               // who posted it (member id)
	ByName  string `json:"byName"`           // their name then
	Time    int64  `json:"time"`             // unix ms
	Circle  string `json:"circle,omitempty"` // a group's id; "" = the whole family
	Notify  bool   `json:"notify,omitempty"` // whether its people were sent a notification
	Taken   int64  `json:"taken,omitempty"`  // when it was taken down (unix ms); 0 = up
	TakenBy string `json:"takenBy,omitempty"`
}

// boardPostUp: the post an alert was about hasn't been taken down.
func (s *Store) boardPostUp(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.ContainsFunc(s.d.Board, func(p BoardPost) bool { return p.ID == id && p.Taken == 0 })
}

// boardForLocked: whether m is someone a post is for (the poster always is).
func boardForLocked(p BoardPost, m *Member) bool {
	if m == nil {
		return false
	}
	if p.By == m.ID || m.ID == "admin" {
		return true
	}
	if m.Display {
		return p.Circle == "" // the TV: the whole family's posts
	}
	return p.Circle == "" || slices.Contains(m.Circles, p.Circle)
}

// mayTakeDown: whoever posted it, or an admin in Admin Mode.
func mayTakeDown(m *Member, p BoardPost) bool {
	return m.may("board/delete_shared") || (m != nil && p.By == m.ID && m.may("board/delete_own"))
}

// boardMigrateLocked turns the old sticky note into the first post, once.
func (s *Store) boardMigrateLocked() {
	if s.d.Fridge == nil || s.d.Fridge.Text == "" {
		return
	}
	n := *s.d.Fridge
	by, byName := "", n.By
	for id, m := range s.d.Members {
		if m.Name == n.By {
			by = id
			break
		}
	}
	t := n.Time
	if t == 0 {
		t = time.Now().UnixMilli()
	}
	s.d.Board = append(s.d.Board, BoardPost{ID: "b" + randomString(6), Text: n.Text, By: by, ByName: byName, Time: t})
	s.d.Fridge = nil
}

// boardTidyLocked drops posts taken down over 30 days ago, and the oldest past the cap.
func (s *Store) boardTidyLocked() {
	cutoff := time.Now().Add(-boardKeepTaken).UnixMilli()
	s.d.Board = slices.DeleteFunc(s.d.Board, func(p BoardPost) bool { return p.Taken != 0 && p.Taken < cutoff })
	if over := len(s.d.Board) - boardMaxPosts; over > 0 {
		sort.SliceStable(s.d.Board, func(i, j int) bool { return s.d.Board[i].Time < s.d.Board[j].Time })
		s.d.Board = s.d.Board[over:]
	}
}

// Board is everything on the board, newest first (migrating the old note on first use).
func (s *Store) Board() []BoardPost {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.d.Fridge != nil {
		s.boardMigrateLocked()
		_ = s.saveLocked()
	}
	out := slices.Clone(s.d.Board)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time > out[j].Time })
	return out
}

// PostBoard adds a post and, if asked, tells each person it's for (but not the poster).
func (s *Store) PostBoard(p BoardPost) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.d.Fridge != nil {
		s.boardMigrateLocked()
	}
	s.d.Board = append(s.d.Board, p)
	s.boardTidyLocked()
	if p.Notify {
		for id, m := range s.d.Members {
			if id == p.By || m.role() == RoleDependent || !boardForLocked(p, m) {
				continue
			}
			s.addEventLocked(Event{Type: EventBoard, To: id, MemberID: p.By, Name: p.ByName, Note: p.Text, Kind: p.ID})
		}
	}
	return s.saveLocked()
}

// SetBoardTaken takes a post down (taken = now) or puts it back (taken = 0).
func (s *Store) SetBoardTaken(id string, taken int64, by string) (BoardPost, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.d.Board {
		if s.d.Board[i].ID == id {
			s.d.Board[i].Taken, s.d.Board[i].TakenBy = taken, by
			if taken == 0 {
				s.d.Board[i].TakenBy = ""
			}
			s.boardTidyLocked()
			return s.d.Board[i], true, s.saveLocked()
		}
	}
	return BoardPost{}, false, nil
}

func (s *Store) boardPost(id string) (BoardPost, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.d.Board {
		if p.ID == id {
			return p, true
		}
	}
	return BoardPost{}, false
}

// boardGroups: the groups someone may read and post to: the ones they're in. A group can be
// another family, friends or work, so being a grown-up here gives no way into one you're not
// in, and nor does Admin Mode; only the console's main admin login sees them all.
func (s *Server) boardGroups(me *Member) []map[string]string {
	out := []map[string]string{}
	for _, c := range s.store.Circles() {
		if inBoardGroup(me, c.ID) {
			out = append(out, map[string]string{"id": c.ID, "name": c.Name})
		}
	}
	return out
}

func inBoardGroup(me *Member, circle string) bool {
	if me == nil {
		return false
	}
	if circle == "" {
		return true
	}
	return me.ID == "admin" || (!me.Display && slices.Contains(me.Circles, circle))
}

// GET /api/board: the posts for me (up, newest first), the ones taken down in the last 30 days
// that I may put back, whether I can post, and the groups to post to.
//
// ?board=<group id> (or "family", the whole family's) keeps to one board, for a tile set to that
// group; it's 404 for a group you're not in, so a tile can't be pointed at someone else's.
func (s *Server) handleBoard(w http.ResponseWriter, r *http.Request, me *Member) {
	if !me.may("board/view") {
		writeError(w, http.StatusForbidden, "the Bulletin Board isn't shared with you")
		return
	}
	board, one := r.URL.Query().Get("board"), r.URL.Query().Has("board")
	if board == "family" {
		board = ""
	}
	var boardInfo map[string]string
	if one {
		if board == "" {
			boardInfo = map[string]string{"id": "family", "name": "Everyone"}
		} else {
			for _, c := range s.store.Circles() {
				if c.ID == board && inBoardGroup(me, c.ID) {
					boardInfo = map[string]string{"id": c.ID, "name": c.Name}
				}
			}
			if boardInfo == nil {
				writeError(w, http.StatusNotFound, "that group isn't one of yours")
				return
			}
		}
	}
	posts, taken := []BoardPost{}, []BoardPost{}
	for _, p := range s.store.Board() {
		if !boardForLocked(p, me) || (one && p.Circle != board) {
			continue
		}
		if p.Taken == 0 {
			posts = append(posts, p)
		} else if mayTakeDown(me, p) {
			taken = append(taken, p)
		}
	}
	// The names of the groups the posts here are for (everyone may read their own group's name).
	names := map[string]string{}
	for _, c := range s.store.Circles() {
		for _, p := range append(slices.Clone(posts), taken...) {
			if p.Circle == c.ID {
				names[c.ID] = c.Name
			}
		}
	}
	out := map[string]any{"posts": posts, "taken": taken, "canPost": me.may("board/create"), "groupNames": names}
	if me.may("board/create") {
		out["groups"] = s.boardGroups(me)
	}
	if boardInfo != nil {
		out["board"] = boardInfo
	}
	if !me.Display {
		out["boards"] = s.boardGroups(me) // the group boards they can read (a tile can be set to one)
	}
	writeJSON(w, http.StatusOK, out)
}

// POST /api/board {text, circle, notify}: post (grown-ups only). notify defaults to on.
func (s *Server) handlePostBoard(w http.ResponseWriter, r *http.Request, me *Member) {
	if !me.may("board/create") {
		writeError(w, http.StatusForbidden, "only grown-ups post on the Bulletin Board")
		return
	}
	var body struct {
		Text   string `json:"text"`
		Circle string `json:"circle"`
		Notify *bool  `json:"notify"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	p, msg := s.newBoardPost(me, body.Text, body.Circle, body.Notify == nil || *body.Notify)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if err := s.store.PostBoard(p); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save")
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

// newBoardPost checks a post and makes it ("" or the problem).
func (s *Server) newBoardPost(me *Member, text, circle string, notify bool) (BoardPost, string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return BoardPost{}, "write something to post"
	}
	if utf8.RuneCountInString(text) > boardMaxText {
		return BoardPost{}, "a short announcement: 500 characters at most"
	}
	if circle != "" {
		found := false
		for _, c := range s.store.Circles() {
			found = found || c.ID == circle
		}
		if !found {
			return BoardPost{}, "that group isn't there any more"
		}
		if !inBoardGroup(me, circle) {
			return BoardPost{}, "you can post only to groups you're in"
		}
	}
	return BoardPost{ID: "b" + randomString(6), Text: text, By: me.ID, ByName: me.Name, Time: time.Now().UnixMilli(), Circle: circle, Notify: notify}, ""
}

// DELETE /api/board/{id}: take a post down (its poster, or an admin in Admin Mode).
// POST /api/board/{id}/restore: put one back (the same people, within 30 days).
func (s *Server) handleBoardTake(w http.ResponseWriter, r *http.Request, me *Member) {
	id := r.PathValue("id")
	p, ok := s.store.boardPost(id)
	if !ok || !boardForLocked(p, me) {
		writeError(w, http.StatusNotFound, "that post isn't on the board")
		return
	}
	if !mayTakeDown(me, p) {
		if p.By != "" && isFamilyAdmin(me) {
			writeError(w, http.StatusForbidden, "turn on Admin Mode to take down someone else's post")
		} else {
			writeError(w, http.StatusForbidden, "only whoever posted it (or an admin) can take it down")
		}
		return
	}
	taken := time.Now().UnixMilli()
	if strings.HasSuffix(r.URL.Path, "/restore") {
		taken = 0
	}
	got, _, err := s.store.SetBoardTaken(id, taken, me.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not save")
		return
	}
	writeJSON(w, http.StatusOK, got)
}

// newestFamilyPost is the note older apps show: the newest post up for the whole family.
func (s *Server) newestFamilyPost() (BoardPost, bool) {
	for _, p := range s.store.Board() {
		if p.Taken == 0 && p.Circle == "" {
			return p, true
		}
	}
	return BoardPost{}, false
}
