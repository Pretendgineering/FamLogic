package main

// Calendar: the family calendar. Each event is a Markdown note in the vault's
// Calendar/ folder ("2026-12-05 Dentist (Sam).md"):
//
//	---
//	type: event
//	famlogic_id: e3f9a1c2b7
//	uid: e3f9a1c2b7@famlogic
//	start: 2026-12-05T15:30
//	end: 2026-12-05T16:15
//	who: ["[[Sam]]"]
//	where: Smile Dental
//	rrule: FREQ=WEEKLY;BYDAY=TU
//	---
//	# Dentist (Sam)
//
//	Bring the referral letter.
//
// Phones sync with it both ways over CalDAV (calendar.go's sibling caldav.go):
// DAVx5 on Android, the Calendar app on iPhones and Macs, Thunderbird. Extra
// details a calendar app adds (alarms, attendees) are kept alongside the note in
// DATA_DIR/caldav/<uid>.ics and merged back when the event goes out again.

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/emersion/go-ical"
	"github.com/teambition/rrule-go"
)

var errNoEvent = errors.New("no such event")

type CalEvent struct {
	ID     string   `json:"id"`
	UID    string   `json:"uid"`
	Title  string   `json:"title"`
	Start  string   `json:"start"` // 2026-12-05T15:30, or 2026-12-05 all day
	End    string   `json:"end,omitempty"`
	AllDay bool     `json:"allDay"`
	Who    []string `json:"who"`
	Where  string   `json:"where,omitempty"`
	Notes  string   `json:"notes,omitempty"`
	RRule  string   `json:"rrule,omitempty"`
	Skip   []string `json:"skip,omitempty"` // showings of a repeat taken out (their start, as written in start)
	File   string   `json:"file"`
	mod    time.Time
	Source string `json:"source,omitempty"` // the rule that made it, if any
	By     string `json:"by,omitempty"`     // who added it ("" before 0.79, by hand in the notes, or by a rule)
	// Personal: on its maker's own calendar (front matter personal: true), not the family's: see
	// calendar_personal.go for who sees it.
	Personal bool `json:"personal,omitempty"`
	// Lost: names in who that aren't anyone in the family any more (someone left or was renamed
	// by hand). They still narrow who sees it: an event tagged only with them is not family-wide.
	Lost []string `json:"lostWho,omitempty"`
}

// Occurrence is one showing of an event in a time range (repeats expanded).
type Occurrence struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Start     int64    `json:"start"` // unix ms
	End       int64    `json:"end"`
	AllDay    bool     `json:"allDay"`
	Who       []string `json:"who"`
	Where     string   `json:"where,omitempty"`
	Notes     string   `json:"notes,omitempty"`
	Recurring bool     `json:"recurring,omitempty"`
	Calendar  string   `json:"calendar,omitempty"` // an outside calendar's name (read-only); "" for the family's
	Color     string   `json:"color,omitempty"`
	// CanDelete: the person asking may delete it (see deletes.go). The family's events only.
	CanDelete bool   `json:"canDelete,omitempty"`
	Personal  bool   `json:"personal,omitempty"` // on its maker's own calendar
	By        string `json:"by,omitempty"`       // who added it (shown on personal events: whose)
	// Layer: which calendar it's on, for showing and hiding calendars (calendar_layers.go):
	// "family", "personal:<member>" or "feed:<outside calendar>".
	Layer string `json:"layer,omitempty"`
	by    string // who added it
	lost  bool   // tagged with someone who isn't in the family any more (see CalEvent.Lost)
}

type calendar struct {
	dir    string // vault Calendar/
	extras string // DATA_DIR/caldav: raw iCalendar kept for what notes don't hold
	mu     sync.Mutex
}

func newCalendar(v *Vault, dataDir string) *calendar {
	if v == nil {
		return nil
	}
	return &calendar{dir: filepath.Join(v.dir, "Calendar"), extras: filepath.Join(dataDir, "caldav")}
}

const (
	dayLayout  = "2006-01-02"
	timeLayout = "2006-01-02T15:04"
)

// parseWhen reads a note's start or end: a date (all day) or a local date and time.
func parseWhen(s string) (time.Time, bool, error) {
	s = strings.TrimSpace(s)
	if t, err := time.ParseInLocation(timeLayout, s, time.Local); err == nil {
		return t, false, nil
	}
	if t, err := time.ParseInLocation("2006-01-02 15:04", s, time.Local); err == nil {
		return t, false, nil
	}
	if t, err := time.ParseInLocation(dayLayout, s, time.Local); err == nil {
		return t, true, nil
	}
	return time.Time{}, false, fmt.Errorf("a date (YYYY-MM-DD) or date and time (YYYY-MM-DDTHH:MM)")
}

func (c *calendar) all(members []Member) []CalEvent {
	out := []CalEvent{}
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		n, err := readNote(filepath.Join(c.dir, e.Name()))
		if err != nil {
			continue
		}
		if t, _ := n.field("type"); t != "event" {
			continue
		}
		if a, _ := n.field("archived"); a == "true" {
			continue
		}
		ev := c.parse(n, members)
		if ev.ID == "" {
			ev.ID = "e" + randomHex(5)
			fields := [][2]string{{"famlogic_id", ev.ID}}
			if ev.UID == "" {
				ev.UID = ev.ID + "@famlogic"
				fields = append(fields, [2]string{"uid", ev.UID})
			}
			noteWriteFront(n, fields)
		}
		if ev.Start == "" {
			continue
		}
		if fi, err := os.Stat(n.path); err == nil {
			ev.mod = fi.ModTime()
		}
		out = append(out, ev)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}

