package main

// Routines: routines (checklists that come round again: Morning, After school,
// Bedtime) and which one is current for each person now. A routine is a note in
// Routines/ (type: routine), with when it starts and on which days:
//
//	---
//	type: routine
//	who: ["[[Sam]]", "[[Mia]]"]
//	starts: "19:30"
//	ends: "20:30"
//	days: [mon, tue, wed, thu, fri]
//	---
//	# Bedtime
//
//	- [ ] Bath
//	- [ ] Brush teeth
//
// Routine notes in Schedules/ (type: rhythm, "- 07:00 [[Morning]]" lines) can set
// the times too. A routine is a list to go by: its steps can be ticked for this
// time round, and when it comes round again (or is started by hand) the ticks clear.
// It stays on until its end time if it has one, otherwise until the next one starts.
//
// Meals: the week's meals (Meals/2026-W49.md: "## Mon 2026-11-30" then
// "- Dinner: Lasagne") and recipes (Meals/Recipes/, with "## Ingredients" as task
// lines), whose ingredients can go straight onto the shopping list.

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

var weekdayKeys = []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}

// routineSlot: a routine coming round at a time on some days.
type routineSlot struct {
	routineID string
	at        int // minutes after midnight
	until     int // when it ends (minutes after midnight); -1: when the next one starts
	days      []string
	who       []string // member ids (empty: everyone)
}

var routinePlanLineRe = regexp.MustCompile(`^\s*-\s*(\d{1,2}:\d{2})\s+\[\[([^\]|]+)`)

// slots: every time a routine comes round, from routines' own "starts" and from routinePlan notes.
func (s *Server) routineSlots(routines []List, members []Member) []routineSlot {
	out := []routineSlot{}
	byTitle := map[string]List{}
	for _, r := range routines {
		if r.Paused { // in the bank: only started by hand
			continue
		}
		byTitle[strings.ToLower(r.Title)] = r
		switch {
		case r.AllDay: // from the start of the family's day to its end
			out = append(out, routineSlot{r.ID, dayEndMinutes(), -1, lower(r.Days), r.Who})
		case r.Starts != "":
			out = append(out, routineSlot{r.ID, clockMinutes(r.Starts), endMinutes(r), lower(r.Days), r.Who})
		}
	}
	dir := filepath.Join(s.vault.dir, "Schedules")
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		n, err := readNote(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		if t, _ := n.field("type"); t != "rhythm" {
			continue
		}
		_, days := n.field("days")
		_, whoRaw := n.field("who")
		who := []string{}
		for _, w := range whoRaw {
			if m := memberByName(members, linkName(w)); m != nil {
				who = append(who, m.ID)
			}
		}
		for _, line := range strings.Split(n.body, "\n") {
			m := routinePlanLineRe.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			if r, ok := byTitle[strings.ToLower(strings.TrimSpace(m[2]))]; ok {
				w := who
				if len(w) == 0 {
					w = r.Who
				}
				out = append(out, routineSlot{r.ID, clockMinutes(m[1]), endMinutes(r), lower(days), w})
			}
		}
	}
	return out
}

// endMinutes: a routine's end time, or -1 (it runs until the next one starts).
func endMinutes(r List) int {
	if r.Ends == "" || !clockOnly.MatchString(r.Ends) {
		return -1
	}
	return clockMinutes(r.Ends)
}

func lower(xs []string) []string {
	out := make([]string, 0, len(xs))
	for _, x := range xs {
		out = append(out, strings.ToLower(strings.TrimSpace(x))[:min(3, len(strings.TrimSpace(x)))])
	}
	return out
}

