package main

// Chores, the chores module. Each chore is a Markdown note in the vault's Chores/
// folder (see wiki/Vault-Guide.md → chore), so people can read and edit chores in
// Obsidian, agents can edit them as text or through the API, and the apps show
// the same thing. The notes are the source of truth: the server reads them on
// each request (a family has dozens, not thousands) and writes them back
// atomically, keeping whatever else people put in them.
//
//	---
//	type: chore
//	famlogic_id: c3f9a1
//	who: ["[[Sam]]"]
//	every: week
//	due: 2026-12-01
//	stars: 2
//	---
//	# Bins out
//
//	Green and black bins to the curb on Sunday evening.
//
//	- [x] 2026-11-24 done by [[Sam]]
//	- [ ] 2026-12-01

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // the family's time zone (TZ) works in the minimal image too
)

// Chore is one chore as the apps see it.
type Chore struct {
	ID       string      `json:"id"`
	Title    string      `json:"title"`
	Who      []string    `json:"who"`             // member ids ([] = anyone)
	Every    string      `json:"every,omitempty"` // "" = once; day, weekdays, week, 2 weeks, month, mon,thu
	Due      string      `json:"due,omitempty"`   // YYYY-MM-DD: the next time it's due
	When     string      `json:"when,omitempty"`  // morning, evening, 16:00...
	Stars    int         `json:"stars,omitempty"`
	Notes    string      `json:"notes,omitempty"`
	Done     []ChoreDone `json:"done"`                 // the latest first
	Finished bool        `json:"finished"`             // a one-off chore that's been done
	File     string      `json:"file"`                 // its note, relative to the vault
	Unknown  []string    `json:"unknownWho,omitempty"` // names in who that aren't anyone in the family
	For      string      `json:"for,omitempty"`        // the thing it looks after: a home, a car, a pet ("Home", "Sienna")
	Source   string      `json:"source,omitempty"`     // the rule that made it ("home:furnace-filter"); "" if made by hand
	// Fence: a fence's name. Arriving there while the chore is due sends whoever it's for a reminder.
	Fence string `json:"fence,omitempty"`
	// A repeating chore can end each time without being done (see chore_ends.go): at a cutoff
	// (Ends, HH:MM on the day it's due) or when someone it's for leaves one of EndLeave's places.
	// Then that day is Missed (newest first, with why), not done, and it moves on to the next.
	Ends     string        `json:"ends,omitempty"`
	EndLeave []string      `json:"endLeave,omitempty"`
	Missed   []ChoreMissed `json:"missed,omitempty"`
	// Starts on the day it's due (task_conditions.go): not before a time (HH:MM) and/or not until
	// someone it's for arrives at one of StartArrive's places (Started: the day someone did).
	// NotYet: due today but not started, so not something to do now (and no fence reminder).
	Starts      string   `json:"starts,omitempty"`
	StartArrive []string `json:"startArrive,omitempty"`
	Started     string   `json:"started,omitempty"`
	NotYet      bool     `json:"notYet,omitempty"`
	// After: the chores it waits for; Waiting: one of them is still to do, so this is NotYet (waits.go).
	After   []string `json:"after,omitempty"`
	Waiting bool     `json:"waiting,omitempty"`
}

// ChoreMissed is a day a chore ended without being done.
type ChoreMissed struct {
	Date string `json:"date"`
	Why  string `json:"why,omitempty"`
}

// ChoreDone is one time it was done.
type ChoreDone struct {
	Date string `json:"date"`
	By   string `json:"by,omitempty"` // member id
}

var (
	errNoChore   = errors.New("no such chore")
	errNoVault   = errors.New("the notes vault isn't available")
	choreLineRe  = regexp.MustCompile(`^\s*- \[( |x|X)\] (\d{4}-\d{2}-\d{2})(?: done by \[\[([^\]]+)\]\])?`)
	missedLineRe = regexp.MustCompile(`^\s*- \[-\] (\d{4}-\d{2}-\d{2}) missed(?: \((.*)\))?\s*$`)
	dateRe       = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	weekdayNames = []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}
)

// chores reads and writes the Chores/ folder. One writer at a time.
type chores struct {
	dir string
	mu  sync.Mutex
}

func newChores(v *Vault) *chores {
	if v == nil {
		return nil
	}
	return &chores{dir: filepath.Join(v.dir, "Chores")}
}