func (c *calendar) parse(n *note, members []Member) CalEvent {
	ev := CalEvent{Who: []string{}, File: filepath.Base(n.path)}
	ev.ID, _ = n.field("famlogic_id")
	ev.UID, _ = n.field("uid")
	if ev.UID == "" && ev.ID != "" {
		ev.UID = ev.ID + "@famlogic"
	}
	ev.Start, _ = n.field("start")
	ev.End, _ = n.field("end")
	ev.Where, _ = n.field("where")
	ev.RRule, _ = n.field("rrule")
	ev.Source, _ = n.field("source")
	ev.By, _ = n.field("added_by")
	if p, _ := n.field("personal"); p == "true" {
		ev.Personal = true
	}
	_, ev.Skip = n.field("skip")
	if ev.RRule == "" {
		if every, _ := n.field("every"); every != "" {
			ev.RRule = everyToRRule(every)
		}
	}
	if until, _ := n.field("until"); until != "" && ev.RRule != "" && !strings.Contains(ev.RRule, "UNTIL=") {
		ev.RRule += ";UNTIL=" + strings.ReplaceAll(until, "-", "") + "T235959Z"
	}
	_, ev.AllDay, _ = parseWhen(ev.Start)
	_, who := n.field("who")
	for _, w := range who {
		if m := memberByName(members, linkName(w)); m != nil {
			ev.Who = append(ev.Who, m.ID)
		} else if nm := strings.TrimSpace(linkName(w)); nm != "" {
			ev.Lost = append(ev.Lost, nm)
		}
	}
	// The title is the "# " heading (else the file name without its date).
	ev.Title = noteTitle(n)
	if ev.Title == "" {
		ev.Title = strings.TrimSuffix(ev.File, ".md")
		if len(ev.Title) > 11 && ev.Title[4] == '-' && ev.Title[10] == ' ' {
			ev.Title = ev.Title[11:]
		}
	}
	// Notes: the body after the heading.
	var notes []string
	pastTitle := false
	for _, line := range strings.Split(n.body, "\n") {
		if strings.HasPrefix(line, "# ") && !pastTitle {
			pastTitle = true
			continue
		}
		notes = append(notes, line)
	}
	ev.Notes = strings.TrimSpace(strings.Join(notes, "\n"))
	return ev
}

// everyToRRule turns the guide's friendly repeats into an RRULE.
func everyToRRule(every string) string {
	switch strings.ToLower(strings.TrimSpace(every)) {
	case "day":
		return "FREQ=DAILY"
	case "weekdays":
		return "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR"
	case "week":
		return "FREQ=WEEKLY"
	case "2 weeks":
		return "FREQ=WEEKLY;INTERVAL=2"
	case "month":
		return "FREQ=MONTHLY"
	case "year":
		return "FREQ=YEARLY"
	}
	return ""
}

func (c *calendar) find(id string) (*note, error) {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return nil, errNoEvent
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		n, err := readNote(filepath.Join(c.dir, e.Name()))
		if err != nil {
			continue
		}
		got, _ := n.field("famlogic_id")
		uid, _ := n.field("uid")
		if got == id || uid == id {
			return n, nil
		}
	}
	return nil, errNoEvent
}

func (c *calendar) copy(id string) noteCopy { return copyNote(&c.mu, c.find, id) }
func (c *calendar) putBack(id string, before, after noteCopy) error {
	return putNoteBack(&c.mu, c.find, id, before, after)
}

// EventInput is what can be set; nil fields stay as they are.
type EventInput struct {
	Title  *string   `json:"title"`
	Start  *string   `json:"start"`
	End    *string   `json:"end"`
	Who    *[]string `json:"who"`
	Where  *string   `json:"where"`
	Notes  *string   `json:"notes"`
	RRule  *string   `json:"rrule"`
	Every  *string   `json:"every"`  // day, weekdays, week, 2 weeks, month, year: turned into rrule
	For    *string   `json:"for"`    // the thing it's about: a home, a car, a pet
	Source *string   `json:"source"` // the rule that made it ("home:bins"); "" if made by hand
	Skip   *[]string `json:"-"`      // showings taken out (from a calendar app's EXDATE)
	// Personal: on its maker's own calendar. Only the one who made it changes this (the server
	// checks); tagging others in it shares it with them.
	Personal *bool   `json:"personal"`
	By       *string `json:"-"` // who is adding it (new events only; set by the server, never the client)
}

