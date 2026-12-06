package main

// Lists: shared lists (shopping, packing) and to-dos, as Markdown notes in
// the vault (Lists/ and To-dos/), so the app, the console, Obsidian and AI agents
// all see the same thing. A note is front matter (type: list or todos, famlogic_id,
// who) and task lines, optionally under "## Section" headings:
//
//	- [ ] Milk
//	- [ ] Pack PE kit @Sam #school 📅 2026-12-03
//	- [x] Eggs ✅ 2026-11-24
//
// Items are found by an id made from their text (and how many times the same text
// came before), so a note edited elsewhere still lines up.

import (
	"crypto/rand"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

var errNoList = errors.New("no such list")

type ListItem struct {
	ID      string `json:"id"`
	Text    string `json:"text"` // without the @who, 📅 and ✅ marks
	Done    bool   `json:"done"`
	Who     string `json:"who,omitempty"` // member id, from @Name
	Due     string `json:"due,omitempty"`
	DoneOn  string `json:"doneOn,omitempty"`
	Section string `json:"section,omitempty"`
	Emoji   string `json:"emoji,omitempty"` // routines: the item's picture (see routine_icons.go)
	// Fence: a fence's name (📍 Name in the note). Arriving there while it's not done sends a reminder.
	Fence string `json:"fence,omitempty"`
	// FenceLeave: the reminder is for leaving the fence (🚪 Name), not arriving (📍 Name).
	FenceLeave bool `json:"fenceLeave,omitempty"`
	// By: who added it ("" before 0.79 or written by hand); CanDelete: the person asking may delete it.
	By        string `json:"-"`
	CanDelete bool   `json:"canDelete,omitempty"`
}

type List struct {
	ID    string   `json:"id"`
	Title string   `json:"title"`
	Kind  string   `json:"kind"`           // list or todos
	Who   []string `json:"who"`            // member ids; empty = everyone's
	When  string   `json:"when,omitempty"` // a time of day it matters
	// Routines: when it comes round (HH:MM) and on which days (mon…sun; none: every day).
	Starts string   `json:"starts,omitempty"`
	Days   []string `json:"days,omitempty"`
	// Routines: when it stops being on by itself (HH:MM); "" = when the next one starts.
	Ends string `json:"ends,omitempty"`
	// Routines: switched off (kept in the bank, not coming round on its own).
	Paused bool       `json:"paused,omitempty"`
	Pinned bool       `json:"pinned,omitempty"` // pinned by the person asking
	Items  []ListItem `json:"items"`
	File   string     `json:"file"`
	// By: who made it (added_by; "" before 0.79 or written by hand); CanDelete: the person asking may delete it.
	By        string `json:"-"`
	CanDelete bool   `json:"canDelete,omitempty"`
	// Personal: someone's own To-Do list, the one things for them go on by default.
	Personal bool `json:"personal,omitempty"`
	// Sharing someone's own list (see sharing.go): the people its owner let look at it (View)
	// and change it (Edit), as member ids; only its owner is sent these. Access is how the
	// person asking has it when it's only through such a share: "view" or "edit".
	View   []string `json:"view,omitempty"`
	Edit   []string `json:"edit,omitempty"`
	Access string   `json:"access,omitempty"`
}

type lists struct {
	root    string
	folders map[string]string // note type → folder
	mu      sync.Mutex
}

func newLists(v *Vault) *lists {
	if v == nil {
		return nil
	}
	return &lists{root: v.dir, folders: map[string]string{"list": "Lists", "todos": "To-dos"}}
}

// newRoutines: Routines' routines are checklists too (Routines/, type routine).
func newRoutines(v *Vault) *lists {
	if v == nil {
		return nil
	}
	return &lists{root: v.dir, folders: map[string]string{"routine": "Routines"}}
}

var (
	taskLineRe = regexp.MustCompile(`^(\s*)- \[( |x|X)\] (.*)$`)
	dueMarkRe  = regexp.MustCompile(`\s*📅\s*(\d{4}-\d{2}-\d{2})`)
	doneMarkRe = regexp.MustCompile(`\s*✅\s*(\d{4}-\d{2}-\d{2})`)
	// 📍 Grocery_store: a fence, spaces written as underscores (like @who).
	fenceMarkRe = regexp.MustCompile(`\s*(📍|🚪)\s*(\S+)`) // 📍 on arriving, 🚪 on leaving
	whoMarkRe   = regexp.MustCompile(`\s@([\p{L}\p{N}_\-]+)`)
	// byMarkRe: who added an item, as an Obsidian comment (hidden when the note is read):
	// %%by:<member id>%%. Only for deciding who may delete it (see deletes.go).
	byMarkRe = regexp.MustCompile(`\s*%%by:([^%\s]+)%%`)
)

func (l *lists) dirs() []string {
	seen := map[string]bool{}
	out := []string{}
	for _, t := range []string{"list", "todos", "routine"} {
		if f, ok := l.folders[t]; ok && !seen[f] {
			seen[f] = true
			out = append(out, filepath.Join(l.root, f))
		}
	}
	return out
}

// all reads every list and to-do note.
func (l *lists) all(members []Member) []List {
	out := []List{}
	for _, dir := range l.dirs() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			n, err := readNote(filepath.Join(dir, e.Name()))
			if err != nil {
				continue
			}
			t, _ := n.field("type")
			if _, ok := l.folders[t]; !ok {
				continue
			}
			if a, _ := n.field("archived"); a == "true" {
				continue
			}
			id, _ := n.field("famlogic_id")
			if id == "" {
				id = "l" + randomHex(5)
				noteWriteFront(n, [][2]string{{"famlogic_id", id}})
			}
			out = append(out, l.parse(n, id, t, members))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind == "list"
		}
		return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title)
	})
	return out
}

