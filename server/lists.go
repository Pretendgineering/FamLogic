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
	neturl "net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

var errNoList = errors.New("no such list")

type ListItem struct {
	ID   string `json:"id"`
	Text string `json:"text"` // without the @who, 📅 and ✅ marks
	Done bool   `json:"done"`
	Who  string `json:"who,omitempty"` // member id, from @Name
	Due  string `json:"due,omitempty"`
	// Starts: not before this day (🛫 YYYY-MM-DD, as Obsidian's Tasks plugin writes it). Until
	// then it's NotYet: left out of what's to do now, and its fence reminder doesn't go off.
	Starts string `json:"starts,omitempty"`
	NotYet bool   `json:"notYet,omitempty"`
	// Its other starts and ends (task_conditions.go): a time on its start day (StartTime,
	// HH:MM), on arriving somewhere (StartArrive; started once someone has), at a time
	// (EndsAt, YYYY-MM-DD or YYYY-MM-DD HH:MM) or on leaving somewhere (EndLeave). Ended:
	// why it ended without being done (not done, and out of what's to do now: NotYet).
	StartTime   string `json:"startTime,omitempty"`
	StartArrive string `json:"startArrive,omitempty"`
	EndsAt      string `json:"endsAt,omitempty"`
	EndLeave    string `json:"endLeave,omitempty"`
	Ended       string `json:"ended,omitempty"`
	started     bool
	// After: the items on this list it waits for; Waiting: one of them isn't done yet, so this
	// is NotYet (waits.go). mark and afterMarks are how the note says so; notStarted: it's
	// NotYet for a reason of its own.
	After      []string `json:"after,omitempty"`
	Waiting    bool     `json:"waiting,omitempty"`
	mark       string
	afterMarks []string
	notStarted bool
	DoneOn     string `json:"doneOn,omitempty"`
	Section    string `json:"section,omitempty"`
	Emoji      string `json:"emoji,omitempty"` // routines: the item's picture (see routine_icons.go)
	// Fence: a fence's name (📍 Name in the note). Arriving there while it's not done sends a reminder.
	Fence string `json:"fence,omitempty"`
	// FenceLeave: the reminder is for leaving the fence (🚪 Name), not arriving (📍 Name).
	FenceLeave bool `json:"fenceLeave,omitempty"`
	// By: who added it ("" before 0.79 or written by hand); CanDelete: the person asking may delete it.
	By        string `json:"-"`
	CanDelete bool   `json:"canDelete,omitempty"`
	// URL: a link that goes with it (🔗 https://… in the note), opened by tapping it, not the box.
	URL string `json:"url,omitempty"`
	// Points: earned for doing it (⭐ 5), once: Earner (%%pts:<id>%%) is who got them, so ticking
	// it again doesn't pay twice, and taking the tick back takes them back from the same person.
	Points int    `json:"points,omitempty"`
	Earner string `json:"-"`
	// DoneBy: a routine shared by several people: who has done this step this time round
	// (%%done:<id>,<id>%% in the note). The step is ticked once everyone it's for has.
	DoneBy []string `json:"doneBy,omitempty"`
	// Missed: a routine's step that wasn't done last time it was on (%%missed%%; on one shared
	// by several people, %%missed:<id>,…%% says whose), shown with a small sign.
	Missed   bool     `json:"missed,omitempty"`
	MissedBy []string `json:"-"`
}