func (in EventInput) check(creating bool) string {
	if creating && (in.Title == nil || strings.TrimSpace(*in.Title) == "" || in.Start == nil) {
		return "an event needs a name and a start"
	}
	if in.Title != nil && utf8.RuneCountInString(*in.Title) > 100 {
		return "keep the name to 100 characters"
	}
	if in.Start != nil {
		if _, _, err := parseWhen(*in.Start); err != nil {
			return "start: " + err.Error()
		}
	}
	if in.End != nil && *in.End != "" {
		if _, _, err := parseWhen(*in.End); err != nil {
			return "end: " + err.Error()
		}
	}
	if in.RRule != nil && *in.RRule != "" {
		if _, err := rrule.StrToROption(*in.RRule); err != nil {
			return "repeat rule: " + err.Error()
		}
	}
	return ""
}

// save writes an event note (a new one when id is ""); returns the event.
func (c *calendar) save(id string, in EventInput, members []Member) (CalEvent, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if in.Every != nil {
		r := everyToRRule(*in.Every)
		in.RRule = &r
	}
	var n *note
	if id != "" {
		var err error
		if n, err = c.find(id); err != nil {
			return CalEvent{}, err
		}
	} else {
		if err := os.MkdirAll(c.dir, 0o755); err != nil {
			return CalEvent{}, err
		}
		newID := "e" + randomHex(5)
		uid := newID + "@famlogic"
		if in.RRule == nil { // keep a UID a calendar app chose (set by the caller via Notes? no: see caldav)
		}
		n = &note{path: "", front: []string{"type: event", "famlogic_id: " + newID, "uid: " + uid}, body: ""}
		if in.By != nil && *in.By != "" {
			n.front = append(n.front, "added_by: "+*in.By)
		}
		id = newID
	}
	cur := c.parse(n, members)
	get := func(p *string, old string) string {
		if p != nil {
			return strings.TrimSpace(*p)
		}
		return old
	}
	title := get(in.Title, cur.Title)
	start := get(in.Start, cur.Start)
	end := get(in.End, cur.End)
	fields := [][2]string{{"start", start}}
	fields = append(fields, [2]string{"end", end})
	fields = append(fields, [2]string{"where", yamlString(get(in.Where, cur.Where))})
	if in.RRule != nil {
		fields = append(fields, [2]string{"rrule", *in.RRule}, [2]string{"every", ""})
	}
	if in.For != nil && *in.For != "" {
		fields = append(fields, [2]string{"for", yamlString("[[" + *in.For + "]]")})
	}
	if in.Source != nil && *in.Source != "" {
		fields = append(fields, [2]string{"source", *in.Source})
	}
	if in.Skip != nil {
		fields = append(fields, [2]string{"skip", skipList(*in.Skip)})
	}
	if in.Personal != nil {
		p := ""
		if *in.Personal {
			p = "true"
		}
		fields = append(fields, [2]string{"personal", p})
	}
	if in.Who != nil {
		// Naming people sets who it's for; naming nobody keeps any tags we can't match any more,
		// so clearing the people never quietly shows it to the whole family.
		fields = append(fields, [2]string{"who", whoLinksKeeping(*in.Who, members, cur.Lost)})
	} else if len(cur.Who) == 0 && len(cur.Lost) == 0 {
		fields = append(fields, [2]string{"who", "[]"})
	}
	notes := cur.Notes
	if in.Notes != nil {
		notes = strings.TrimSpace(*in.Notes)
	}
	body := "# " + title + "\n"
	if notes != "" {
		body += "\n" + notes + "\n"
	}
	// File name: "<date> <Title>.md"; renamed when the title or date changes.
	day := start
	if len(day) > 10 {
		day = day[:10]
	}
	want := filepath.Join(c.dir, noteName(day+" "+title)+".md")
	text := setFront("---\n"+strings.Join(n.front, "\n")+"\n---\n"+body, fields)
	if n.path != want {
		path := want
		for i := 2; fileExists(path) && path != n.path; i++ {
			path = filepath.Join(c.dir, fmt.Sprintf("%s (%d).md", noteName(day+" "+title), i))
		}
		if n.path != "" && n.path != path {
			removeJournaled(n.path)
		}
		n.path = path
	}
	if err := writeAtomic(n.path, []byte(text)); err != nil {
		return CalEvent{}, err
	}
	n2, err := readNote(n.path)
	if err != nil {
		return CalEvent{}, err
	}
	return c.parse(n2, members), nil
}

func (c *calendar) archive(id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	n, err := c.find(id)
	if err != nil {
		return err
	}
	return noteWriteFront(n, [][2]string{{"archived", "true"}})
}