func (l *lists) parse(n *note, id, kind string, members []Member) List {
	ls := List{ID: id, Kind: kind, Items: []ListItem{}, Who: []string{}, File: filepath.Base(n.path)}
	ls.Title = strings.TrimSuffix(filepath.Base(n.path), ".md")
	_, who := n.field("who")
	for _, w := range who {
		if m := memberByName(members, linkName(w)); m != nil {
			ls.Who = append(ls.Who, m.ID)
		}
	}
	ls.When, _ = n.field("when")
	ls.By, _ = n.field("added_by")
	_, view := n.field("share_view")
	_, edit := n.field("share_edit")
	ls.View, ls.Edit = knownIDs(view, members), knownIDs(edit, members)
	ls.Starts, _ = n.field("starts")
	ls.Ends, _ = n.field("ends")
	_, ls.Days = n.field("days")
	if p, _ := n.field("paused"); p == "true" {
		ls.Paused = true
	}
	section := ""
	seen := map[string]int{}
	for _, line := range strings.Split(n.body, "\n") {
		if h, ok := strings.CutPrefix(line, "# "); ok && ls.Title == "" {
			ls.Title = strings.TrimSpace(h)
			continue
		}
		if h, ok := strings.CutPrefix(line, "## "); ok {
			section = strings.TrimSpace(h)
			continue
		}
		m := taskLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		it := parseItem(m[3], members)
		it.Done = m[2] != " "
		it.Section = section
		it.ID = itemID(m[3], seen)
		ls.Items = append(ls.Items, it)
	}
	if t := noteTitle(n); t != "" {
		ls.Title = t
	}
	return ls
}

// noteTitle is the note's "# Title" heading, if it has one.
func noteTitle(n *note) string {
	for _, line := range strings.Split(n.body, "\n") {
		if h, ok := strings.CutPrefix(line, "# "); ok {
			return strings.TrimSpace(h)
		}
	}
	return ""
}

func parseItem(raw string, members []Member) ListItem {
	it := ListItem{}
	text := raw
	if m := byMarkRe.FindStringSubmatch(text); m != nil {
		it.By = m[1]
		text = byMarkRe.ReplaceAllString(text, "")
	}
	if m := doneMarkRe.FindStringSubmatch(text); m != nil {
		it.DoneOn = m[1]
		text = doneMarkRe.ReplaceAllString(text, "")
	}
	if m := dueMarkRe.FindStringSubmatch(text); m != nil {
		it.Due = m[1]
		text = dueMarkRe.ReplaceAllString(text, "")
	}
	if m := fenceMarkRe.FindStringSubmatch(text); m != nil {
		it.Fence = strings.ReplaceAll(m[2], "_", " ")
		it.FenceLeave = m[1] == "🚪"
		text = fenceMarkRe.ReplaceAllString(text, "")
	}
	if m := whoMarkRe.FindStringSubmatch(" " + text); m != nil {
		if p := memberByName(members, m[1]); p != nil {
			it.Who = p.ID
			text = strings.TrimSpace(whoMarkRe.ReplaceAllString(" "+text, ""))
		}
	}
	it.Text = strings.TrimSpace(text)
	return it
}