// currentRoutines: for each person, the routine that's current now (the latest
// one to have started today), and when it started. "Today" is the family's day: it
// runs until the day ends (see familytime.go), so an evening routine can run past
// midnight, and nothing carries over into the next day.
func (s *Server) currentRoutines(routines []List, members []Member, now time.Time) map[string]struct {
	ID    string
	Since time.Time
} {
	slots := s.routineSlots(routines, members)
	fd := familyDay(now)
	day := weekdayKeys[fd.Weekday()]
	mins := dayMinutes(now)
	out := map[string]struct {
		ID    string
		Since time.Time
	}{}
	byID := map[string]List{}
	for _, r := range routines {
		byID[r.ID] = r
	}
	slotStart := func(at int) time.Time { return time.Date(fd.Year(), fd.Month(), fd.Day(), 0, at, 0, 0, now.Location()) }
	for _, m := range members {
		if m.role() == RoleDependent || m.Display {
			continue
		}
		best, end := -1, -1
		for _, sl := range slots {
			at, until := slotSpan(sl)
			if at > mins || (len(sl.days) > 0 && !containsStr(sl.days, day)) || (len(sl.who) > 0 && !containsStr(sl.who, m.ID)) {
				continue
			}
			// On only once they're at one of its places (see routine_conditions.go). Being there
			// when it comes round counts as arriving, so it stays on after they go (unless it
			// ends on leaving).
			if r := byID[sl.routineID]; len(r.StartArrive) > 0 && (until < 0 || mins < until) {
				if !s.arrivedFor(r.ID, m.ID, slotStart(at)) {
					if !s.atPlace(m, r.StartArrive) {
						continue
					}
					s.addArrivalStart(r.ID, m.ID, now)
				}
			}
			if at > best {
				best, end = at, until
				out[m.ID] = struct {
					ID    string
					Since time.Time
				}{sl.routineID, time.Date(fd.Year(), fd.Month(), fd.Day(), 0, at, 0, 0, now.Location())}
			}
		}
		// Past its end time, or ended another way (they left, or did it all): nothing is on (an
		// earlier routine doesn't come back).
		if best >= 0 && end >= 0 && mins >= end {
			delete(out, m.ID)
		}
		if c, ok := out[m.ID]; ok {
			if _, ended := s.routineEnded(c.ID, m.ID, c.Since); ended {
				delete(out, m.ID)
			}
		}
	}
	return out
}

// slotSpan: when a slot starts and ends in minutes into the family's day (a time before
// the day ends is the small hours, after midnight). until is -1 when it runs until the
// next one starts; an end before the start is after midnight.
func slotSpan(sl routineSlot) (at, until int) {
	b := dayEndMinutes()
	norm := func(m int) int {
		if m < b {
			m += 24 * 60
		}
		return m
	}
	at, until = norm(sl.at), sl.until
	if until >= 0 {
		until = norm(until)
		if until <= at {
			until += 24 * 60
		}
		until = min(until, 24*60+b)
	}
	return at, until
}

// resetRoutines clears a routine's ticks when it comes round again.
func (s *Server) resetRoutines(routines []List, members []Member, now time.Time) {
	for _, cur := range s.currentRoutines(routines, members, now) {
		n, _, err := s.routines.find(cur.ID)
		if err != nil {
			continue
		}
		last, _ := n.field("famlogic_reset")
		stamp := cur.Since.Format(timeLayout)
		if last >= stamp {
			continue
		}
		var who []string
		if i := slices.IndexFunc(routines, func(l List) bool { return l.ID == cur.ID }); i >= 0 {
			who = routines[i].Who
		}
		// What wasn't done is marked as missed, if it came round before (not on its first time).
		n.body = clearTicks(n.body, who, last != "")
		_ = noteWriteBody(n)
		_ = noteWriteFront(n, [][2]string{{"famlogic_reset", stamp}})
	}
}

// clearTicks: a routine's steps, all not done, for a fresh time round. With markMissed, a step
// that wasn't done last time gets %%missed%% (on one for several people, %%missed:<ids>%%, for
// those who hadn't); the marks from the time before go.
func clearTicks(body string, who []string, markMissed bool) string {
	people := slices.DeleteFunc(slices.Clone(who), func(w string) bool { return w == "everyone" })
	shared := len(people) >= 2
	lines := strings.Split(body, "\n")
	for i, l := range lines {
		m := taskLineRe.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		raw := m[3]
		var doneBy []string
		if d := doneByMarkRe.FindStringSubmatch(raw); d != nil {
			doneBy = strings.Split(d[1], ",")
		}
		text := strings.TrimSpace(missedMarkRe.ReplaceAllString(doneByMarkRe.ReplaceAllString(doneMarkRe.ReplaceAllString(raw, ""), ""), ""))
		ln := m[1] + "- [ ] " + text
		if markMissed && m[2] == " " {
			if shared {
				var missed []string
				for _, p := range people {
					if !slices.Contains(doneBy, p) {
						missed = append(missed, p)
					}
				}
				if len(missed) > 0 {
					ln += " %%missed:" + strings.Join(missed, ",") + "%%"
				}
			} else {
				ln += " %%missed%%"
			}
		}
		lines[i] = ln
	}
	return strings.Join(lines, "\n")
}