// occurrences: every showing of the events between from and to.
func (c *calendar) occurrences(members []Member, from, to time.Time) []Occurrence {
	out := []Occurrence{}
	for _, ev := range c.all(members) {
		out = append(out, expandEvent(ev, from, to)...)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}

// expandEvent gives an event's showings between from and to (repeats expanded).
func expandEvent(ev CalEvent, from, to time.Time) []Occurrence {
	var out []Occurrence
	start, allDay, err := parseWhen(ev.Start)
	if err != nil {
		return nil
	}
	dur := time.Hour
	if allDay {
		dur = 24 * time.Hour
	}
	if ev.End != "" {
		if end, _, err := parseWhen(ev.End); err == nil && end.After(start) {
			dur = end.Sub(start)
			if allDay {
				dur += 24 * time.Hour // an all-day end date is inclusive in notes
			}
		}
	}
	add := func(s time.Time, rec bool) {
		out = append(out, Occurrence{ID: ev.ID, Title: ev.Title, Start: s.UnixMilli(), End: s.Add(dur).UnixMilli(), AllDay: allDay,
			Who: ev.Who, Where: ev.Where, Notes: ev.Notes, Recurring: rec, by: ev.By, Personal: ev.Personal, By: personalBy(ev), lost: len(ev.Lost) > 0})
	}
	if ev.RRule == "" {
		if start.Before(to) && start.Add(dur).After(from) {
			add(start, false)
		}
		return out
	}
	opt, err := rrule.StrToROption(ev.RRule)
	if err != nil {
		return nil
	}
	opt.Dtstart = start
	r, err := rrule.NewRRule(*opt)
	if err != nil {
		return nil
	}
	skip := map[string]bool{}
	for _, k := range ev.Skip {
		skip[k] = true
	}
	for _, s := range r.Between(from.Add(-dur), to, true) {
		if !skip[showingKey(s, allDay)] {
			add(s, true)
		}
	}
	return out
}

// showingKey names one showing of a repeat, as the skip list writes it.
func showingKey(t time.Time, allDay bool) string {
	if allDay {
		return t.In(time.Local).Format(dayLayout)
	}
	return t.In(time.Local).Format(timeLayout)
}

func skipList(keys []string) string {
	if len(keys) == 0 {
		return ""
	}
	return "[" + strings.Join(keys, ", ") + "]"
}

// Ways to delete a repeating event.
const (
	DeleteOne    = "one"    // only this showing
	DeleteAfter  = "after"  // this showing and every one after it
	DeleteBefore = "before" // every showing before this one (it and the rest stay)
	DeleteAll    = "all"    // the whole series
)

// event is one event as it's written (not an occurrence).
func (c *calendar) event(id string, members []Member) (CalEvent, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n, err := c.find(id)
	if err != nil {
		return CalEvent{}, err
	}
	return c.parse(n, members), nil
}

// removeShowings deletes part of a repeating event: the showing that starts
// at (scope "one"), or it and all after (scope "after"). Anything else, or an
// event that doesn't repeat, archives the whole event.
func (c *calendar) removeShowings(id, scope string, at time.Time, members []Member) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	n, err := c.find(id)
	if err != nil {
		return err
	}
	ev := c.parse(n, members)
	start, allDay, err := parseWhen(ev.Start)
	if scope == DeleteBefore && ev.RRule != "" && err == nil {
		return c.dropEarlier(n, ev, start, allDay, at)
	}
	if ev.RRule == "" || err != nil || (scope != DeleteOne && scope != DeleteAfter) {
		return noteWriteFront(n, [][2]string{{"archived", "true"}})
	}
	key := showingKey(at, allDay)
	if scope == DeleteAfter {
		if !at.After(start) { // from the first showing on: that's all of it
			return noteWriteFront(n, [][2]string{{"archived", "true"}})
		}
		// End the repeat just before this showing. COUNT and any older
		// UNTIL go: this showing is in the series, so the new end is sooner.
		var parts []string
		for _, p := range strings.Split(ev.RRule, ";") {
			k := strings.ToUpper(strings.SplitN(p, "=", 2)[0])
			if p != "" && k != "UNTIL" && k != "COUNT" {
				parts = append(parts, p)
			}
		}
		cut := at
		if allDay {
			cut = time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.Local)
		}
		parts = append(parts, "UNTIL="+cut.Add(-time.Second).UTC().Format("20060102T150405Z"))
		var keep []string
		for _, k := range ev.Skip {
			if k < key {
				keep = append(keep, k)
			}
		}
		return noteWriteFront(n, [][2]string{{"rrule", strings.Join(parts, ";")}, {"every", ""}, {"until", ""}, {"skip", skipList(keep)}})
	}
	for _, k := range ev.Skip {
		if k == key {
			return nil
		}
	}
	return noteWriteFront(n, [][2]string{{"skip", skipList(append(ev.Skip, key))}})
}

var errNotShowing = errors.New("that isn't one of its showings")

// dropEarlier deletes the showings of a repeat before at (a showing): the series now starts at
// at, the same length as before, with a count shortened by the showings dropped. Nothing
// before the first showing: nothing changes.
func (c *calendar) dropEarlier(n *note, ev CalEvent, start time.Time, allDay bool, at time.Time) error {
	if allDay {
		at = time.Date(at.In(time.Local).Year(), at.In(time.Local).Month(), at.In(time.Local).Day(), 0, 0, 0, 0, time.Local)
	}
	if !at.After(start) {
		return nil
	}
	opt, err := rrule.StrToROption(ev.RRule)
	if err != nil {
		return err
	}
	opt.Dtstart = start
	r, err := rrule.NewRRule(*opt)
	if err != nil {
		return err
	}
	if len(r.Between(at, at, true)) == 0 {
		return errNotShowing
	}
	earlier := len(r.Between(start, at.Add(-time.Second), true))
	var parts []string
	for _, p := range strings.Split(ev.RRule, ";") {
		kv := strings.SplitN(p, "=", 2)
		if p == "" {
			continue
		}
		if strings.EqualFold(kv[0], "COUNT") && len(kv) == 2 {
			left, _ := strconv.Atoi(kv[1])
			if left -= earlier; left <= 0 {
				return noteWriteFront(n, [][2]string{{"archived", "true"}})
			}
			p = "COUNT=" + strconv.Itoa(left)
		}
		parts = append(parts, p)
	}
	layout := timeLayout
	if allDay {
		layout = dayLayout
	}
	fields := [][2]string{{"start", at.In(time.Local).Format(layout)}, {"rrule", strings.Join(parts, ";")}, {"every", ""}}
	if ev.End != "" {
		if end, _, err := parseWhen(ev.End); err == nil && !end.Before(start) {
			fields = append(fields, [2]string{"end", at.Add(end.Sub(start)).In(time.Local).Format(layout)})
		}
	}
	key := showingKey(at, allDay)
	var keep []string
	for _, k := range ev.Skip {
		if k >= key {
			keep = append(keep, k)
		}
	}
	return noteWriteFront(n, append(fields, [2]string{"skip", skipList(keep)}))
}