// itemID: the item's text (without the done mark), plus how many identical items came first.
func itemID(raw string, seen map[string]int) string {
	key := strings.TrimSpace(doneMarkRe.ReplaceAllString(raw, ""))
	h := sha1.Sum([]byte(key))
	id := hex.EncodeToString(h[:4])
	seen[id]++
	if seen[id] > 1 {
		id = fmt.Sprintf("%s-%d", id, seen[id])
	}
	return id
}

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (l *lists) find(id string) (*note, string, error) {
	for _, dir := range l.dirs() {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			n, err := readNote(filepath.Join(dir, e.Name()))
			if err != nil {
				continue
			}
			if got, _ := n.field("famlogic_id"); got == id {
				t, _ := n.field("type")
				return n, t, nil
			}
		}
	}
	return nil, "", errNoList
}

func (l *lists) get(id string, members []Member) (List, error) {
	n, kind, err := l.find(id)
	if err != nil {
		return List{}, err
	}
	return l.parse(n, id, kind, members), nil
}

// create makes a new list or to-do note.
// create makes a list; by is who's making it ("" when FamLogic makes one itself).
func (l *lists) create(title, kind string, who []string, members []Member, by ...string) (List, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	dir := filepath.Join(l.root, l.folders[kind])
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return List{}, err
	}
	name := noteName(title)
	path := filepath.Join(dir, name+".md")
	for i := 2; fileExists(path); i++ {
		path = filepath.Join(dir, fmt.Sprintf("%s (%d).md", name, i))
	}
	id := "l" + randomHex(5)
	front := "---\ntype: " + kind + "\nfamlogic_id: " + id + "\n"
	if len(who) > 0 {
		front += "who: " + whoLinks(who, members) + "\n"
	}
	if b := strings.Join(by, ""); b != "" {
		front += "added_by: " + b + "\n"
	}
	text := front + "---\n# " + title + "\n\n"
	if err := writeAtomic(path, []byte(text)); err != nil {
		return List{}, err
	}
	return l.get(id, members)
}

// edit changes a list's items with fn, which gets the body's lines.
func (l *lists) edit(id string, members []Member, fn func(lines []string) ([]string, error)) (List, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	n, kind, err := l.find(id)
	if err != nil {
		return List{}, err
	}
	lines := strings.Split(strings.TrimRight(n.body, "\n"), "\n")
	lines, err = fn(lines)
	if err != nil {
		return List{}, err
	}
	n.body = strings.Join(lines, "\n") + "\n"
	if err := noteWriteBody(n); err != nil {
		return List{}, err
	}
	return l.parse(n, id, kind, members), nil
}

// lineOf finds the line of an item id.
func lineOf(lines []string, itemIDWanted string) int {
	seen := map[string]int{}
	for i, line := range lines {
		if m := taskLineRe.FindStringSubmatch(line); m != nil && itemID(m[3], seen) == itemIDWanted {
			return i
		}
	}
	return -1
}

var errNoItem = errors.New("no such item")

// itemLine writes an item as a task line.
func itemLine(text, whoID, due, fence string, members []Member, leave ...bool) string {
	s := "- [ ] " + strings.TrimSpace(text)
	if whoID != "" {
		for _, m := range members {
			if m.ID == whoID {
				s += " @" + strings.ReplaceAll(noteName(m.Name), " ", "_")
			}
		}
	}
	if due != "" {
		s += " 📅 " + due
	}
	if f := strings.Join(strings.Fields(fence), "_"); f != "" {
		s += fenceMark(len(leave) > 0 && leave[0]) + f
	}
	return s
}

func fenceMark(leave bool) string {
	if leave {
		return " 🚪 "
	}
	return " 📍 "
}

// withBy puts who added an item at the end of its line, after any ✅ (Obsidian's Tasks
// reads its marks from the end, and a comment there doesn't get in their way).
func withBy(line, by string) string {
	line = strings.TrimRight(byMarkRe.ReplaceAllString(line, ""), " ")
	if by == "" || strings.ContainsAny(by, "% \t\n") {
		return line
	}
	return line + " %%by:" + by + "%%"
}

func (l *lists) addItem(id, text, whoID, due, section string, members []Member, fence ...string) (List, error) {
	return l.addItemBy(id, text, whoID, due, section, strings.Join(fence, ""), "", members)
}