type List struct {
	ID    string   `json:"id"`
	Title string   `json:"title"`
	Kind  string   `json:"kind"` // list or todos
	Who   []string `json:"who"`  // member ids; empty = everyone's
	// Lost: names in who that aren't anyone in the family any more. They still narrow who sees
	// it, so a list for someone who left never becomes everyone's.
	Lost []string `json:"lostWho,omitempty"`
	When string   `json:"when,omitempty"` // a time of day it matters
	// Routines: when it comes round (HH:MM) and on which days (mon…sun; none: every day).
	Starts string   `json:"starts,omitempty"`
	Days   []string `json:"days,omitempty"`
	// Routines: when it stops being on by itself (HH:MM); "" = when the next one starts.
	Ends string `json:"ends,omitempty"`
	// Routines: on all day on its days (all_day), from when the family's day starts until it ends.
	AllDay bool `json:"allDay,omitempty"`
	// Routines: switched off (kept in the bank, not coming round on its own).
	Paused bool `json:"paused,omitempty"`
	// Routines' other starts and ends (see routine_conditions.go): on only once someone is at one
	// of StartArrive's places; ends for them when they leave one of EndLeave's, or (EndDone)
	// once they've done every step. Ended: today's ends, person id → why, in words.
	StartArrive []string          `json:"startArrive,omitempty"`
	EndLeave    []string          `json:"endLeave,omitempty"`
	EndDone     bool              `json:"endDone,omitempty"`
	Ended       map[string]string `json:"ended,omitempty"`
	Pinned      bool              `json:"pinned,omitempty"` // pinned by the person asking
	Items       []ListItem        `json:"items"`
	// Refs: plain bullet lines ("- the code is 4412"), kept with the list for reference and never
	// ticked: not steps, not counted, no points. Their ids start with r.
	Refs []ListRef `json:"refs,omitempty"`
	File string    `json:"file"`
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
	// Points: a bonus for finishing the whole list (front matter points), paid once: BonusTo
	// (points_to) is who got it, cleared (and the points taken back) if the list is reopened.
	Points  int    `json:"points,omitempty"`
	BonusTo string `json:"-"`
	// Each: a list for several people that each of them does (front matter each: true): one
	// list, kept up to date for all of them, and each person's own ticks (see list_each.go).
	Each bool `json:"each,omitempty"`
	// A list (not a routine) can wait to start until someone it's for arrives at one of
	// StartArrive's places (see list_start.go): until then it's Waiting, and its items are
	// NotYet. Started: the day it started (front matter started), kept so it starts once.
	Started string `json:"started,omitempty"`
	Waiting bool   `json:"waiting,omitempty"`
	// A list (not a routine) ends at Ends (YYYY-MM-DD or YYYY-MM-DD HH:MM; a routine's Ends is
	// HH:MM) or when someone it's for leaves one of EndLeave's places (task_conditions.go):
	// EndedWhy says why (front matter ended), and its items not done end with it.
	EndedWhy string `json:"endedWhy,omitempty"`
	// A list (not a routine) can reset itself (list_resets.go): Resets says how often, or "done"
	// for once it's all done; ResetsOn is the next day it will.
	Resets   string `json:"resets,omitempty"`
	ResetsOn string `json:"resetsOn,omitempty"`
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
	// refLineRe: a plain bullet, not a task line (no [ ] box).
	refLineRe   = regexp.MustCompile(`^(\s*)[-*+] (.*\S.*)$`)
	dueMarkRe   = regexp.MustCompile(`\s*📅\s*(\d{4}-\d{2}-\d{2})`)
	startMarkRe = regexp.MustCompile(`\s*🛫\s*(\d{4}-\d{2}-\d{2})(?:\s+(\d{2}:\d{2})\b)?`)
	doneMarkRe  = regexp.MustCompile(`\s*✅\s*(\d{4}-\d{2}-\d{2})`)
	// 📍 Grocery_store: a fence, spaces written as underscores (like @who).
	fenceMarkRe = regexp.MustCompile(`\s*(📍|🚪)\s*(\S+)`) // 📍 on arriving, 🚪 on leaving
	whoMarkRe   = regexp.MustCompile(`\s@([\p{L}\p{N}_\-]+)`)
	// byMarkRe: who added an item, as an Obsidian comment (hidden when the note is read):
	// %%by:<member id>%%. Only for deciding who may delete it (see deletes.go).
	byMarkRe = regexp.MustCompile(`\s*%%by:([^%\s]+)%%`)
	// 🔗 https://…: a link; ⭐ 5: points for doing it; %%pts:<member id>%%: who earned them.
	linkMarkRe   = regexp.MustCompile(`\s*🔗\s*(https?://\S+)`)
	pointsMarkRe = regexp.MustCompile(`\s*⭐\s*(\d{1,4})\b`)
	earnMarkRe   = regexp.MustCompile(`\s*%%pts:([^%\s]+)%%`)
	doneByMarkRe = regexp.MustCompile(`\s*%%done:([^%\s]*)%%`)
	missedMarkRe = regexp.MustCompile(`\s*%%missed(?::([^%\s]*))?%%`)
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
		} else if nm := strings.TrimSpace(linkName(w)); nm != "" {
			ls.Lost = append(ls.Lost, nm)
		}
	}
	ls.When, _ = n.field("when")
	ls.By, _ = n.field("added_by")
	_, view := n.field("share_view")
	_, edit := n.field("share_edit")
	ls.View, ls.Edit = knownIDs(view, members), knownIDs(edit, members)
	ls.Starts, _ = n.field("starts")
	ls.Ends, _ = n.field("ends")
	if v, _ := n.field("all_day"); v == "true" {
		ls.AllDay = true
	}
	_, ls.Days = n.field("days")
	if p, _ := n.field("paused"); p == "true" {
		ls.Paused = true
	}
	ls.StartArrive, ls.EndLeave = fieldList(n, "start_arrive"), fieldList(n, "end_leave")
	if v, _ := n.field("end_done"); v == "true" {
		ls.EndDone = true
	}
	if p, _ := n.field("points"); p != "" {
		ls.Points, _ = strconv.Atoi(p)
	}
	ls.BonusTo, _ = n.field("points_to")
	if v, _ := n.field("each"); v == "true" {
		ls.Each = true
	}
	section := ""
	seen, seenRef := map[string]int{}, map[string]int{}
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
			if r := refLineRe.FindStringSubmatch(line); r != nil && !strings.HasPrefix(strings.TrimSpace(r[2]), "[") {
				it := parseItem(r[2], members)
				ls.Refs = append(ls.Refs, ListRef{ID: "r" + itemID(r[2], seenRef), Text: it.Text, URL: it.URL, Section: section})
			}
			continue
		}
		it := parseItem(m[3], members)
		it.Done = m[2] != " "
		it.settleNotYet(time.Now())
		it.Section = section
		it.ID = itemID(m[3], seen)
		ls.Items = append(ls.Items, it)
	}
	if t := noteTitle(n); t != "" {
		ls.Title = t
	}
	if kind != "routine" {
		ls.EndedWhy, _ = n.field("ended")
		if v, _ := n.field("resets"); v == resetsDone || v != "" && validEvery(v) {
			ls.Resets = v
			ls.ResetsOn, _ = n.field("resets_on")
		}
		if ls.EndedWhy != "" {
			for i := range ls.Items {
				if !ls.Items[i].Done && ls.Items[i].Ended == "" {
					ls.Items[i].Ended, ls.Items[i].NotYet = ls.EndedWhy, true // it ended with its list
				}
			}
		}
	}
	if kind != "routine" && len(ls.StartArrive) > 0 {
		ls.Started, _ = n.field("started")
		if ls.Waiting = ls.Started == ""; ls.Waiting {
			for i := range ls.Items {
				ls.Items[i].NotYet = true // out of what's to do now, and no place reminders yet
			}
		}
	}
	if kind != "routine" {
		settleWaits(ls.Items)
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
	if m := earnMarkRe.FindStringSubmatch(text); m != nil {
		it.Earner = m[1]
		text = earnMarkRe.ReplaceAllString(text, "")
	}
	if m := doneByMarkRe.FindStringSubmatch(text); m != nil {
		for _, id := range strings.Split(m[1], ",") {
			if id != "" {
				it.DoneBy = append(it.DoneBy, id)
			}
		}
		text = doneByMarkRe.ReplaceAllString(text, "")
	}
	if m := missedMarkRe.FindStringSubmatch(text); m != nil {
		it.Missed = true
		for _, id := range strings.Split(m[1], ",") {
			if id != "" {
				it.MissedBy = append(it.MissedBy, id)
			}
		}
		text = missedMarkRe.ReplaceAllString(text, "")
	}
	if m := linkMarkRe.FindStringSubmatch(text); m != nil {
		it.URL = m[1]
		text = linkMarkRe.ReplaceAllString(text, "")
	}
	if m := pointsMarkRe.FindStringSubmatch(text); m != nil {
		it.Points, _ = strconv.Atoi(m[1])
		text = pointsMarkRe.ReplaceAllString(text, "")
	}
	if m := doneMarkRe.FindStringSubmatch(text); m != nil {
		it.DoneOn = m[1]
		text = doneMarkRe.ReplaceAllString(text, "")
	}
	if m := dueMarkRe.FindStringSubmatch(text); m != nil {
		it.Due = m[1]
		text = dueMarkRe.ReplaceAllString(text, "")
	}
	if m := startMarkRe.FindStringSubmatch(text); m != nil {
		it.Starts, it.StartTime = m[1], m[2]
		it.NotYet = m[1] > today()
		text = startMarkRe.ReplaceAllString(text, "")
	}
	text = parseWaits(&it, parseConds(&it, text))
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
	raw = endedMarkRe.ReplaceAllString(startedMarkRe.ReplaceAllString(raw, ""), "") // how it stands isn't what it is
	raw = afterMarkRe.ReplaceAllString(idMarkRe.ReplaceAllString(raw, ""), "")      // nor is what waits for what
	key := strings.TrimSpace(missedMarkRe.ReplaceAllString(doneByMarkRe.ReplaceAllString(earnMarkRe.ReplaceAllString(doneMarkRe.ReplaceAllString(raw, ""), ""), ""), ""))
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

// ListRef: a plain bullet line on a list (see List.Refs).
type ListRef struct {
	ID      string `json:"id"`
	Text    string `json:"text"`
	URL     string `json:"url,omitempty"`
	Section string `json:"section,omitempty"`
}

// refLineOf finds the line of a reference line's id.
func refLineOf(lines []string, id string) int {
	seen := map[string]int{}
	for i, line := range lines {
		if taskLineRe.MatchString(line) {
			continue
		}
		if r := refLineRe.FindStringSubmatch(line); r != nil && !strings.HasPrefix(strings.TrimSpace(r[2]), "[") && "r"+itemID(r[2], seen) == id {
			return i
		}
	}
	return -1
}

// setRef changes a reference line's words (and link), keeping who added it; with text nil it
// removes it, if may says yes to who added it (errCantDelete if not), as for an item.
func (l *lists) setRef(id, ref string, text *string, url string, members []Member, may func(by string) bool) (List, error) {
	return l.edit(id, members, func(lines []string) ([]string, error) {
		i := refLineOf(lines, ref)
		if i < 0 {
			return nil, errNoItem
		}
		by := ""
		if b := byMarkRe.FindStringSubmatch(lines[i]); b != nil {
			by = b[1]
		}
		if text == nil {
			if !may(by) {
				return nil, errCantDelete
			}
			return append(lines[:i], lines[i+1:]...), nil
		}
		indent := refLineRe.FindStringSubmatch(lines[i])[1]
		lines[i] = withBy(indent+"- "+strings.TrimSpace(*text)+itemExtras(url, 0), by)
		return lines, nil
	})
}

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

// itemExtras: an item's link and points, after its other marks.
// startMark writes an item's start day (see ListItem.Starts).
func startMark(starts string, at ...string) string {
	if starts == "" {
		return ""
	}
	if len(at) > 0 && at[0] != "" {
		return " 🛫 " + starts + " " + at[0]
	}
	return " 🛫 " + starts
}

func itemExtras(url string, points int) string {
	s := ""
	if url != "" {
		s += " 🔗 " + url
	}
	if points > 0 {
		s += " ⭐ " + strconv.Itoa(points)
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
	return l.addItemWith(id, text, whoID, due, section, fence, by, "", 0, members, leave...)
}

// addItemWith adds an item with a link and points too.
func (l *lists) addItemWith(id, text, whoID, due, section, fence, by, url string, points int, members []Member, leave ...bool) (List, error) {
	return l.addItemStarting(id, text, whoID, due, "", section, fence, by, url, points, members, leave...)
}

// addItemStarting is addItemWith for an item that starts on a day (see ListItem.Starts).
func (l *lists) addItemStarting(id, text, whoID, due, starts, section, fence, by, url string, points int, members []Member, leave ...bool) (List, error) {
	return l.addLine(id, withBy(itemLine(text, whoID, due, fence, members, leave...)+startMark(starts)+itemExtras(url, points), by), section, members)
}

// addRef adds a plain reference line (see List.Refs).
func (l *lists) addRef(id, text, section, url, by string, members []Member) (List, error) {
	return l.addLine(id, withBy("- "+strings.TrimSpace(text)+itemExtras(url, 0), by), section, members)
}

// addLine puts a line at the end of its section (made if need be), or of the note.
func (l *lists) addLine(id, line, section string, members []Member) (List, error) {
	return l.edit(id, members, func(lines []string) ([]string, error) {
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
	got, _, err := l.setDoneFor(id, item, done, "", members)
	return got, err
}

// pointsChange: what a tick did to points. To got Points for it; From had them taken back.
type pointsChange struct {
	To, From string
	Points   int
}

// setDoneFor ticks an item (or takes the tick back). Ticking one with points that isn't done yet
// pays them to earner (if any) and notes who, in the same write; taking the tick back takes them
// back from whoever got them. Already done (or not) changes nothing, so nothing is paid twice.
func (l *lists) setDoneFor(id, item string, done bool, earner string, members []Member) (List, pointsChange, error) {
	var pc pointsChange
	got, err := l.edit(id, members, func(lines []string) ([]string, error) {
		i := lineOf(lines, item)
		if i < 0 {
			return nil, errNoItem
		}
		m := taskLineRe.FindStringSubmatch(lines[i])
		cur := parseItem(m[3], members)
		was := m[2] != " "
		// (Ticking or unticking the whole step clears each person's own ticks on a shared routine.)
		text := strings.TrimSpace(doneByMarkRe.ReplaceAllString(earnMarkRe.ReplaceAllString(byMarkRe.ReplaceAllString(doneMarkRe.ReplaceAllString(m[3], ""), ""), ""), ""))
		if done {
			text = strings.TrimSpace(endedMarkRe.ReplaceAllString(text, "")) // done after all: no longer ended
		}
		switch {
		case done && was:
			return lines, nil // already done: as it is
		case done:
			ln := m[1] + "- [x] " + text + " ✅ " + today()
			if cur.Points > 0 && earner != "" {
				ln += " %%pts:" + earner + "%%"
				pc = pointsChange{To: earner, Points: cur.Points}
			}
			lines[i] = withBy(ln, cur.By)
		default:
			if was && cur.Earner != "" && cur.Points > 0 {
				pc = pointsChange{From: cur.Earner, Points: cur.Points}
			}
			lines[i] = withBy(m[1]+"- [ ] "+text, cur.By)
		}
		return lines, nil
	})
	return got, pc, err
}

// settleBonus pays a list's bonus to earner when every item is done and nobody has had it, and
// takes it back (from whoever had it) when it's no longer all done.
func (l *lists) settleBonus(id, earner string, members []Member) (pointsChange, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	n, kind, err := l.find(id)
	if err != nil {
		return pointsChange{}, err
	}
	ls := l.parse(n, id, kind, members)
	all := len(ls.Items) > 0
	for _, it := range ls.Items {
		all = all && it.Done
	}
	switch {
	case all && ls.Points > 0 && ls.BonusTo == "" && earner != "":
		return pointsChange{To: earner, Points: ls.Points}, noteWriteFront(n, [][2]string{{"points_to", earner}})
	case !all && ls.BonusTo != "":
		return pointsChange{From: ls.BonusTo, Points: ls.Points}, noteWriteFront(n, [][2]string{{"points_to", ""}})
	}
	return pointsChange{}, nil
}

// setPoints sets a list's finishing bonus (0: none).
func (l *lists) setPoints(id string, points int, members []Member) (List, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	n, kind, err := l.find(id)
	if err != nil {
		return List{}, err
	}
	v := ""
	if points > 0 {
		v = strconv.Itoa(points)
	}
	if err := noteWriteFront(n, [][2]string{{"points", v}}); err != nil {
		return List{}, err
	}
	n, kind, err = l.find(id)
	if err != nil {
		return List{}, err
	}
	return l.parse(n, id, kind, members), nil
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
	return l.setItemFull(id, item, itemChange{Text: text, Who: whoID, Due: due, Fence: fence, Leave: append(leave, nil)[0]}, members)
}

// itemChange: what to change on an item (nil: keep it).
type itemChange struct {
	Text, Who, Due, Fence, URL *string
	Starts                     *string
	// Its other starts and ends (task_conditions.go); changing one starts its state afresh.
	StartTime, StartArrive, EndsAt, EndLeave *string
	After                                    *[]string // items on this list it waits for (waits.go)
	Leave                                    *bool
	Points                                   *int
}

// setItemFull changes an item, keeping whether it's done (and who earned its points).
func (l *lists) setItemFull(id, item string, c itemChange, members []Member) (List, error) {
	text, whoID, due, fence := c.Text, c.Who, c.Due, c.Fence
	leave := []*bool{c.Leave}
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
		if c.Starts != nil {
			cur.Starts = *c.Starts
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
		if c.URL != nil {
			cur.URL = *c.URL
		}
		if c.Points != nil {
			cur.Points = *c.Points
		}
		if c.StartTime != nil {
			cur.StartTime = *c.StartTime
		}
		if c.StartArrive != nil && *c.StartArrive != cur.StartArrive {
			cur.StartArrive, cur.started = *c.StartArrive, false
		}
		if c.EndsAt != nil && *c.EndsAt != cur.EndsAt {
			cur.EndsAt, cur.Ended = *c.EndsAt, ""
		}
		if c.EndLeave != nil && *c.EndLeave != cur.EndLeave {
			cur.EndLeave, cur.Ended = *c.EndLeave, ""
		}
		if cur.Starts == "" {
			cur.StartTime = ""
		}
		if c.After != nil {
			marks, err := marksFor(lines, *c.After)
			if err != nil {
				return nil, err
			}
			cur.afterMarks = marks
		}
		ln := m[1] + itemLine(cur.Text, cur.Who, cur.Due, cur.Fence, members, cur.FenceLeave) + startMark(cur.Starts, cur.StartTime) + itemExtras(cur.URL, cur.Points) + condMarks(cur) + waitMarks(cur)
		if m[2] != " " {
			ln = strings.Replace(ln, "- [ ] ", "- [x] ", 1)
			if cur.DoneOn != "" {
				ln += " ✅ " + cur.DoneOn
			}
			if cur.Earner != "" {
				ln += " %%pts:" + cur.Earner + "%%"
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

// unarchive brings back a list that was put away.
func (l *lists) unarchive(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	n, _, err := l.find(id)
	if err != nil {
		return err
	}
	return noteWriteFront(n, [][2]string{{"archived", "false"}})
}

// lines is a list's note as it stands, line by line, to put back later (offerLines).
func (l *lists) lines(id string) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	n, _, err := l.find(id)
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimRight(n.body, "\n"), "\n")
}

// textOf: what an item or reference line on l says.
func (ls List) textOf(id string) string {
	for _, it := range ls.Items {
		if it.ID == id {
			return it.Text
		}
	}
	for _, x := range ls.Refs {
		if x.ID == id {
			return x.Text
		}
	}
	return ""
}

// offerLines offers to undo a change to a list's lines, keeping what anyone else does to it since.
func (s *Server) offerLines(w http.ResponseWriter, me *Member, l List, what string, before []string) {
	after := s.lists.lines(l.ID)
	if slices.Equal(before, after) {
		return
	}
	s.offerUndo(w, me, "todos", what, func() error {
		_, err := s.lists.edit(l.ID, s.store.Members(), func(now []string) ([]string, error) { return linesBack(before, after, now) })
		return err
	})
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

func (s *Server) listsSetup(w http.ResponseWriter, me *Member) bool {
	if s.lists == nil {
		writeError(w, http.StatusServiceUnavailable, "lists need the notes vault, which isn't available on this server")
		return false
	}
	if !me.may("todos/view") {
		writeError(w, http.StatusForbidden, "To-Do isn't switched on for you")
		return false
	}
	return true
}

// canSeeList: shared lists are everyone's; someone's to-dos are theirs, whoever may see other
// people's (but not someone else's own list: see othersOwnList), and whoever its owner shared it with.
func canSeeList(me *Member, l List) bool {
	return l.forAnyone() || me.may("todos/view_others") || containsStr(l.Who, me.ID) || shareGrant(me, l) != ""
}

// forAnyone: nobody tagged at all (not even someone who's since left).
func (l List) forAnyone() bool { return len(l.Who) == 0 && len(l.Lost) == 0 }

// audience: who, with lostTag when some tags no longer match anyone, for the checks that treat
// nobody tagged as everyone's.
func (l List) audience() []string { return withLost(l.Who, len(l.Lost) > 0) }

// sharedWithHouse: what a family display (a TV, a kitchen tablet) shows. Only things for
// the whole family: nobody tagged, Everyone (every person in the family tagged), or the
// display itself. A list, chore or routine for one person stays on their own devices.
func sharedWithHouse(display *Member, who []string, members []Member) bool {
	if len(who) == 0 || containsStr(who, display.ID) || containsStr(who, "everyone") {
		return true
	}
	if forTabletKids(display, who, members) { // a kids' tablet: its own children's things too
		return true
	}
	people := 0
	for _, m := range members {
		if !m.inFamily() {
			continue
		}
		people++
		if !containsStr(who, m.ID) {
			return false
		}
	}
	return people > 0
}

// itemStillTo: m still has the to-do to do. Its id changes when it's edited, so its text counts too.
func (s *Server) itemStillTo(m Member, listID, id, text string) bool {
	if s.lists == nil || !s.store.ModuleOn("todos") {
		return false
	}
	l, err := s.lists.get(listID, s.store.Members())
	return err == nil && slices.ContainsFunc(l.Items, func(it ListItem) bool {
		return (it.ID == id || it.Text == text) && !it.Done && (it.Who == "" || it.Who == m.ID)
	})
}

// todosThisMorning: what's due today or before for me: given to me by name, or to nobody in
// particular on a list that's mine or everyone's.
func (s *Server) todosThisMorning(me *Member, now time.Time) []string {
	if s.lists == nil || !me.may("todos/view") {
		return nil
	}
	day := familyDay(now).Format(dayLayout)
	all := s.lists.all(s.store.Members())
	var out []string
	for _, l := range all {
		if !canSeeList(me, l) || s.othersOwnList(me, l, all) {
			continue
		}
		for _, it := range eachFor(l, me).Items {
			mine := it.Who == me.ID || (it.Who == "" && (l.forAnyone() || containsStr(l.Who, me.ID)))
			if mine && !it.Done && it.Ended == "" && it.Due != "" && it.Due <= day && it.Starts <= day {
				out = append(out, lateText(it.Text, it.Due, day))
			}
		}
	}
	return out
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
	if err != nil || !canSeeList(me, l) || s.othersOwnList(me, l, all) || (me.Display && !sharedWithHouse(me, l.audience(), members)) {
		// Someone else's own list isn't there for you, unless it's a child's and you're an admin
		// in Admin Mode, or its owner shared it with you. A family display has only the family's.
		writeError(w, http.StatusNotFound, "no such list")
		return List{}, false
	}
	s.shareView(me, &l, all)
	if me.Display {
		l = displayItems(me, l, members)
		// An item on a family list that's someone's own isn't there for the display either.
		if id := r.PathValue("item"); id != "" && !slices.ContainsFunc(l.Items, func(it ListItem) bool { return it.ID == id }) {
			writeError(w, http.StatusNotFound, "that item isn't there any more")
			return List{}, false
		}
	}
	return l, true
}

// displayItems: what a family display shows of a list it may see: the items for the family,
// not ones tagged to one person (@Sam) unless that's shared with the house the way a whole
// list would be (see sharedWithHouse).
func displayItems(display *Member, l List, members []Member) List {
	keep := make([]ListItem, 0, len(l.Items))
	for _, it := range l.Items {
		if it.Who == "" || sharedWithHouse(display, []string{it.Who}, members) {
			keep = append(keep, it)
		}
	}
	l.Items = keep
	return l
}

// Admin Mode: an admin sees and manages everyone's own things (labelled by person) only when
// they ask for it, so their usual view is their own, like anyone's. Clients ask with the
// X-Admin-Mode: 1 header (or ?adminMode=1). Asked for by someone who isn't an admin, it's
// refused, never quietly ignored; so is asking once it has ended (admin_mode.go). Without it nothing changes for anyone else.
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
	if !me.adminMode && me.ID != "admin" {
		writeError(w, http.StatusForbidden, "Admin Mode isn't on. Switch it on with your password.")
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
		return !ok || !adminReachesPrivate(me, owner)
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
		if canSeeList(me, l) && (me == nil || !me.Display || sharedWithHouse(me, l.audience(), members)) && !s.othersOwnList(me, l, all) { // Admin Mode is in othersOwnList
			l.Pinned = pins[l.ID]
			s.shareView(me, &l, all)
			if me != nil && me.Display {
				l = displayItems(me, l, members)
			}
			s.markDeletable(me, &l)
			out = append(out, eachFor(l, me))
		}
	}
	// Pinned lists first; then the order this person dragged their boxes into.
	var order []string
	if me != nil {
		order = s.store.ListOrder(me.ID)
	}
	sortLists(out, order)
	writeJSON(w, http.StatusOK, map[string]any{"lists": out, "order": order, "level": me.levelWord("todos", "edit_items", "edit_shared"), "adminMode": adminMode, "canAdminMode": isFamilyAdmin(me) && hasOwnList(me),
		"canEdit": me.may("todos/edit_shared"), "canAdd": me.may("todos/edit_items"),
		"canPoints": me.may("todos/set_points")})
}

// sortLists puts pinned lists first, then follows order (a list not in it, such as a new
// one, comes before those that are, in its usual place).
func sortLists(out []List, order []string) {
	at := map[string]int{}
	for i, id := range order {
		at[id] = i + 1
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Pinned != out[j].Pinned {
			return out[i].Pinned
		}
		return at[out[i].ID] < at[out[j].ID]
	})
}

// PUT /api/me/list-order {order: [list ids]}: the order this person keeps their lists in.
func (s *Server) handleListOrder(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.listsSetup(w, me) {
		return
	}
	var body struct {
		Order []string `json:"order"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if me == nil || me.Display {
		writeError(w, http.StatusForbidden, "the order of lists belongs to a person")
		return
	}
	// Keep only lists this person can see, once each: an order never reveals or grants anything.
	seen := map[string]bool{}
	for _, l := range s.lists.all(s.store.Members()) {
		if canSeeList(me, l) {
			seen[l.ID] = true
		}
	}
	keep := []string{}
	for _, id := range body.Order {
		if seen[id] && len(keep) < 500 {
			keep = append(keep, id)
			seen[id] = false
		}
	}
	if err := s.store.SetListOrder(me.ID, keep); err != nil {
		log.Printf("list order: %s: %v", me.ID, err)
		writeError(w, http.StatusInternalServerError, "couldn't save")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"order": keep})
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
	items := me.may("todos/delete_own") && l.Access != "view"
	for i := range l.Items {
		l.Items[i].CanDelete = items && mayDeleteOwn(me, l.Items[i].By, owner)
	}
}

func (s *Server) writeList(w http.ResponseWriter, me *Member, l List) {
	s.shareView(me, &l, s.lists.all(s.store.Members()))
	s.markDeletable(me, &l)
	l = eachFor(l, me)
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
	if !me.may("todos/create_shared") {
		// A child may still be able to make their own to-do list.
		if !me.may("todos/create_own") || body.Kind != "todos" {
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
	s.offerUndo(w, me, "todos", said("Removed", l.Title), func() error { return s.lists.unarchive(l.ID) })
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
	if !me.may("todos/edit_items") {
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
		FenceLeave bool   `json:"fenceLeave"`
		URL        string `json:"url"`
		Points     int    `json:"points"`
		// Ref: a plain line kept for reference, not something to tick.
		Ref bool `json:"ref"`
		// Starts: not before this day (YYYY-MM-DD).
		Starts string `json:"starts"`
		condInput
	}
	if !readJSON(w, r, &body) {
		return
	}
	if msg := s.checkConds(me, &body.condInput); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if msg := checkItemAfter(l, "", body.After); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if body.StartTime != nil && *body.StartTime != "" && body.Starts == "" {
		body.Starts = today() // a start time alone: today
	}
	url, ok := cleanItemURL(body.URL)
	if !ok {
		writeError(w, http.StatusBadRequest, "a link starts with http:// or https:// and has no spaces")
		return
	}
	if !s.pointsOK(w, me, body.Points) {
		return
	}
	text := strings.Join(strings.Fields(body.Text), " ")
	if text == "" || utf8.RuneCountInString(text) > 200 {
		writeError(w, http.StatusBadRequest, "an item is 1 to 200 characters")
		return
	}
	if (body.Due != "" && !dateRe.MatchString(body.Due)) || (body.Starts != "" && !dateRe.MatchString(body.Starts)) {
		writeError(w, http.StatusBadRequest, "due and starts are dates: YYYY-MM-DD")
		return
	}
	if body.Starts != "" && body.Due != "" && body.Starts > body.Due {
		writeError(w, http.StatusBadRequest, "it can't start after it's due")
		return
	}
	var got List
	var err error
	if body.Ref {
		got, err = s.lists.addRef(l.ID, text, strings.TrimSpace(body.Section), url, me.ID, s.store.Members())
	} else {
		got, err = s.lists.addItemStarting(l.ID, text, body.Who, body.Due, body.Starts, strings.TrimSpace(body.Section), body.Fence, me.ID, url, body.Points, s.store.Members(), body.FenceLeave)
		if err == nil && body.any() {
			// Its other starts and ends, on the item just added (the last one with these words).
			for i := len(got.Items) - 1; i >= 0; i-- {
				if it := got.Items[i]; it.Text == text && !it.Done {
					got, err = s.lists.setItemFull(l.ID, it.ID, itemChange{StartTime: body.StartTime, StartArrive: body.StartArrive, EndsAt: body.EndsAt, EndLeave: body.EndLeave, After: body.After}, s.store.Members())
					break
				}
			}
		}
	}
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
		Done   bool    `json:"done"`
		Fence  *string `json:"fence"`
		Leave  *bool   `json:"fenceLeave"`
		Text   *string `json:"text"`
		Who    *string `json:"who"`
		Due    *string `json:"due"`
		Starts *string `json:"starts"`
		URL    *string `json:"url"`
		Points *int    `json:"points"`
		// For: on a list each person does, whose tick (a grown-up or a display ticking for someone).
		For string `json:"for"`
		condInput
	}
	if !readJSON(w, r, &body) {
		return
	}
	if !sharedMayChange(w, l) { // seeing it isn't ticking it
		return
	}
	isTick, before := false, s.lists.lines(l.ID)
	if body.Who != nil && l.Access != "" {
		writeError(w, http.StatusForbidden, "only "+s.nameOf(l.Who[0])+" gives things on their own list to someone")
		return
	}
	var got List
	var err error
	if body.Text != nil || body.Who != nil || body.Due != nil || body.Starts != nil || body.URL != nil || body.Points != nil || body.any() {
		// Changing the item itself.
		if !me.may("todos/edit_items") {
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
		if (body.Due != nil && *body.Due != "" && !dateRe.MatchString(*body.Due)) || (body.Starts != nil && *body.Starts != "" && !dateRe.MatchString(*body.Starts)) {
			writeError(w, http.StatusBadRequest, "due and starts are dates: YYYY-MM-DD")
			return
		}
		if body.URL != nil {
			u, ok := cleanItemURL(*body.URL)
			if !ok {
				writeError(w, http.StatusBadRequest, "a link starts with http:// or https:// and has no spaces")
				return
			}
			body.URL = &u
		}
		if body.Points != nil && !s.pointsOK(w, me, *body.Points) {
			return
		}
		if msg := s.checkConds(me, &body.condInput); msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
		if msg := checkItemAfter(l, r.PathValue("item"), body.After); msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
		if ref := r.PathValue("item"); strings.HasPrefix(ref, "r") {
			// A reference line: its words and link; there's no one, date or points on one.
			if body.Text == nil {
				writeError(w, http.StatusBadRequest, "a line kept for reference has only words and a link")
				return
			}
			url := ""
			if body.URL != nil {
				url = *body.URL
			} else {
				for _, x := range l.Refs {
					if x.ID == ref {
						url = x.URL
					}
				}
			}
			got, err = s.lists.setRef(l.ID, ref, body.Text, url, s.store.Members(), nil)
		} else {
			got, err = s.lists.setItemFull(l.ID, r.PathValue("item"), itemChange{Text: body.Text, Who: body.Who, Due: body.Due, Starts: body.Starts, Fence: body.Fence, Leave: body.Leave, URL: body.URL, Points: body.Points,
				StartTime: body.StartTime, StartArrive: body.StartArrive, EndsAt: body.EndsAt, EndLeave: body.EndLeave, After: body.After}, s.store.Members())
		}
	} else if strings.HasPrefix(r.PathValue("item"), "r") {
		writeError(w, http.StatusBadRequest, "that line is kept for reference; there's nothing to tick")
		return
	} else if body.Fence != nil {
		if !me.may("todos/edit_items") {
			writeError(w, http.StatusForbidden, "you can tick things off, but not change them")
			return
		}
		got, err = s.lists.setFence(l.ID, r.PathValue("item"), *body.Fence, s.store.Members(), body.Leave != nil && *body.Leave)
	} else if !me.may("todos/complete") {
		writeError(w, http.StatusForbidden, "you can look at this list, but not tick things off")
		return
	} else {
		isTick = true
		var it ListItem
		for _, x := range l.Items {
			if x.ID == r.PathValue("item") {
				it = x
			}
		}
		it.ID = r.PathValue("item") // (gone, if it wasn't found)
		person, each, msg := eachPerson(me, l, it, body.For)
		if msg != "" {
			writeError(w, http.StatusForbidden, msg)
			return
		}
		if !each {
			person = ""
		}
		got, err = s.setItemDone(me, l, it, person, body.Done)
		if err == nil && body.Done && !it.Done && !containsStr(it.DoneBy, person) {
			s.offerUndo(w, me, "todos", said("Ticked off", it.Text)+earned(it.Points), func() error {
				_, err := s.setItemDone(me, l, it, person, false)
				return err
			})
		}
	}
	if err == nil && !isTick {
		s.offerLines(w, me, l, said("Changed", l.textOf(r.PathValue("item"))), before)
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

// setItemDone ticks an item or takes the tick back, with its points and the list's bonus. person is
// whose tick it is on a list each person does ("" on any other).
func (s *Server) setItemDone(me *Member, l List, it ListItem, person string, done bool) (got List, err error) {
	members := s.store.Members()
	earner := pointsEarner(me, it.Who, members)
	var pc pointsChange
	if person != "" {
		got, pc, err = s.lists.setDoneByPerson(l.ID, it.ID, person, done, eachPeople(l), members)
	} else {
		got, pc, err = s.lists.setDoneFor(l.ID, it.ID, done, earner, members)
	}
	if err != nil {
		return got, err
	}
	s.payPoints(pc)
	bonusTo := earner // the bonus: whoever the list is for, if one person; else who finished it
	if len(l.Who) == 1 {
		bonusTo = pointsEarner(me, l.Who[0], members)
	}
	if bc, berr := s.lists.settleBonus(l.ID, bonusTo, members); berr == nil && (bc.To != "" || bc.From != "") {
		s.payPoints(bc)
		got, _ = s.lists.get(l.ID, members)
	}
	return got, nil
}

func (s *Server) handleRemoveItem(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.listsSetup(w, me) {
		return
	}
	l, ok := s.visibleList(w, r, me)
	if !ok {
		return
	}
	if !me.may("todos/delete_own") {
		writeError(w, http.StatusForbidden, "ask a grown-up")
		return
	}
	if !sharedMayChange(w, l) {
		return
	}
	before := s.lists.lines(l.ID)
	owner := s.listOwner(l)
	var who string
	var got List
	var err error
	if item := r.PathValue("item"); strings.HasPrefix(item, "r") {
		got, err = s.lists.setRef(l.ID, item, nil, "", s.store.Members(), func(by string) bool { who = by; return mayDeleteOwn(me, by, owner) })
	} else {
		got, err = s.lists.removeItem(l.ID, item, s.store.Members(), func(it ListItem) bool { who = it.By; return mayDeleteOwn(me, it.By, owner) })
	}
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
	s.offerLines(w, me, l, said("Removed", l.textOf(r.PathValue("item"))), before)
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
	if !me.may("todos/delete_own") {
		writeError(w, http.StatusForbidden, "ask a grown-up")
		return
	}
	if !sharedMayChange(w, l) {
		return
	}
	// Only the ticked items this person may delete: someone else's stay, ticked, for them or an admin.
	before := s.lists.lines(l.ID)
	owner := s.listOwner(l)
	got, err := s.lists.clearDone(l.ID, s.store.Members(), func(it ListItem) bool { return mayDeleteOwn(me, it.By, owner) })
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save")
		return
	}
	s.offerLines(w, me, l, "Cleared the ticked items", before)
	s.writeList(w, me, got)
}

// cleanItemURL: an item's link, trimmed ("" for none); ok is false for anything but a plain
// http(s) address.
func cleanItemURL(u string) (string, bool) {
	u = strings.TrimSpace(u)
	if u == "" {
		return "", true
	}
	// No spaces (the note's marks are space-separated) and no %% (the note's hidden comments).
	if len(u) > 500 || strings.ContainsAny(u, " \t\r\n") || strings.Contains(u, "%%") {
		return "", false
	}
	p, err := neturl.Parse(u)
	if err != nil || (p.Scheme != "http" && p.Scheme != "https") || p.Host == "" {
		return "", false
	}
	return u, true
}

// pointsOK: points on a list or item are set as rewards are: by a parent, 0 to 1000.
func (s *Server) pointsOK(w http.ResponseWriter, me *Member, points int) bool {
	if points == 0 {
		return true
	}
	if points < 0 || points > 1000 {
		writeError(w, http.StatusBadRequest, "points are 0 to 1000")
		return false
	}
	if !me.may("todos/set_points") {
		writeError(w, http.StatusForbidden, "only a parent puts points on things")
		return false
	}
	return true
}

// pointsEarner: who gets the points for ticking something: the person it's for, or else the
// person ticking it. Never a family display, the console login or an agent (nobody, then).
func pointsEarner(me *Member, forWho string, members []Member) string {
	id := forWho
	if id == "" || id == "everyone" {
		if me == nil || !hasOwnList(me) {
			return ""
		}
		id = me.ID
	}
	for _, m := range members {
		if m.ID == id && !m.Display && m.role() != RoleDependent {
			return id
		}
	}
	return ""
}

// payPoints applies a points change from a tick.
func (s *Server) payPoints(pc pointsChange) {
	if pc.To != "" && pc.Points > 0 {
		s.store.AddStars(pc.To, pc.Points)
	}
	if pc.From != "" && pc.Points > 0 {
		s.store.AddStars(pc.From, -pc.Points)
	}
}

// PUT /api/lists/{id}/points {points}: a bonus for finishing the whole list (0: none). A parent sets it.
func (s *Server) handleListPoints(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.listsSetup(w, me) {
		return
	}
	l, ok := s.visibleList(w, r, me)
	if !ok {
		return
	}
	var body struct {
		Points int `json:"points"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if !me.may("todos/set_points") {
		writeError(w, http.StatusForbidden, "only a parent puts points on things")
		return
	}
	if !s.pointsOK(w, me, body.Points) {
		return
	}
	got, err := s.lists.setPoints(l.ID, body.Points, s.store.Members())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save")
		return
	}
	s.writeList(w, me, got)
}

// setDoneByPerson ticks a step of a routine shared by several people (forWho) for one of them, or
// takes their tick back. The step itself is ticked once all of them have done it.
// setDoneByPerson ticks an item for one person on a list each person does, and says what
// points that earns or takes back, decided from the item as it is under the list's lock (so a
// tick sent twice at once, as a phone reconnecting can, pays only once).
func (l *lists) setDoneByPerson(id, item, person string, done bool, forWho []string, members []Member) (List, pointsChange, error) {
	var pc pointsChange
	got, err := l.edit(id, members, func(lines []string) ([]string, error) {
		i := lineOf(lines, item)
		if i < 0 {
			return nil, errNoItem
		}
		m := taskLineRe.FindStringSubmatch(lines[i])
		cur := parseItem(m[3], members)
		had := cur.DoneBy
		if m[2] != " " && len(had) == 0 {
			had = forWho // ticked for everyone at once
		}
		pc = eachPoints(ListItem{Points: cur.Points, DoneBy: cur.DoneBy, Done: m[2] != " " && len(cur.DoneBy) == 0}, person, done)
		by := slices.DeleteFunc(slices.Clone(had), func(x string) bool { return x == person || !slices.Contains(forWho, x) })
		if done {
			by = append(by, person)
		}
		all := len(forWho) > 0
		for _, w := range forWho {
			all = all && slices.Contains(by, w)
		}
		text := strings.TrimSpace(doneByMarkRe.ReplaceAllString(byMarkRe.ReplaceAllString(doneMarkRe.ReplaceAllString(m[3], ""), ""), ""))
		ln := m[1] + "- [ ] " + text
		if all {
			ln = m[1] + "- [x] " + text + " ✅ " + today()
		}
		if len(by) > 0 {
			ln += " %%done:" + strings.Join(by, ",") + "%%"
		}
		lines[i] = withBy(ln, cur.By)
		return lines, nil
	})
	if err != nil {
		pc = pointsChange{}
	}
	return got, pc, err
}

// POST /api/lists/{id}/items/{item}/list: "make it a list". A to-do that turned out to be several
// things becomes a list of its own, named after it, for the same people, with its points as the
// new list's bonus (so they can't be paid twice), and comes off the list it was on. Whoever may
// make a list and take the item off may do it.
func (s *Server) handleItemToList(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.listsSetup(w, me) {
		return
	}
	l, ok := s.visibleList(w, r, me)
	if !ok || !sharedMayChange(w, l) {
		return
	}
	var it *ListItem
	for i := range l.Items {
		if l.Items[i].ID == r.PathValue("item") {
			it = &l.Items[i]
		}
	}
	if it == nil {
		writeError(w, http.StatusNotFound, "that item isn't there any more")
		return
	}
	if !mayDeleteOwn(me, it.By, s.listOwner(l)) {
		writeError(w, http.StatusForbidden, cantDeleteWhy(it.By, s.nameOf(it.By)))
		return
	}
	who := l.Who
	if it.Who != "" {
		who = []string{it.Who}
	}
	kind := "list"
	if !me.may("todos/create_shared") {
		if !me.may("todos/create_own") || (len(who) != 1 || who[0] != me.ID) {
			writeError(w, http.StatusForbidden, "ask a grown-up to make that list")
			return
		}
		kind = "todos" // a child's own, as when they make one
	}
	title := it.Text
	if r := []rune(title); len(r) > 60 {
		title = strings.TrimSpace(string(r[:60]))
	}
	members := s.store.Members()
	made, err := s.lists.create(title, kind, who, members, me.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save the list")
		return
	}
	if it.Points > 0 && !it.Done {
		made, _ = s.lists.setPoints(made.ID, it.Points, members)
	}
	from, err := s.lists.removeItem(l.ID, it.ID, members, func(ListItem) bool { return true })
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save")
		return
	}
	s.markDeletable(me, &made)
	s.markDeletable(me, &from)
	writeJSON(w, http.StatusOK, map[string]any{"list": made, "from": from})
}