// ---- iCalendar, for CalDAV

func (c *calendar) extraPath(uid string) string {
	h := sha1.Sum([]byte(uid))
	return filepath.Join(c.extras, hex.EncodeToString(h[:10])+".ics")
}

// toICS builds the event's iCalendar: what a calendar app sent last (alarms and
// all), with the note's fields on top.
func (c *calendar) toICS(ev CalEvent, members []Member) *ical.Calendar {
	var cal *ical.Calendar
	if b, err := os.ReadFile(c.extraPath(ev.UID)); err == nil {
		if got, err := ical.NewDecoder(bytes.NewReader(b)).Decode(); err == nil {
			cal = got
		}
	}
	if cal == nil {
		cal = ical.NewCalendar()
		cal.Props.SetText(ical.PropVersion, "2.0")
		cal.Props.SetText(ical.PropProductID, "-//FamLogic//Calendar//EN")
	}
	var ve *ical.Component
	for _, child := range cal.Children {
		if child.Name == ical.CompEvent && child.Props.Get(ical.PropRecurrenceID) == nil {
			ve = child
			break
		}
	}
	if ve == nil {
		ve = ical.NewEvent().Component
		cal.Children = append(cal.Children, ve)
	}
	ve.Props.SetText(ical.PropUID, ev.UID)
	ve.Props.SetDateTime(ical.PropDateTimeStamp, time.Now().UTC())
	ve.Props.SetText(ical.PropSummary, ev.Title)
	start, allDay, _ := parseWhen(ev.Start)
	ve.Props.Del(ical.PropDuration)
	if allDay {
		ve.Props.SetDate(ical.PropDateTimeStart, start)
		end := start.AddDate(0, 0, 1)
		if ev.End != "" {
			if e, _, err := parseWhen(ev.End); err == nil && !e.Before(start) {
				end = e.AddDate(0, 0, 1)
			}
		}
		ve.Props.SetDate(ical.PropDateTimeEnd, end)
	} else {
		ve.Props.SetDateTime(ical.PropDateTimeStart, start.UTC())
		end := start.Add(time.Hour)
		if ev.End != "" {
			if e, _, err := parseWhen(ev.End); err == nil && e.After(start) {
				end = e
			}
		}
		ve.Props.SetDateTime(ical.PropDateTimeEnd, end.UTC())
	}
	setOrDel := func(name, v string) {
		if v == "" {
			ve.Props.Del(name)
		} else {
			ve.Props.SetText(name, v)
		}
	}
	setOrDel(ical.PropLocation, ev.Where)
	setOrDel(ical.PropDescription, ev.Notes)
	if ev.RRule == "" {
		ve.Props.Del(ical.PropRecurrenceRule)
	} else {
		p := ical.NewProp(ical.PropRecurrenceRule)
		p.SetValueType(ical.ValueRecurrence)
		p.Value = ev.RRule
		ve.Props.Set(p)
	}
	ve.Props.Del(ical.PropExceptionDates)
	if ev.RRule != "" {
		for _, k := range ev.Skip {
			t, day, err := parseWhen(k)
			if err != nil {
				continue
			}
			p := ical.NewProp(ical.PropExceptionDates)
			if day {
				p.SetDate(t)
			} else {
				p.SetDateTime(t.UTC())
			}
			ve.Props.Add(p)
		}
	}
	// Who it's for, as categories (calendar apps show them; FamLogic reads them back).
	var names []string
	for _, id := range ev.Who {
		for _, m := range members {
			if m.ID == id {
				names = append(names, m.Name)
			}
		}
	}
	if len(names) > 0 {
		p := ical.NewProp(ical.PropCategories)
		p.SetTextList(names)
		ve.Props.Set(p)
	} else {
		ve.Props.Del(ical.PropCategories)
	}
	return cal
}

func encodeICS(cal *ical.Calendar) []byte {
	var buf bytes.Buffer
	_ = ical.NewEncoder(&buf).Encode(cal)
	return buf.Bytes()
}

func etagOf(b []byte) string {
	h := sha1.Sum(b)
	return hex.EncodeToString(h[:10])
}