// routineSetup checks routines can be used, and that they may see them.
func (s *Server) routineSetup(w http.ResponseWriter, me *Member) bool {
	if s.routines == nil {
		writeError(w, http.StatusServiceUnavailable, "this needs the notes vault, which isn't available on this server")
		return false
	}
	if !me.may("routines/view") {
		writeError(w, http.StatusForbidden, "that isn't switched on for you")
		return false
	}
	return true
}

// seesRoutine: theirs, one for nobody in particular if they may see those (a younger child sees
// only what they're given by name), or anyone's for whoever ticks off for the family.
func seesRoutine(me *Member, l List) bool {
	return containsStr(l.Who, me.ID) || me.may("routines/complete_others") || (l.forAnyone() && me.may("routines/view_all"))
}

// GET /api/routines: every routine, and which is current for whom.
func (s *Server) handleRoutines(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.routineSetup(w, me) {
		return
	}
	members := s.store.Members()
	all := s.routines.all(members)
	s.resetRoutines(all, members, time.Now())
	all = s.routines.all(members)
	out := []List{}
	for _, l := range all {
		if seesRoutine(me, l) && (!me.Display || sharedWithHouse(me, l.audience(), members)) {
			// Each item's picture, for children who don't read yet.
			l = routineFor(l, me)
			// How it ended today, for each person it ended for (that the person asking may see).
			fd := familyDay(time.Now())
			for who, e := range s.lastEnds(l.ID) {
				if familyDay(time.UnixMilli(e.At)).Equal(fd) && (who == me.ID || me.may("routines/complete_others")) {
					if l.Ended == nil {
						l.Ended = map[string]string{}
					}
					l.Ended[who] = endWords(e)
				}
			}
			out = append(out, l)
		}
	}
	now := map[string]string{}
	for id, cur := range s.currentRoutines(all, members, time.Now()) {
		now[id] = cur.ID
	}
	writeJSON(w, http.StatusOK, map[string]any{"routines": out, "now": now, "active": s.activeRoutines(all, members, now),
		"canEdit": me.may("routines/edit_shared")})
}