// addItemBy adds an item, noting who added it (by; "" when FamLogic adds it itself). leave:
// its fence reminder is for leaving there.
func (l *lists) addItemBy(id, text, whoID, due, section, fence, by string, members []Member, leave ...bool) (List, error) {
	return l.edit(id, members, func(lines []string) ([]string, error) {
		line := withBy(itemLine(text, whoID, due, fence, members, leave...), by)
		// At the end of its section (or the end of the note).
		at := len(lines)
		if section != "" {
			in := false
			for i, ln := range lines {
				if h, ok := strings.CutPrefix(ln, "## "); ok {
					if in {
						at = i
						break
					}
					in = strings.EqualFold(strings.TrimSpace(h), section)
					if in {
						at = len(lines)
					}
				}
			}
			if !in && at == len(lines) {
				lines = append(lines, "", "## "+section)
				at = len(lines)
			}
		}
		// Not after trailing blank lines.
		for at > 0 && at <= len(lines) && strings.TrimSpace(lines[at-1]) == "" {
			at--
		}
		out := append([]string{}, lines[:at]...)
		out = append(out, line)
		return append(out, lines[at:]...), nil
	})
}

func (l *lists) setDone(id, item string, done bool, members []Member) (List, error) {
	return l.edit(id, members, func(lines []string) ([]string, error) {
		i := lineOf(lines, item)
		if i < 0 {
			return nil, errNoItem
		}
		m := taskLineRe.FindStringSubmatch(lines[i])
		by := ""
		if b := byMarkRe.FindStringSubmatch(m[3]); b != nil {
			by = b[1]
		}
		text := strings.TrimSpace(byMarkRe.ReplaceAllString(doneMarkRe.ReplaceAllString(m[3], ""), ""))
		if done {
			lines[i] = withBy(m[1]+"- [x] "+text+" ✅ "+today(), by)
		} else {
			lines[i] = withBy(m[1]+"- [ ] "+text, by)
		}
		return lines, nil
	})
}

// setFence sets (or, with "", clears) an item's fence: on arriving there, or (leave) leaving.
func (l *lists) setFence(id, item, fence string, members []Member, leave ...bool) (List, error) {
	return l.edit(id, members, func(lines []string) ([]string, error) {
		i := lineOf(lines, item)
		if i < 0 {
			return nil, errNoItem
		}
		by := ""
		if b := byMarkRe.FindStringSubmatch(lines[i]); b != nil {
			by = b[1]
		}
		ln := strings.TrimRight(fenceMarkRe.ReplaceAllString(byMarkRe.ReplaceAllString(lines[i], ""), ""), " ")
		if f := strings.Join(strings.Fields(fence), "_"); f != "" {
			ln += fenceMark(len(leave) > 0 && leave[0]) + f
		}
		lines[i] = withBy(ln, by)
		return lines, nil
	})
}

// setItem changes an item's text, who and due date (nil keeps one as it is),
// keeping whether it's done and its fence.
func (l *lists) setItem(id, item string, text, whoID, due, fence *string, members []Member, leave ...*bool) (List, error) {
	return l.edit(id, members, func(lines []string) ([]string, error) {
		i := lineOf(lines, item)
		if i < 0 {
			return nil, errNoItem
		}
		m := taskLineRe.FindStringSubmatch(lines[i])
		cur := parseItem(m[3], members)
		if text != nil {
			cur.Text = *text
		}
		if whoID != nil {
			cur.Who = *whoID
		}
		if due != nil {
			cur.Due = *due
		}
		if fence != nil {
			cur.Fence = *fence
		}
		if len(leave) > 0 && leave[0] != nil {
			cur.FenceLeave = *leave[0]
		}
		ln := m[1] + itemLine(cur.Text, cur.Who, cur.Due, cur.Fence, members, cur.FenceLeave)
		if m[2] != " " {
			ln = strings.Replace(ln, "- [ ] ", "- [x] ", 1)
			if cur.DoneOn != "" {
				ln += " ✅ " + cur.DoneOn
			}
		}
		lines[i] = withBy(ln, cur.By)
		return lines, nil
	})
}

// removeItem deletes an item, if may says yes to it (errCantDelete if not).
func (l *lists) removeItem(id, item string, members []Member, may func(ListItem) bool) (List, error) {
	return l.edit(id, members, func(lines []string) ([]string, error) {
		i := lineOf(lines, item)
		if i < 0 {
			return nil, errNoItem
		}
		if m := taskLineRe.FindStringSubmatch(lines[i]); !may(parseItem(m[3], members)) {
			return nil, errCantDelete
		}
		return append(lines[:i], lines[i+1:]...), nil
	})
}