// fromICS saves an event a calendar app sent (new or changed).
// readVEvent reads one VEVENT into an event (UID, title, start, end, where,
// notes and repeat), in the family's local time. Used for calendar apps and
// outside calendars alike.
func readVEvent(ve *ical.Component) (CalEvent, error) {
	ev := &ical.Event{Component: ve}
	uid, _ := ve.Props.Text(ical.PropUID)
	if uid == "" {
		return CalEvent{}, fmt.Errorf("the event has no UID")
	}
	title, _ := ve.Props.Text(ical.PropSummary)
	if title == "" {
		title = "(no title)"
	}
	start, err := ev.DateTimeStart(time.Local)
	if err != nil {
		return CalEvent{}, fmt.Errorf("the event has no start")
	}
	allDay := ve.Props.Get(ical.PropDateTimeStart).ValueType() == ical.ValueDate
	var st, e string
	if allDay {
		st = start.Format(dayLayout)
		if end, err := ev.DateTimeEnd(time.Local); err == nil && end.After(start.AddDate(0, 0, 1)) {
			e = end.AddDate(0, 0, -1).Format(dayLayout)
		}
	} else {
		st = start.In(time.Local).Format(timeLayout)
		if end, err := ev.DateTimeEnd(time.Local); err == nil && end.After(start) {
			e = end.In(time.Local).Format(timeLayout)
		}
	}
	where, _ := ve.Props.Text(ical.PropLocation)
	desc, _ := ve.Props.Text(ical.PropDescription)
	rr := ""
	if p := ve.Props.Get(ical.PropRecurrenceRule); p != nil {
		rr = p.Value
	}
	var skip []string
	if rr != "" {
		for _, p := range ve.Props.Values(ical.PropExceptionDates) {
			if t, err := p.DateTime(time.Local); err == nil {
				skip = append(skip, showingKey(t, allDay))
			}
		}
	}
	return CalEvent{UID: uid, Title: title, Start: st, End: e, Where: where, Notes: desc, RRule: rr, AllDay: allDay, Skip: skip}, nil
}

// fromICS saves an event a calendar app sent. me is who sent it: a new event is theirs; and
// taking showings out of someone else's repeating event (EXDATE, or ending it sooner) is
// deleting, which only its creator or an admin may do (errCantDelete).
var errCantSee = errors.New("not yours to see")

// fromICS saves an event a calendar app sent (new, or by its UID an existing one). decide, if
// given, is asked first (old: the event as it stands, nil if new): whether it may go ahead, and
// whether it's to be personal (nil: as it is).
func (c *calendar) fromICS(cal *ical.Calendar, members []Member, me *Member, decide ...func(old *CalEvent) (*bool, error)) (CalEvent, error) {
	var ve *ical.Component
	for _, child := range cal.Children {
		if child.Name == ical.CompEvent && child.Props.Get(ical.PropRecurrenceID) == nil {
			ve = child
			break
		}
	}
	if ve == nil {
		return CalEvent{}, fmt.Errorf("no event in it")
	}
	got, err := readVEvent(ve)
	if err != nil {
		return CalEvent{}, err
	}
	uid := got.UID
	title, s, e, where, desc, rr := got.Title, got.Start, got.End, got.Where, got.Notes, got.RRule
	skip := got.Skip
	in := EventInput{Title: &title, Start: &s, End: &e, Where: &where, Notes: &desc, RRule: &rr, Skip: &skip}
	if p := ve.Props.Get(ical.PropCategories); p != nil {
		if names, err := p.TextList(); err == nil {
			ids := []string{}
			for _, nm := range names {
				if m := memberByName(members, nm); m != nil {
					ids = append(ids, m.ID)
				}
			}
			in.Who = &ids
		}
	}
	var existing *CalEvent
	if n, err := c.find(uid); err == nil {
		old := c.parse(n, members)
		existing = &old
	}
	if len(decide) > 0 {
		p, err := decide[0](existing)
		if err != nil {
			return CalEvent{}, err
		}
		in.Personal = p
	}
	// Keep what the app sent, for its alarms and the like.
	if err := os.MkdirAll(c.extras, 0o700); err == nil {
		_ = writeAtomic(c.extraPath(uid), encodeICS(cal))
	}
	id := ""
	if n, err := c.find(uid); err == nil {
		id, _ = n.field("famlogic_id")
		if old := c.parse(n, members); id != "" && !mayDelete(me, old.By) && takesShowingsOut(old, skip, rr) {
			return old, errCantDelete
		}
	}
	if id != "" {
		return c.save(id, in, members)
	}
	in.By = &me.ID
	got, err = c.save("", in, members)
	if err != nil {
		return got, err
	}
	// A new event keeps the calendar app's UID.
	c.mu.Lock()
	defer c.mu.Unlock()
	if n, err := c.find(got.ID); err == nil {
		noteWriteFront(n, [][2]string{{"uid", uid}})
		got.UID = uid
	}
	return got, nil
}

// ---- HTTP (the app and the console)

func (s *Server) calendarSetup(w http.ResponseWriter, me *Member) bool {
	if s.cal == nil {
		writeError(w, http.StatusServiceUnavailable, "the calendar needs the notes vault, which isn't available on this server")
		return false
	}
	if !me.may("calendar/view") {
		writeError(w, http.StatusForbidden, "Calendar isn't switched on for you")
		return false
	}
	return true
}