// today is the family's date (TZ, or the server's clock), which turns over when the family's day ends.
func today() string { return familyDay(time.Now()).Format("2006-01-02") }

// ---- reading notes

// note is a parsed chore note.
type note struct {
	path  string
	front []string // front-matter lines
	body  string
}

func readNote(path string) (*note, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	lines, body, ok := splitFront(string(b))
	if !ok {
		return &note{path: path, body: string(b)}, nil
	}
	return &note{path: path, front: lines, body: body}, nil
}

// field reads a top-level front-matter field: a scalar, an inline [list] or a block list.
func (n *note) field(key string) (string, []string) {
	for i, l := range n.front {
		k, v, ok := strings.Cut(l, ":")
		if !ok || k != key || strings.HasPrefix(l, " ") {
			continue
		}
		v = strings.TrimSpace(v)
		if strings.HasPrefix(v, "[") && strings.HasSuffix(v, "]") {
			return v, splitList(v[1 : len(v)-1])
		}
		if v == "" { // a block list on the following lines
			var items []string
			for _, nl := range n.front[i+1:] {
				t := strings.TrimSpace(nl)
				if !strings.HasPrefix(t, "- ") {
					break
				}
				items = append(items, unquote(strings.TrimSpace(t[2:])))
			}
			return "", items
		}
		return unquote(v), nil
	}
	return "", nil
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = unquote(strings.TrimSpace(p)); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '"' && s[len(s)-1] == '"' || s[0] == '\'' && s[len(s)-1] == '\'') {
		s = s[1 : len(s)-1]
	}
	return s
}

// linkName turns "[[Sam]]" (or "[[People/Sam|Sammy]]", or plain "Sam") into "Sam".
func linkName(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(strings.TrimSuffix(s, "]]"), "[[")
	if i := strings.IndexByte(s, '|'); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimPrefix(s, "People/")
	return strings.TrimPrefix(strings.TrimSpace(s), "@")
}

// list reads every chore (archived ones only if asked). people maps names to ids.
func (c *chores) list(members []Member, archived bool) ([]Chore, error) {
	entries, err := os.ReadDir(c.dir)
	if errors.Is(err, os.ErrNotExist) {
		return []Chore{}, nil
	}
	if err != nil {
		return nil, err
	}
	out, away := []Chore{}, map[string]bool{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		n, err := readNote(filepath.Join(c.dir, e.Name()))
		if err != nil {
			continue
		}
		if t, _ := n.field("type"); t != "chore" {
			continue
		}
		gone, _ := n.field("archived")
		if gone == "true" && !archived {
			continue
		}
		ch := c.parse(n, members)
		if ch.ID == "" {
			// A chore written by hand (Obsidian, an agent): give it an id now.
			ch.ID = newChoreID()
			c.writeFront(n, [][2]string{{"famlogic_id", ch.ID}})
		}
		away[ch.ID] = gone == "true"
		out = append(out, ch)
	}
	settleChoreWaits(out, away)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Finished != out[j].Finished {
			return !out[i].Finished
		}
		if out[i].Due != out[j].Due {
			return out[i].Due < out[j].Due
		}
		return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title)
	})
	return out, nil
}