// POST /api/routines {title, who, starts, ends, allDay, days, items}: a parent makes a routine.
func (s *Server) handleCreateRoutine(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.routineSetup(w, me) {
		return
	}
	if !me.may("routines/edit_shared") {
		writeError(w, http.StatusForbidden, "ask a grown-up")
		return
	}
	var body struct {
		Title  string   `json:"title"`
		Who    []string `json:"who"`
		Starts string   `json:"starts"`
		Ends   string   `json:"ends"`
		AllDay bool     `json:"allDay"`
		Days   []string `json:"days"`
		Items  []string `json:"items"`
		// Other starts and ends (see routine_conditions.go).
		StartArrive []string `json:"startArrive"`
		EndLeave    []string `json:"endLeave"`
		EndDone     bool     `json:"endDone"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	title := strings.TrimSpace(body.Title)
	if title == "" || utf8.RuneCountInString(title) > 60 {
		writeError(w, http.StatusBadRequest, "a routine needs a name")
		return
	}
	if msg := routineTimesProblem(body.Starts, body.Ends, body.AllDay, body.Days); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	members := s.store.Members()
	l, err := s.routines.create(title, "routine", body.Who, members, me.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save")
		return
	}
	n, _, _ := s.routines.find(l.ID)
	fields := [][2]string{}
	if body.AllDay {
		fields = append(fields, [2]string{"all_day", "true"})
	}
	if body.Starts != "" && !body.AllDay {
		fields = append(fields, [2]string{"starts", yamlString(body.Starts)})
	}
	if body.Ends != "" && !body.AllDay {
		fields = append(fields, [2]string{"ends", yamlString(body.Ends)})
	}
	if len(body.Days) > 0 {
		fields = append(fields, [2]string{"days", "[" + strings.Join(lower(body.Days), ", ") + "]"})
	}
	if len(body.StartArrive) > 0 {
		fields = append(fields, [2]string{"start_arrive", placesField(body.StartArrive)})
	}
	if len(body.EndLeave) > 0 {
		fields = append(fields, [2]string{"end_leave", placesField(body.EndLeave)})
	}
	if body.EndDone {
		fields = append(fields, [2]string{"end_done", "true"})
	}
	if len(fields) > 0 {
		noteWriteFront(n, fields)
	}
	for _, it := range body.Items {
		if t := strings.TrimSpace(it); t != "" {
			l, _ = s.routines.addItem(l.ID, t, "", "", "", members)
		}
	}
	l, _ = s.routines.get(l.ID, members)
	writeJSON(w, http.StatusOK, l)
}

// POST /api/routines/{id}/items/{item} {done}: anyone it's for ticks.
func (s *Server) handleTickRoutine(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.routineSetup(w, me) {
		return
	}
	members := s.store.Members()
	l, err := s.routines.get(r.PathValue("id"), members)
	if err != nil || !seesRoutine(me, l) || !me.may("routines/complete") || (me.Display && !sharedWithHouse(me, l.audience(), members)) {
		writeError(w, http.StatusNotFound, "no such routine")
		return
	}
	var body struct {
		Done bool `json:"done"`
		// For: whose tick, on a routine for several people (a grown-up or a display ticking for
		// someone). Without it: the person ticking, if it's for them; otherwise everyone's at once.
		For string `json:"for"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	var got List
	person := ""
	if sharedRoutine(l) {
		switch {
		case body.For != "" && body.For != me.ID:
			if !me.may("routines/complete_others") || !containsStr(l.Who, body.For) {
				writeError(w, http.StatusForbidden, "you tick a routine for yourself (a grown-up can for anyone it's for)")
				return
			}
			person = body.For
		case containsStr(l.Who, me.ID):
			person = me.ID
		}
	}
	if person != "" {
		got, _, err = s.routines.setDoneByPerson(l.ID, r.PathValue("item"), person, body.Done, l.Who, members)
	} else {
		got, err = s.routines.setDone(l.ID, r.PathValue("item"), body.Done, members)
	}
	if err != nil {
		writeError(w, http.StatusNotFound, "that step isn't there any more")
		return
	}
	if body.Done {
		people := []string{person}
		if person == "" {
			people = got.Who
			if len(people) == 0 {
				people = []string{me.ID}
			}
		}
		s.routineDoneBy(got, people)
	}
	writeJSON(w, http.StatusOK, routineFor(got, me))
}

func (s *Server) handleArchiveRoutine(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.routineSetup(w, me) {
		return
	}
	if !me.may("routines/remove") {
		writeError(w, http.StatusForbidden, "ask a grown-up")
		return
	}
	if err := s.routines.archive(r.PathValue("id")); err != nil {
		writeError(w, http.StatusNotFound, "no such routine")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// moduleOn checks a vault module is available and on for this person.
func (s *Server) moduleOn(w http.ResponseWriter, me *Member, module string, ready bool) bool {
	if !ready {
		writeError(w, http.StatusServiceUnavailable, "this needs the notes vault, which isn't available on this server")
		return false
	}
	if !s.store.Modules().Enabled[module] || me.level(module) == LevelOff {
		writeError(w, http.StatusForbidden, "that isn't switched on for you")
		return false
	}
	return true
}

// ---- Meals: meals and recipes

type MealDay struct {
	Date  string            `json:"date"`
	Meals map[string]string `json:"meals"` // Breakfast, Lunch, Dinner… → dish
}

type Recipe struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Ingredients []string `json:"ingredients"`
	Method      string   `json:"method,omitempty"` // Markdown
	Serves      string   `json:"serves,omitempty"`
	Tags        []string `json:"tags"`             // the family's own tags (Dinner, Quick, Grandma's)
	By          string   `json:"by,omitempty"`     // who added it (member id)
	Locked      bool     `json:"locked,omitempty"` // only parents and whoever added it may change it
	path        string
}

// The meal slots a day can have, in order. The family picks which show (Settings
// on the Meals page); "Breakfast, Lunch, Dinner" to start.
var mealSlots = []string{"Morning snack", "Breakfast", "Brunch", "Lunch", "Afternoon snack", "Dinner", "Midnight snack"}

var mealLineRe = regexp.MustCompile(`^\s*-\s*([^:]{1,40}):\s*(.*)$`)

func isoWeek(t time.Time) string {
	y, w := t.ISOWeek()
	return fmt.Sprintf("%d-W%02d", y, w)
}

// weekStart: the Monday of an ISO week like 2026-W49.
func weekStart(week string) (time.Time, bool) {
	var y, w int
	if _, err := fmt.Sscanf(week, "%d-W%d", &y, &w); err != nil || w < 1 || w > 53 {
		return time.Time{}, false
	}
	jan4 := time.Date(y, 1, 4, 0, 0, 0, 0, time.Local)
	monday := jan4.AddDate(0, 0, -((int(jan4.Weekday()) + 6) % 7))
	return monday.AddDate(0, 0, (w-1)*7), true
}

func (s *Server) mealsPath(week string) string {
	return filepath.Join(s.vault.dir, "Meals", week+".md")
}

func (s *Server) readWeek(week string) []MealDay {
	start, _ := weekStart(week)
	days := make([]MealDay, 7)
	for i := range days {
		days[i] = MealDay{Date: start.AddDate(0, 0, i).Format(dayLayout), Meals: map[string]string{}}
	}
	n, err := readNote(s.mealsPath(week))
	if err != nil {
		return days
	}
	cur := -1
	for _, line := range strings.Split(n.body, "\n") {
		if h, ok := strings.CutPrefix(line, "## "); ok {
			cur = -1
			for i, d := range days {
				if strings.Contains(h, d.Date) {
					cur = i
				}
			}
			continue
		}
		if m := mealLineRe.FindStringSubmatch(line); m != nil && cur >= 0 {
			days[cur].Meals[strings.TrimSpace(m[1])] = strings.TrimSpace(strings.NewReplacer("[[", "", "]]", "").Replace(m[2]))
		}
	}
	return days
}

func (s *Server) writeWeek(week string, days []MealDay) error {
	var b strings.Builder
	_, w, _ := strings.Cut(week, "-W")
	fmt.Fprintf(&b, "---\ntype: meals\nweek: %s\n---\n# Meals, week %s\n", week, strings.TrimLeft(w, "0"))
	order := mealSlots
	for _, d := range days {
		t, _ := time.Parse(dayLayout, d.Date)
		fmt.Fprintf(&b, "\n## %s %s\n", t.Format("Mon"), d.Date)
		keys := []string{}
		for k := range d.Meals {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			ai, bi := indexOf(order, keys[i]), indexOf(order, keys[j])
			if ai != bi {
				return ai < bi
			}
			return keys[i] < keys[j]
		})
		for _, k := range keys {
			if d.Meals[k] != "" {
				fmt.Fprintf(&b, "- %s: %s\n", k, d.Meals[k])
			}
		}
	}
	if err := os.MkdirAll(filepath.Dir(s.mealsPath(week)), 0o755); err != nil {
		return err
	}
	return writeAtomic(s.mealsPath(week), []byte(b.String()))
}

func indexOf(xs []string, x string) int {
	for i, y := range xs {
		if y == x {
			return i
		}
	}
	return len(xs)
}

func (s *Server) recipes() []Recipe {
	dir := filepath.Join(s.vault.dir, "Meals", "Recipes")
	entries, _ := os.ReadDir(dir)
	out := []Recipe{}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		n, err := readNote(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		if t, _ := n.field("type"); t != "recipe" {
			continue
		}
		id, _ := n.field("famlogic_id")
		if id == "" {
			id = "r" + randomHex(5)
			noteWriteFront(n, [][2]string{{"famlogic_id", id}})
		}
		rc := Recipe{ID: id, Title: strings.TrimSuffix(e.Name(), ".md"), Ingredients: []string{}}
		if t := noteTitle(n); t != "" {
			rc.Title = t
		}
		rc.Serves, _ = n.field("serves")
		rc.path = filepath.Join(dir, e.Name())
		_, rc.Tags = n.field("tags")
		if rc.Tags == nil {
			rc.Tags = []string{}
		}
		rc.By, _ = n.field("by")
		if l, _ := n.field("locked"); l == "true" {
			rc.Locked = true
		}
		section := ""
		var method []string
		for _, line := range strings.Split(n.body, "\n") {
			if h, ok := strings.CutPrefix(line, "## "); ok {
				section = strings.ToLower(strings.TrimSpace(h))
				continue
			}
			switch section {
			case "ingredients":
				if m := taskLineRe.FindStringSubmatch(line); m != nil {
					rc.Ingredients = append(rc.Ingredients, strings.TrimSpace(m[3]))
				} else if t := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "- ")); t != "" {
					rc.Ingredients = append(rc.Ingredients, t)
				}
			case "method":
				method = append(method, line)
			}
		}
		rc.Method = strings.TrimSpace(strings.Join(method, "\n"))
		out = append(out, rc)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title) })
	return out
}