// eventsFor: what's on that me may see, the outside calendars' too. Personal events, and those for
// some people only, are only for those who see them (calendar_personal.go).
func (s *Server) eventsFor(me *Member, members []Member, from, to time.Time) []Occurrence {
	events := append(s.cal.occurrences(members, from, to), s.feedOccurrences(from, to)...)
	people := eventPeople(members)
	shown := events[:0]
	for _, o := range events {
		if s.eventSees(me, people, o.by, withLost(o.Who, o.lost), o.Personal) {
			shown = append(shown, o)
		}
	}
	return shown
}

// eventsThisMorning: what's left of today that's for me or the whole family, on the calendars I show.
func (s *Server) eventsThisMorning(me *Member, now time.Time) []string {
	if s.cal == nil || !me.may("calendar/view") {
		return nil
	}
	from := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	events := s.eventsFor(me, s.store.Members(), from, from.AddDate(0, 0, 1))
	sort.SliceStable(events, func(i, j int) bool {
		if events[i].AllDay != events[j].AllDay {
			return events[i].AllDay
		}
		return events[i].Start < events[j].Start
	})
	clock := s.familyClock()
	var out []string
	for _, o := range events {
		mine := slices.Contains(o.Who, me.ID) || (len(o.Who) == 0 && !o.lost && (!o.Personal || o.by == me.ID))
		if !mine || o.End <= now.UnixMilli() && !o.AllDay || slices.Contains(me.CalHidden, layerOf(o)) {
			continue
		}
		if at := time.UnixMilli(o.Start).In(now.Location()); !o.AllDay && !at.Before(from) {
			out = append(out, clockText(at, clock)+" "+o.Title)
		} else {
			out = append(out, o.Title)
		}
	}
	return out
}

// GET /api/events?from=<ms>&to=<ms> (default: today and the next 30 days)
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.calendarSetup(w, me) {
		return
	}
	now := time.Now()
	from := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	to := from.AddDate(0, 0, 31)
	if v, err := strconv.ParseInt(r.URL.Query().Get("from"), 10, 64); err == nil && v > 0 {
		from = time.UnixMilli(v)
	}
	if v, err := strconv.ParseInt(r.URL.Query().Get("to"), 10, 64); err == nil && v > 0 {
		to = time.UnixMilli(v)
	}
	if to.Sub(from) > 400*24*time.Hour {
		to = from.Add(400 * 24 * time.Hour)
	}
	members := s.store.Members()
	events := s.eventsFor(me, members, from, to)
	// A family event for one person takes their color (calendar views draw it as a dot).
	colors := map[string]string{}
	for _, m := range members {
		colors[m.ID] = m.Color
	}
	mayDeleteAny := me.may("calendar/delete_own")
	for i := range events {
		if events[i].Color == "" && len(events[i].Who) == 1 {
			events[i].Color = colors[events[i].Who[0]]
		}
		events[i].CanDelete = mayDeleteAny && events[i].Calendar == "" && mayDelete(me, events[i].by)
	}
	sort.Slice(events, func(i, j int) bool { return events[i].Start < events[j].Start })
	s.store.mu.RLock()
	weekStart, clock := s.store.d.WeekStart, s.store.d.Clock
	s.store.mu.RUnlock()
	cals, hidden := s.calendarLayers(me, events)
	writeJSON(w, http.StatusOK, map[string]any{"events": events, "canEdit": me.may("calendar/create"), "weekStart": weekStart, "clock": clock,
		"calendars": cals, "hidden": hidden})
}

// GET /api/events/{id}: the event itself (not an occurrence).
func (s *Server) handleEvent(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.calendarSetup(w, me) {
		return
	}
	n, err := s.cal.find(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "no such event")
		return
	}
	ev := s.cal.parse(n, s.store.Members())
	if !s.seesEvent(me, ev) {
		writeError(w, http.StatusNotFound, "no such event")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		CalEvent
		CanDelete bool `json:"canDelete,omitempty"`
	}{ev, me.may("calendar/delete_own") && mayDelete(me, ev.By)})
}