// clearDone removes ticked items (a shopping list after the shop): those may says yes to.
func (l *lists) clearDone(id string, members []Member, may func(ListItem) bool) (List, error) {
	return l.edit(id, members, func(lines []string) ([]string, error) {
		out := lines[:0]
		for _, ln := range lines {
			if m := taskLineRe.FindStringSubmatch(ln); m != nil && m[2] != " " && may(parseItem(m[3], members)) {
				continue
			}
			out = append(out, ln)
		}
		return out, nil
	})
}

func (l *lists) archive(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	n, _, err := l.find(id)
	if err != nil {
		return err
	}
	return noteWriteFront(n, [][2]string{{"archived", "true"}})
}

// ---- small helpers shared by the vault modules

func noteWriteFront(n *note, fields [][2]string) error {
	text := setFront("---\n"+strings.Join(n.front, "\n")+"\n---\n"+n.body, fields)
	if len(n.front) == 0 {
		text = setFront(n.body, fields)
	}
	if err := writeAtomic(n.path, []byte(text)); err != nil {
		return err
	}
	lines, body, _ := splitFront(text)
	n.front, n.body = lines, body
	return nil
}

func noteWriteBody(n *note) error {
	return writeAtomic(n.path, []byte("---\n"+strings.Join(n.front, "\n")+"\n---\n"+n.body))
}

// ---- HTTP

func (s *Server) listsLevel(me *Member) string {
	if !s.store.Modules().Enabled["todos"] {
		return LevelOff
	}
	return me.level("todos")
}

func (s *Server) listsSetup(w http.ResponseWriter, me *Member) bool {
	if s.lists == nil {
		writeError(w, http.StatusServiceUnavailable, "lists need the notes vault, which isn't available on this server")
		return false
	}
	if s.listsLevel(me) == LevelOff {
		writeError(w, http.StatusForbidden, "To-Do isn't switched on for you")
		return false
	}
	return true
}

// canSeeList: shared lists are everyone's; someone's to-dos are theirs and the grown-ups' (but
// not someone else's own list: see othersOwnList), and whoever its owner shared it with.
func canSeeList(me *Member, l List) bool {
	return len(l.Who) == 0 || actsForFamily(me) || me.ID == "admin" || strings.HasPrefix(me.ID, "agent:") || containsStr(l.Who, me.ID) || shareGrant(me, l) != ""
}

// sharedWithHouse: what a family display (a TV, a kitchen tablet) shows. Only things for
// the whole family: nobody tagged, Everyone (every person in the family tagged), or the
// display itself. A list, chore or routine for one person stays on their own devices.
func sharedWithHouse(display *Member, who []string, members []Member) bool {
	if len(who) == 0 || containsStr(who, display.ID) || containsStr(who, "everyone") {
		return true
	}
	people := 0
	for _, m := range members {
		if m.Display || m.role() == RoleDependent {
			continue
		}
		people++
		if !containsStr(who, m.ID) {
			return false
		}
	}
	return people > 0
}