// GET /api/meals?week=2026-W49 (default: this week), with the recipes.
func (s *Server) handleMeals(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.moduleOn(w, me, "meals", s.vault != nil) {
		return
	}
	week := r.URL.Query().Get("week")
	if _, ok := weekStart(week); !ok {
		week = isoWeek(time.Now())
	}
	writeJSON(w, http.StatusOK, map[string]any{"week": week, "days": s.readWeek(week), "recipes": s.recipes(),
		"canEdit": isAdult(me) || levelAtLeast(me.level("meals"), LevelAdd), "slots": mealSlots, "shownSlots": s.shownSlots()})
}

// PUT /api/meals/{week} {date, meal, dish}: set (or with "" clear) one meal.
func (s *Server) handleSetMeal(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.moduleOn(w, me, "meals", s.vault != nil) {
		return
	}
	if !isAdult(me) && !levelAtLeast(me.level("meals"), LevelAdd) {
		writeError(w, http.StatusForbidden, "ask a grown-up")
		return
	}
	week := r.PathValue("week")
	if _, ok := weekStart(week); !ok {
		writeError(w, http.StatusBadRequest, "a week looks like 2026-W49")
		return
	}
	var body struct {
		Date string `json:"date"`
		Meal string `json:"meal"`
		Dish string `json:"dish"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	meal := strings.TrimSpace(body.Meal)
	if meal == "" || strings.ContainsAny(meal, ":\n") || utf8.RuneCountInString(meal) > 30 || utf8.RuneCountInString(body.Dish) > 100 {
		writeError(w, http.StatusBadRequest, "a meal (like Dinner) and a dish of up to 100 characters")
		return
	}
	days := s.readWeek(week)
	found := false
	for i := range days {
		if days[i].Date == body.Date {
			days[i].Meals[meal] = strings.Join(strings.Fields(body.Dish), " ")
			found = true
		}
	}
	if !found {
		writeError(w, http.StatusBadRequest, "that day isn't in that week")
		return
	}
	if err := s.writeWeek(week, days); err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"week": week, "days": days})
}

// POST /api/recipes {title, ingredients, method, serves}
func (s *Server) handleAddRecipe(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.moduleOn(w, me, "meals", s.vault != nil) {
		return
	}
	if !isAdult(me) && !levelAtLeast(me.level("meals"), LevelFull) {
		writeError(w, http.StatusForbidden, "ask a grown-up")
		return
	}
	var body struct {
		Title       string   `json:"title"`
		Ingredients []string `json:"ingredients"`
		Method      string   `json:"method"`
		Serves      string   `json:"serves"`
		Tags        []string `json:"tags"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	title := strings.TrimSpace(body.Title)
	if title == "" || utf8.RuneCountInString(title) > 80 {
		writeError(w, http.StatusBadRequest, "a recipe needs a name")
		return
	}
	dir := filepath.Join(s.vault.dir, "Meals", "Recipes")
	os.MkdirAll(dir, 0o755)
	path := filepath.Join(dir, noteName(title)+".md")
	for i := 2; fileExists(path); i++ {
		path = filepath.Join(dir, fmt.Sprintf("%s (%d).md", noteName(title), i))
	}
	var b strings.Builder
	id := "r" + randomHex(5)
	fmt.Fprintf(&b, "---\ntype: recipe\nfamlogic_id: %s\nby: %s\n", id, me.ID)
	if body.Serves != "" {
		fmt.Fprintf(&b, "serves: %s\n", yamlString(body.Serves))
	}
	if t := cleanTags(body.Tags); len(t) > 0 {
		fmt.Fprintf(&b, "tags: [%s]\n", strings.Join(t, ", "))
	}
	fmt.Fprintf(&b, "---\n# %s\n\n## Ingredients\n", title)
	for _, it := range body.Ingredients {
		if t := strings.TrimSpace(it); t != "" {
			fmt.Fprintf(&b, "- [ ] %s\n", t)
		}
	}
	fmt.Fprintf(&b, "\n## Method\n%s\n", strings.TrimSpace(body.Method))
	if err := writeAtomic(path, []byte(b.String())); err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't save")
		return
	}
	for _, rc := range s.recipes() {
		if rc.ID == id {
			writeJSON(w, http.StatusOK, rc)
			return
		}
	}
	writeError(w, http.StatusInternalServerError, "couldn't read it back")
}