func (s *Server) handleSaveEvent(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.calendarSetup(w, me) {
		return
	}
	id, needs := r.PathValue("id"), "calendar/edit_shared"
	if id == "" {
		needs = "calendar/create"
	}
	if !me.may(needs) {
		writeError(w, http.StatusForbidden, "you can see the calendar, but not change it")
		return
	}
	var in EventInput
	if !readJSON(w, r, &in) {
		return
	}
	if msg := in.check(id == ""); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if in.Who != nil {
		for _, wid := range *in.Who {
			if memberByIDIn(s.store.Members(), wid) == nil { // never quietly dropped (and so shown to everyone)
				writeError(w, http.StatusBadRequest, "pick people in the family")
				return
			}
		}
	}
	by := me.ID
	if id != "" {
		cur, err := s.cal.event(id, s.store.Members())
		if err != nil || !s.seesEvent(me, cur) {
			writeError(w, http.StatusNotFound, "no such event")
			return
		}
		by = cur.By
		if in.Personal != nil && *in.Personal == cur.Personal {
			in.Personal = nil // unchanged: no need to be its maker
		}
	}
	if in.Personal != nil && !mayKeepPersonal(me, by) {
		writeError(w, http.StatusForbidden, "only the one who made it moves it between their own calendar and the family's")
		return
	}
	if id == "" {
		in.By = &me.ID // who added it decides, with admins, who may delete it
	}
	before := s.cal.copy(id)
	ev, err := s.cal.save(id, in, s.store.Members())
	if errors.Is(err, errNoEvent) {
		writeError(w, http.StatusNotFound, "no such event")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save the event")
		return
	}
	if after := s.cal.copy(id); id != "" && after != before {
		s.offerUndo(w, me, "calendar", said("Changed", ev.Title), func() error { return s.cal.putBack(id, before, after) })
	}
	// A new event at a kind of place the family hasn't made a fence for ("Dentist (Sam)"): suggest one.
	if id == "" {
		title := ""
		if in.Title != nil {
			title = *in.Title
		}
		if name := s.suggestFence(me, title); name != "" {
			var m map[string]any
			if b, err := json.Marshal(ev); err == nil && json.Unmarshal(b, &m) == nil {
				m["suggestFence"] = name
				writeJSON(w, http.StatusOK, m)
				return
			}
		}
	}
	writeJSON(w, http.StatusOK, ev)
}

// placeWords are kinds of place an appointment's name gives away: the word, and what to call the fence.
var placeWords = map[string]string{
	"dentist": "Dentist", "orthodontist": "Orthodontist", "doctor": "Doctor", "dr": "Doctor", "pediatrician": "Pediatrician", "paediatrician": "Pediatrician",
	"optometrist": "Optometrist", "eye doctor": "Eye doctor", "vet": "Vet", "clinic": "Clinic", "hospital": "Hospital", "pharmacy": "Pharmacy",
	"school": "School", "daycare": "Daycare", "preschool": "Preschool", "gym": "Gym", "library": "Library", "church": "Church", "barber": "Barber",
	"salon": "Salon", "swim": "Pool", "pool": "Pool", "co-op": "Co-op", "therapist": "Therapist", "counselor": "Counselor",
}

// suggestFence: the name of a fence worth making for an event, or "" (nothing to suggest, or the family has one).
func (s *Server) suggestFence(me *Member, title string) string {
	t := " " + strings.ToLower(strings.NewReplacer("(", " ", ")", " ", ",", " ", ".", " ").Replace(title)) + " "
	name := ""
	for word, label := range placeWords {
		if strings.Contains(t, " "+word+" ") && (name == "" || len(word) > len(name)) {
			name = label
		}
	}
	if name == "" {
		return ""
	}
	for _, p := range s.store.PlacesFor(me.ID) {
		if strings.Contains(strings.ToLower(p.Name), strings.ToLower(name)) {
			return ""
		}
	}
	return name
}

func (s *Server) handleDeleteEvent(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.calendarSetup(w, me) {
		return
	}
	if !me.may("calendar/delete_own") {
		writeError(w, http.StatusForbidden, "you can see the calendar, but not change it")
		return
	}
	// A repeating event can lose just one showing (?scope=one&at=<ms>), that
	// showing and the rest (?scope=after&at=<ms>), the ones before it (?scope=before&at=<ms>),
	// or all of it (no scope, or "all").
	scope := r.URL.Query().Get("scope")
	var at time.Time
	if scope == DeleteOne || scope == DeleteAfter || scope == DeleteBefore {
		ms, err := strconv.ParseInt(r.URL.Query().Get("at"), 10, 64)
		if err != nil || ms <= 0 {
			writeError(w, http.StatusBadRequest, "say which showing (at)")
			return
		}
		at = time.UnixMilli(ms)
	}
	ev, err := s.cal.event(r.PathValue("id"), s.store.Members())
	if err != nil || !s.seesEvent(me, ev) {
		writeError(w, http.StatusNotFound, "no such event")
		return
	}
	if !mayDelete(me, ev.By) {
		writeError(w, http.StatusForbidden, cantDeleteWhy(ev.By, s.nameOf(ev.By)))
		return
	}
	before := s.cal.copy(ev.ID)
	if err := s.cal.removeShowings(r.PathValue("id"), scope, at, s.store.Members()); errors.Is(err, errNotShowing) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	} else if err != nil {
		writeError(w, http.StatusNotFound, "no such event")
		return
	}
	after := s.cal.copy(ev.ID)
	s.offerUndo(w, me, "calendar", said("Removed", ev.Title), func() error { return s.cal.putBack(ev.ID, before, after) })
	w.WriteHeader(http.StatusNoContent)
}

// PUT /api/calendar/week-start {weekStart: "mon", "sun" or ""}: which day calendars start the week on (parents).
func (s *Server) handleWeekStart(w http.ResponseWriter, r *http.Request, me *Member) {
	if !me.may("calendar/manage") {
		writeError(w, http.StatusForbidden, "a grown-up sets this")
		return
	}
	var body struct {
		WeekStart string `json:"weekStart"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.WeekStart != "mon" && body.WeekStart != "sun" {
		body.WeekStart = ""
	}
	s.store.mu.Lock()
	s.store.d.WeekStart = body.WeekStart
	err := s.store.saveLocked()
	s.store.mu.Unlock()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"weekStart": body.WeekStart})
}