func containsStr(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

func (s *Server) visibleList(w http.ResponseWriter, r *http.Request, me *Member) (List, bool) {
	if _, ok := adminModeFor(w, r, me); !ok { // refused out loud if not an admin
		return List{}, false
	}
	members := s.store.Members()
	l, err := s.lists.get(r.PathValue("id"), members)
	all := s.lists.all(members)
	if err != nil || !canSeeList(me, l) || s.othersOwnList(me, l, all) || (me.Display && !sharedWithHouse(me, l.Who, members)) {
		// Someone else's own list isn't there for you, unless it's a child's and you're an admin
		// in Admin Mode, or its owner shared it with you. A family display has only the family's.
		writeError(w, http.StatusNotFound, "no such list")
		return List{}, false
	}
	s.shareView(me, &l, all)
	return l, true
}

// Admin Mode: an admin sees and manages everyone's own things (labelled by person) only when
// they ask for it, so their usual view is their own, like anyone's. Clients ask with the
// X-Admin-Mode: 1 header (or ?adminMode=1). Asked for by someone who isn't an admin, it's
// refused, never quietly ignored. Without it nothing changes for anyone else.
func adminModeAsked(r *http.Request) bool {
	return r.Header.Get("X-Admin-Mode") == "1" || r.URL.Query().Get("adminMode") == "1"
}

// adminModeFor: whether this request is in Admin Mode; ok is false (and the error written) if
// someone who isn't an admin asked for it.
func adminModeFor(w http.ResponseWriter, r *http.Request, me *Member) (on, ok bool) {
	if !adminModeAsked(r) {
		return false, true
	}
	if !isFamilyAdmin(me) {
		writeError(w, http.StatusForbidden, "Admin Mode is only for admins")
		return false, false
	}
	return true, true
}

// othersOwnList: l is someone else's own To-Do list (a child's, a partner's), which isn't
// anyone else's to see or change: not other grown-ups'. An admin in Admin Mode (and the main
// admin's console login, and AI agents' keys, which an admin makes) reach a child's, but never
// another grown-up's (see adminReaches). Whoever made it (a parent who started a child's list,
// before 0.79) still has it. Lists shared with several people, or with nobody named, aren't
// anyone's own.
func (s *Server) othersOwnList(me *Member, l List, all []List) bool {
	return s.othersOwnListUnshared(me, l, all) && shareGrant(me, l) == ""
}

// othersOwnListUnshared is othersOwnList before any share its owner made (see sharing.go).
func (s *Server) othersOwnListUnshared(me *Member, l List, all []List) bool {
	if me == nil || len(l.Who) != 1 || containsStr(l.Who, me.ID) || (l.By != "" && l.By == me.ID) || personalOf(all, l.Who[0]) != l.ID {
		return false
	}
	if actingAdmin(me) || strings.HasPrefix(me.ID, "agent:") {
		owner, ok := s.store.MemberByID(l.Who[0])
		return !ok || !adminReaches(me, owner)
	}
	return true
}

// hasOwnList: people who get a To-Do list of their own (not a family display, someone who
// doesn't use the app, the main admin's console or an AI agent).
func hasOwnList(m *Member) bool {
	return m != nil && !m.Display && m.role() != RoleDependent && m.ID != "admin" && !strings.HasPrefix(m.ID, "agent:")
}

// personalOf is the id of someone's own To-Do list: a to-dos list for them alone (the first,
// by title). Lists made before 0.79 count, so nobody gets a second one.
func personalOf(all []List, memberID string) string {
	for _, l := range all {
		if l.Kind == "todos" && len(l.Who) == 1 && l.Who[0] == memberID {
			return l.ID
		}
	}
	return ""
}

var personalMu sync.Mutex

// personalList is someone's own To-Do list, made (as theirs, named after them) if they have none.
func (s *Server) personalList(m *Member) (List, error) {
	if s.lists == nil || !hasOwnList(m) {
		return List{}, errNoList
	}
	personalMu.Lock()
	defer personalMu.Unlock()
	members := s.store.Members()
	if id := personalOf(s.lists.all(members), m.ID); id != "" {
		return s.lists.get(id, members)
	}
	return s.lists.create(m.Name, "todos", []string{m.ID}, members, m.ID)
}

// GET /api/lists
func (s *Server) handleLists(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.listsSetup(w, me) {
		return
	}
	out := []List{}
	pins := map[string]bool{}
	if me != nil {
		for _, id := range s.store.ListPins(me.ID) {
			pins[id] = true
		}
	}
	if hasOwnList(me) {
		if _, err := s.personalList(me); err != nil {
			log.Printf("lists: own list for %s: %v", me.ID, err)
		}
	}
	adminMode, ok := adminModeFor(w, r, me)
	if !ok {
		return
	}
	members := s.store.Members()
	all := s.lists.all(members)
	personal := map[string]bool{}
	for _, m := range members {
		if id := personalOf(all, m.ID); id != "" {
			personal[id] = true
		}
	}
	for _, l := range all {
		l.Personal = personal[l.ID]
		if canSeeList(me, l) && (me == nil || !me.Display || sharedWithHouse(me, l.Who, members)) && !s.othersOwnList(me, l, all) { // Admin Mode is in othersOwnList
			l.Pinned = pins[l.ID]
			s.shareView(me, &l, all)
			s.markDeletable(me, &l)
			out = append(out, l)
		}
	}
	// Pinned lists first, in their usual order.
	sort.SliceStable(out, func(i, j int) bool { return out[i].Pinned && !out[j].Pinned })
	level := s.listsLevel(me)
	writeJSON(w, http.StatusOK, map[string]any{"lists": out, "level": level, "adminMode": adminMode, "canAdminMode": isFamilyAdmin(me) && hasOwnList(me),
		"canEdit": isAdult(me) || levelAtLeast(level, LevelFull), "canAdd": isAdult(me) || levelAtLeast(level, LevelAdd)})
}

// PUT /api/lists/{id}/pin {pinned}: pins a list to the top for this person only.
func (s *Server) handlePinList(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.listsSetup(w, me) {
		return
	}
	l, ok := s.visibleList(w, r, me)
	if !ok {
		return
	}
	var body struct {
		Pinned bool `json:"pinned"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if me == nil || me.Display {
		writeError(w, http.StatusForbidden, "pins belong to a person")
		return
	}
	if err := s.store.SetListPinned(me.ID, l.ID, body.Pinned); err != nil {
		log.Printf("pin list: %s: %v", me.ID, err)
		writeError(w, http.StatusInternalServerError, "couldn't save")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"pinned": body.Pinned})
}

// markDeletable says, on a list and its items, which the person asking may delete.
func (s *Server) markDeletable(me *Member, l *List) {
	owner := s.listOwner(*l)
	l.CanDelete = l.Access == "" && mayDeleteOwn(me, l.By, owner)
	items := (isAdult(me) || levelAtLeast(s.listsLevel(me), LevelAdd)) && l.Access != "view"
	for i := range l.Items {
		l.Items[i].CanDelete = items && mayDeleteOwn(me, l.Items[i].By, owner)
	}
}

func (s *Server) writeList(w http.ResponseWriter, me *Member, l List) {
	s.shareView(me, &l, s.lists.all(s.store.Members()))
	s.markDeletable(me, &l)
	writeJSON(w, http.StatusOK, l)
}

// POST /api/lists {title, kind, who}
func (s *Server) handleCreateList(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.listsSetup(w, me) {
		return
	}
	var body struct {
		Title string   `json:"title"`
		Kind  string   `json:"kind"`
		Who   []string `json:"who"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	title := strings.TrimSpace(body.Title)
	if title == "" || utf8.RuneCountInString(title) > 60 {
		writeError(w, http.StatusBadRequest, "a list needs a name (60 characters at most)")
		return
	}
	if body.Kind != "todos" {
		body.Kind = "list"
	}
	level := s.listsLevel(me)
	if !isAdult(me) && !levelAtLeast(level, LevelFull) {
		// A child may make their own to-do list, with "add".
		if !levelAtLeast(level, LevelAdd) || body.Kind != "todos" {
			writeError(w, http.StatusForbidden, "ask a grown-up to make that list")
			return
		}
		body.Who = []string{me.ID}
	}
	l, err := s.lists.create(title, body.Kind, body.Who, s.store.Members(), me.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save the list")
		return
	}
	s.writeList(w, me, l)
}

// DELETE /api/lists/{id}: archived (the note stays in the vault).
func (s *Server) handleArchiveList(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.listsSetup(w, me) {
		return
	}
	l, ok := s.visibleList(w, r, me)
	if !ok {
		return
	}
	if l.Access != "" || !mayDeleteOwn(me, l.By, s.listOwner(l)) {
		writeError(w, http.StatusForbidden, cantDeleteWhy(l.By, s.nameOf(l.By)))
		return
	}
	if err := s.lists.archive(l.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/lists/{id}/items {text, who?, due?, section?}
func (s *Server) handleAddItem(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.listsSetup(w, me) {
		return
	}
	l, ok := s.visibleList(w, r, me)
	if !ok {
		return
	}
	if !isAdult(me) && !levelAtLeast(s.listsLevel(me), LevelAdd) {
		writeError(w, http.StatusForbidden, "you can tick things off, but not add them")
		return
	}
	if !sharedMayChange(w, l) {
		return
	}
	var body struct {
		Text    string `json:"text"`
		Who     string `json:"who"`
		Due     string `json:"due"`
		Section string `json:"section"`
		Fence   string `json:"fence"`
		// FenceLeave: remind on leaving the fence, not arriving.
		FenceLeave bool `json:"fenceLeave"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	text := strings.Join(strings.Fields(body.Text), " ")
	if text == "" || utf8.RuneCountInString(text) > 200 {
		writeError(w, http.StatusBadRequest, "an item is 1 to 200 characters")
		return
	}
	if body.Due != "" && !dateRe.MatchString(body.Due) {
		writeError(w, http.StatusBadRequest, "due is a date: YYYY-MM-DD")
		return
	}
	got, err := s.lists.addItemBy(l.ID, text, body.Who, body.Due, strings.TrimSpace(body.Section), body.Fence, me.ID, s.store.Members(), body.FenceLeave)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save")
		return
	}
	s.writeList(w, me, got)
}

// PATCH /api/lists/{id}/items/{item} {done}, {fence}, or {text, who, due, fence} to change it; DELETE removes it.
func (s *Server) handleTickItem(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.listsSetup(w, me) {
		return
	}
	l, ok := s.visibleList(w, r, me)
	if !ok {
		return
	}
	var body struct {
		Done  bool    `json:"done"`
		Fence *string `json:"fence"`
		Leave *bool   `json:"fenceLeave"`
		Text  *string `json:"text"`
		Who   *string `json:"who"`
		Due   *string `json:"due"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if !sharedMayChange(w, l) { // seeing it isn't ticking it
		return
	}
	if body.Who != nil && l.Access != "" {
		writeError(w, http.StatusForbidden, "only "+s.nameOf(l.Who[0])+" gives things on their own list to someone")
		return
	}
	var got List
	var err error
	if body.Text != nil || body.Who != nil || body.Due != nil {
		// Changing the item itself.
		if !isAdult(me) && !levelAtLeast(s.listsLevel(me), LevelAdd) {
			writeError(w, http.StatusForbidden, "you can tick things off, but not change them")
			return
		}
		if body.Text != nil {
			t := strings.Join(strings.Fields(*body.Text), " ")
			if t == "" || utf8.RuneCountInString(t) > 200 {
				writeError(w, http.StatusBadRequest, "an item is 1 to 200 characters")
				return
			}
			body.Text = &t
		}
		if body.Due != nil && *body.Due != "" && !dateRe.MatchString(*body.Due) {
			writeError(w, http.StatusBadRequest, "due is a date: YYYY-MM-DD")
			return
		}
		got, err = s.lists.setItem(l.ID, r.PathValue("item"), body.Text, body.Who, body.Due, body.Fence, s.store.Members(), body.Leave)
	} else if body.Fence != nil {
		if !isAdult(me) && !levelAtLeast(s.listsLevel(me), LevelAdd) {
			writeError(w, http.StatusForbidden, "you can tick things off, but not change them")
			return
		}
		got, err = s.lists.setFence(l.ID, r.PathValue("item"), *body.Fence, s.store.Members(), body.Leave != nil && *body.Leave)
	} else {
		got, err = s.lists.setDone(l.ID, r.PathValue("item"), body.Done, s.store.Members())
	}
	if errors.Is(err, errNoItem) {
		writeError(w, http.StatusNotFound, "that item isn't there any more")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save")
		return
	}
	s.writeList(w, me, got)
}

func (s *Server) handleRemoveItem(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.listsSetup(w, me) {
		return
	}
	l, ok := s.visibleList(w, r, me)
	if !ok {
		return
	}
	if !isAdult(me) && !levelAtLeast(s.listsLevel(me), LevelAdd) {
		writeError(w, http.StatusForbidden, "ask a grown-up")
		return
	}
	if !sharedMayChange(w, l) {
		return
	}
	owner := s.listOwner(l)
	var who string
	got, err := s.lists.removeItem(l.ID, r.PathValue("item"), s.store.Members(), func(it ListItem) bool { who = it.By; return mayDeleteOwn(me, it.By, owner) })
	if errors.Is(err, errNoItem) {
		writeError(w, http.StatusNotFound, "that item isn't there any more")
		return
	}
	if errors.Is(err, errCantDelete) {
		writeError(w, http.StatusForbidden, cantDeleteWhy(who, s.nameOf(who)))
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save")
		return
	}
	s.writeList(w, me, got)
}

// POST /api/lists/{id}/clear: remove the ticked items.
func (s *Server) handleClearList(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.listsSetup(w, me) {
		return
	}
	l, ok := s.visibleList(w, r, me)
	if !ok {
		return
	}
	if !isAdult(me) && !levelAtLeast(s.listsLevel(me), LevelAdd) {
		writeError(w, http.StatusForbidden, "ask a grown-up")
		return
	}
	if !sharedMayChange(w, l) {
		return
	}
	// Only the ticked items this person may delete: someone else's stay, ticked, for them or an admin.
	owner := s.listOwner(l)
	got, err := s.lists.clearDone(l.ID, s.store.Members(), func(it ListItem) bool { return mayDeleteOwn(me, it.By, owner) })
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save")
		return
	}
	s.writeList(w, me, got)
}