// POST /api/recipes/{id}/shop: its ingredients go on the shopping list (made if need be).
func (s *Server) handleShopRecipe(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.moduleOn(w, me, "meals", s.vault != nil) || s.lists == nil {
		return
	}
	var rc *Recipe
	for _, x := range s.recipes() {
		if x.ID == r.PathValue("id") {
			x := x
			rc = &x
		}
	}
	if rc == nil {
		writeError(w, http.StatusNotFound, "no such recipe")
		return
	}
	if !s.store.ModuleOn("todos") {
		writeModuleOff(w, "todos") // a list nobody could see
		return
	}
	members := s.store.Members()
	var shop *List
	for _, l := range s.lists.all(members) {
		if l.Kind == "list" && strings.EqualFold(l.Title, "Shopping") {
			l := l
			shop = &l
		}
	}
	if shop == nil {
		l, err := s.lists.create("Shopping", "list", nil, members, me.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "couldn't make the shopping list")
			return
		}
		shop = &l
	}
	have := map[string]bool{}
	for _, it := range shop.Items {
		if !it.Done {
			have[strings.ToLower(it.Text)] = true
		}
	}
	added := 0
	for _, ing := range rc.Ingredients {
		if !have[strings.ToLower(ing)] {
			s.lists.addItemBy(shop.ID, ing, "", "", "", "", me.ID, members)
			added++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"added": added, "list": shop.ID})
}

// sharedRoutine: a routine for two or more particular people, where each keeps their own ticks.
func sharedRoutine(l List) bool {
	n := 0
	for _, w := range l.Who {
		if w != "everyone" {
			n++
		}
	}
	return n >= 2
}

// routineFor is a routine as one person sees it: each step's picture, and on a routine for several
// people, their own ticks (doneBy says who's done each step).
func routineFor(l List, me *Member) List {
	mine := sharedRoutine(l) && me != nil && containsStr(l.Who, me.ID)
	items := make([]ListItem, len(l.Items))
	for i, it := range l.Items {
		it.Emoji, it.Text = routineEmoji(it.Text)
		if mine {
			it.Done = it.Done || slices.Contains(it.DoneBy, me.ID)
			it.Missed = slices.Contains(it.MissedBy, me.ID)
		}
		items[i] = it
	}
	l.Items = items
	return l
}