func (c *chores) parse(n *note, members []Member) Chore {
	id, _ := n.field("famlogic_id")
	every, _ := n.field("every")
	due, _ := n.field("due")
	when, _ := n.field("when")
	starsS, _ := n.field("stars")
	if starsS == "" {
		starsS, _ = n.field("points") // the guide's older name
	}
	stars, _ := strconv.Atoi(starsS)
	whoS, whoL := n.field("who")
	if whoL == nil && whoS != "" && whoS != "[]" {
		whoL = []string{whoS}
	}
	forS, _ := n.field("for")
	source, _ := n.field("source")
	fence, _ := n.field("fence")
	ends, _ := n.field("ends")
	ch := Chore{Fence: fence, ID: id, Every: every, Due: due, When: when, Stars: max(stars, 0), Who: []string{}, Done: []ChoreDone{},
		For: linkName(forS), Source: source, Ends: ends, EndLeave: fieldList(n, "end_leave"),
		File: filepath.ToSlash(filepath.Join("Chores", filepath.Base(n.path)))}
	for _, w := range whoL {
		name := linkName(w)
		if m := memberByName(members, name); m != nil {
			ch.Who = append(ch.Who, m.ID)
		} else if name != "" {
			ch.Unknown = append(ch.Unknown, name)
		}
	}
	// The body: "# Title", the notes, then one task line per time it's due.
	var notes []string
	for _, l := range strings.Split(n.body, "\n") {
		if ch.Title == "" && strings.HasPrefix(l, "# ") {
			ch.Title = strings.TrimSpace(l[2:])
			continue
		}
		if m := missedLineRe.FindStringSubmatch(l); m != nil {
			ch.Missed = append([]ChoreMissed{{Date: m[1], Why: m[2]}}, ch.Missed...)
			continue
		}
		if m := choreLineRe.FindStringSubmatch(l); m != nil {
			if m[1] != " " {
				d := ChoreDone{Date: m[2]}
				if by := memberByName(members, m[3]); by != nil {
					d.By = by.ID
				}
				ch.Done = append([]ChoreDone{d}, ch.Done...)
			}
			continue
		}
		if ch.Title != "" && len(ch.Done) == 0 {
			notes = append(notes, l)
		}
	}
	if ch.Title == "" {
		ch.Title = strings.TrimSuffix(filepath.Base(n.path), ".md")
	}
	ch.Notes = strings.TrimSpace(strings.Join(notes, "\n"))
	sort.SliceStable(ch.Done, func(i, j int) bool { return ch.Done[i].Date > ch.Done[j].Date })
	sort.SliceStable(ch.Missed, func(i, j int) bool { return ch.Missed[i].Date > ch.Missed[j].Date })
	ch.Finished = ch.Every == "" && len(ch.Done) > 0
	ch.Starts, _ = n.field("starts")
	ch.StartArrive = fieldList(n, "start_arrive")
	ch.Started, _ = n.field("started")
	ch.NotYet = choreNotYet(ch, time.Now())
	ch.After = fieldList(n, "after") // settled once they're all read (settleChoreWaits)
	return ch
}

func memberByName(members []Member, name string) *Member {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	for i := range members {
		if strings.EqualFold(members[i].Name, name) || strings.EqualFold(noteName(members[i].Name), name) {
			return &members[i]
		}
	}
	// Someone renamed: notes written before still tag their old name. Only when exactly one
	// person had it, so a name two people have worn never picks one of them.
	var found *Member
	for i := range members {
		for _, old := range members[i].FormerNames {
			if strings.EqualFold(old, name) || strings.EqualFold(noteName(old), name) {
				if found != nil && found != &members[i] {
					return nil
				}
				found = &members[i]
			}
		}
	}
	return found
}

func newChoreID() string {
	b := make([]byte, 5)
	rand.Read(b)
	return "c" + hex.EncodeToString(b)
}

// find returns the note for a chore id.
func (c *chores) find(id string) (*note, error) {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return nil, errNoChore
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		n, err := readNote(filepath.Join(c.dir, e.Name()))
		if err != nil {
			continue
		}
		if got, _ := n.field("famlogic_id"); got == id {
			return n, nil
		}
	}
	return nil, errNoChore
}

// ---- writing notes

func (c *chores) writeFront(n *note, fields [][2]string) error {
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

func (c *chores) writeBody(n *note) error {
	text := "---\n" + strings.Join(n.front, "\n") + "\n---\n" + n.body
	return writeAtomic(n.path, []byte(text))
}

// ChoreInput is what can be set on a chore. Nil fields stay as they are.
type ChoreInput struct {
	For    *string   `json:"for"`    // see Chore.For
	Source *string   `json:"source"` // see Chore.Source
	Title  *string   `json:"title"`
	Who    *[]string `json:"who"` // member ids
	Every  *string   `json:"every"`
	Due    *string   `json:"due"`
	When   *string   `json:"when"`
	Stars  *int      `json:"stars"`
	Notes  *string   `json:"notes"`
	Fence  *string   `json:"fence"` // a fence's name; "" for none
	// Ends: a cutoff (HH:MM, "" for none); EndLeave: places whose leaving ends it ([] for none).
	Ends     *string   `json:"ends"`
	EndLeave *[]string `json:"endLeave"`
	// Starts: not before a time (HH:MM, "" for none) on the day it's due; StartArrive: not until
	// someone it's for arrives at one of these places ([] for none).
	Starts      *string   `json:"starts"`
	StartArrive *[]string `json:"startArrive"`
	// After: the ids of chores it waits for ([] for none).
	After *[]string `json:"after"`
}

// validEvery checks a repeat rule.
func validEvery(s string) bool {
	switch s {
	case "", "day", "weekdays", "week", "month":
		return true
	}
	if n, unit, ok := strings.Cut(s, " "); ok {
		k, err := strconv.Atoi(n)
		return err == nil && k >= 1 && k <= 52 && (unit == "days" || unit == "weeks" || unit == "months")
	}
	for _, d := range strings.Split(s, ",") {
		if !slices.Contains(weekdayNames, strings.TrimSpace(strings.ToLower(d))) {
			return false
		}
	}
	return true
}

// nextDue is the next date after `from` that a chore repeating `every` is due.
func nextDue(every, from string) string {
	t, err := time.Parse("2006-01-02", from)
	if err != nil {
		t = time.Now()
	}
	switch every {
	case "day":
		t = t.AddDate(0, 0, 1)
	case "weekdays":
		t = t.AddDate(0, 0, 1)
		for t.Weekday() == time.Saturday || t.Weekday() == time.Sunday {
			t = t.AddDate(0, 0, 1)
		}
	case "week":
		t = t.AddDate(0, 0, 7)
	case "month":
		t = t.AddDate(0, 1, 0)
	default:
		if n, unit, ok := strings.Cut(every, " "); ok {
			k, _ := strconv.Atoi(n)
			switch unit {
			case "days":
				t = t.AddDate(0, 0, k)
			case "weeks":
				t = t.AddDate(0, 0, 7*k)
			case "months":
				t = t.AddDate(0, k, 0)
			}
			break
		}
		// Days of the week: the next listed one.
		want := map[time.Weekday]bool{}
		for _, d := range strings.Split(every, ",") {
			if i := slices.Index(weekdayNames, strings.TrimSpace(strings.ToLower(d))); i >= 0 {
				want[time.Weekday(i)] = true
			}
		}
		if len(want) == 0 {
			return ""
		}
		for {
			t = t.AddDate(0, 0, 1)
			if want[t.Weekday()] {
				break
			}
		}
	}
	return t.Format("2006-01-02")
}

func whoLinks(ids []string, members []Member) string {
	var parts []string
	for _, id := range ids {
		for _, m := range members {
			if m.ID == id {
				parts = append(parts, yamlString("[["+noteName(m.Name)+"]]"))
			}
		}
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// forAnyone: nobody tagged at all (not even someone who's since left).
func (c Chore) forAnyone() bool { return len(c.Who) == 0 && len(c.Unknown) == 0 }

// whoLinksKeeping: whoLinks for ids; when they name nobody, keep the tags in lost (names that
// no longer match anyone), so clearing the people can't widen who sees something.
func whoLinksKeeping(ids []string, members []Member, lost []string) string {
	links := whoLinks(ids, members)
	if links != "[]" || len(lost) == 0 {
		return links
	}
	var parts []string
	for _, nm := range lost {
		parts = append(parts, yamlString("[["+noteName(nm)+"]]"))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// create writes a new chore note.
func (c *chores) create(in ChoreInput, members []Member) (Chore, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := os.MkdirAll(c.dir, 0o755); err != nil {
		return Chore{}, err
	}
	title := strings.TrimSpace(deref(in.Title))
	name := noteName(title)
	path := filepath.Join(c.dir, name+".md")
	for i := 2; fileExists(path); i++ {
		path = filepath.Join(c.dir, fmt.Sprintf("%s (%d).md", name, i))
	}
	id := newChoreID()
	due := deref(in.Due)
	if due == "" {
		due = today()
	}
	fields := [][2]string{{"type", "chore"}, {"famlogic_id", id}, {"who", whoLinks(derefList(in.Who), members)}}
	if e := deref(in.Every); e != "" {
		fields = append(fields, [2]string{"every", e})
	}
	fields = append(fields, [2]string{"due", due})
	if w := deref(in.When); w != "" {
		fields = append(fields, [2]string{"when", yamlString(w)})
	}
	if in.Stars != nil && *in.Stars > 0 {
		fields = append(fields, [2]string{"stars", strconv.Itoa(*in.Stars)})
	}
	if f := deref(in.For); f != "" {
		fields = append(fields, [2]string{"for", yamlString("[[" + f + "]]")})
	}
	if src := deref(in.Source); src != "" {
		fields = append(fields, [2]string{"source", src})
	}
	if e := deref(in.Ends); e != "" {
		fields = append(fields, [2]string{"ends", e})
	}
	if in.EndLeave != nil && len(*in.EndLeave) > 0 {
		fields = append(fields, [2]string{"end_leave", placesField(*in.EndLeave)})
	}
	if st := deref(in.Starts); st != "" {
		fields = append(fields, [2]string{"starts", st})
	}
	if in.StartArrive != nil && len(*in.StartArrive) > 0 {
		fields = append(fields, [2]string{"start_arrive", placesField(*in.StartArrive)})
	}
	if in.After != nil && len(*in.After) > 0 {
		fields = append(fields, [2]string{"after", "[" + strings.Join(*in.After, ", ") + "]"})
	}
	if f := strings.TrimSpace(deref(in.Fence)); f != "" {
		fields = append(fields, [2]string{"fence", yamlString(f)})
	}
	body := "# " + title + "\n\n"
	if n := strings.TrimSpace(deref(in.Notes)); n != "" {
		body += n + "\n\n"
	}
	body += "- [ ] " + due + "\n"
	if err := writeAtomic(path, []byte(setFront(body, fields))); err != nil {
		return Chore{}, err
	}
	n, err := readNote(path)
	if err != nil {
		return Chore{}, err
	}
	return c.parse(n, members), nil
}

// update changes a chore's fields (keeping everything else in the note).
func (c *chores) update(id string, in ChoreInput, members []Member) (Chore, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n, err := c.find(id)
	if err != nil {
		return Chore{}, err
	}
	var fields [][2]string
	if in.Who != nil {
		fields = append(fields, [2]string{"who", whoLinksKeeping(*in.Who, members, c.parse(n, members).Unknown)})
	}
	if in.Every != nil {
		fields = append(fields, [2]string{"every", *in.Every})
	}
	if in.Due != nil {
		fields = append(fields, [2]string{"due", *in.Due})
	}
	if in.When != nil {
		fields = append(fields, [2]string{"when", yamlString(*in.When)})
	}
	if in.Stars != nil {
		fields = append(fields, [2]string{"stars", strconv.Itoa(max(*in.Stars, 0))})
	}
	if in.Ends != nil {
		fields = append(fields, [2]string{"ends", *in.Ends})
	}
	if in.EndLeave != nil {
		fields = append(fields, [2]string{"end_leave", placesField(*in.EndLeave)})
	}
	if in.Starts != nil {
		fields = append(fields, [2]string{"starts", *in.Starts})
	}
	if in.StartArrive != nil {
		fields = append(fields, [2]string{"start_arrive", placesField(*in.StartArrive)}, [2]string{"started", ""})
	}
	if in.After != nil {
		fields = append(fields, [2]string{"after", "[" + strings.Join(*in.After, ", ") + "]"})
	}
	if in.Fence != nil {
		fields = append(fields, [2]string{"fence", yamlString(strings.TrimSpace(*in.Fence))})
	}
	if len(fields) > 0 {
		if err := c.writeFront(n, fields); err != nil {
			return Chore{}, err
		}
	}
	if in.Title != nil || in.Notes != nil {
		cur := c.parse(n, members)
		title := cur.Title
		if in.Title != nil {
			title = strings.TrimSpace(*in.Title)
		}
		notes := cur.Notes
		if in.Notes != nil {
			notes = strings.TrimSpace(*in.Notes)
		}
		// Rewrite the heading and notes, keeping the task lines as they are.
		var tasks []string
		for _, l := range strings.Split(n.body, "\n") {
			if choreLineRe.MatchString(l) {
				tasks = append(tasks, l)
			}
		}
		body := "# " + title + "\n\n"
		if notes != "" {
			body += notes + "\n\n"
		}
		n.body = body + strings.Join(tasks, "\n") + "\n"
		if err := c.writeBody(n); err != nil {
			return Chore{}, err
		}
		// A new title: the note is renamed to match.
		if in.Title != nil && noteName(title)+".md" != filepath.Base(n.path) {
			to := filepath.Join(c.dir, noteName(title)+".md")
			if !fileExists(to) && os.Rename(n.path, to) == nil {
				n.path = to
			}
		}
	}
	n, _ = readNote(n.path)
	return c.parse(n, members), nil
}

// tick marks a chore done on a date by someone; a repeating chore moves on to its
// next date. Returns the chore, the day it was ticked for and whether anything changed.
func (c *chores) tick(id, date, byName string, members []Member) (Chore, string, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n, err := c.find(id)
	if err != nil {
		return Chore{}, date, false, err
	}
	ch := c.parse(n, members)
	if ch.Finished {
		return ch, date, false, nil
	}
	if date == "" {
		date = ch.Due
		if date == "" || date > today() {
			date = today()
		}
	}
	for _, d := range ch.Done {
		if d.Date == date {
			return ch, date, false, nil // already done for that day
		}
	}
	doneLine := "- [x] " + date + " done by [[" + noteName(byName) + "]]"
	lines := strings.Split(strings.TrimRight(n.body, "\n"), "\n")
	replaced, wasMissed := false, false
	for i, l := range lines {
		if m := choreLineRe.FindStringSubmatch(l); m != nil && m[1] == " " && m[2] == date {
			lines[i] = doneLine
			replaced = true
			break
		}
		if m := missedLineRe.FindStringSubmatch(l); m != nil && m[1] == date { // done after all:
			lines[i] = doneLine // it has moved on already, so the next time stays as it is
			replaced, wasMissed = true, true
			break
		}
	}
	if !replaced {
		lines = append(lines, doneLine)
	}
	if ch.Every != "" && !wasMissed {
		next := nextDue(ch.Every, max(date, ch.Due))
		if next != "" {
			has := false
			for _, l := range lines {
				if m := choreLineRe.FindStringSubmatch(l); m != nil && m[2] == next {
					has = true
				}
			}
			if !has {
				lines = append(lines, "- [ ] "+next)
			}
			n.body = strings.Join(lines, "\n") + "\n"
			if err := c.writeBody(n); err != nil {
				return Chore{}, date, false, err
			}
			if err := c.writeFront(n, [][2]string{{"due", next}}); err != nil {
				return Chore{}, date, false, err
			}
			n, _ = readNote(n.path)
			return c.parse(n, members), date, true, nil
		}
	}
	n.body = strings.Join(lines, "\n") + "\n"
	if err := c.writeBody(n); err != nil {
		return Chore{}, date, false, err
	}
	n, _ = readNote(n.path)
	return c.parse(n, members), date, true, nil
}

// untick takes back the tick for a date (it wasn't really done). Returns who had ticked it,
// and the day.
func (c *chores) untick(id, date string, members []Member) (Chore, string, string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n, err := c.find(id)
	if err != nil {
		return Chore{}, "", date, err
	}
	ch := c.parse(n, members)
	if date == "" && len(ch.Done) > 0 {
		date = ch.Done[0].Date
	}
	by := ""
	lines := strings.Split(strings.TrimRight(n.body, "\n"), "\n")
	out := lines[:0]
	found := false
	for _, l := range lines {
		m := choreLineRe.FindStringSubmatch(l)
		switch {
		case m != nil && m[1] != " " && m[2] == date:
			found = true
			if p := memberByName(members, m[3]); p != nil {
				by = p.ID
			}
			out = append(out, "- [ ] "+date)
		case m != nil && m[1] == " " && ch.Every != "" && m[2] == ch.Due && ch.Due > date:
			// The next date that was added when it was ticked: back to this one.
		default:
			out = append(out, l)
		}
	}
	if !found {
		return ch, "", date, nil
	}
	n.body = strings.Join(out, "\n") + "\n"
	if err := c.writeBody(n); err != nil {
		return Chore{}, "", date, err
	}
	if ch.Every != "" {
		if err := c.writeFront(n, [][2]string{{"due", date}}); err != nil {
			return Chore{}, "", date, err
		}
	}
	n, _ = readNote(n.path)
	return c.parse(n, members), by, date, nil
}

// archive retires a chore: kept in the vault, hidden in the apps (the guide asks
// that notes aren't deleted).
func (c *chores) archive(id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	n, err := c.find(id)
	if err != nil {
		return err
	}
	return c.writeFront(n, [][2]string{{"archived", "true"}})
}

// unarchive brings back a retired chore (one put away with the thing it kept).
func (c *chores) unarchive(id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	n, err := c.find(id)
	if err != nil {
		return err
	}
	return c.writeFront(n, [][2]string{{"archived", "false"}})
}

func (c *chores) copy(id string) noteCopy { return copyNote(&c.mu, c.find, id) }
func (c *chores) putBack(id string, before, after noteCopy) error {
	return putNoteBack(&c.mu, c.find, id, before, after)
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func derefList(s *[]string) []string {
	if s == nil {
		return nil
	}
	return *s
}
