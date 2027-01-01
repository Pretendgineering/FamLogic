package main

// Tasks that wait for other tasks: "Hang out the washing" after "Run the washing machine". Until
// then it's NotYet, like one that hasn't started (task_conditions.go): out of what's to do now.
// A to-do waits for others on its own list, and a chore for other chores. Nothing is stored about
// how it stands: it's worked out from the others each time, so unticking one makes it wait again.
//
// A task never waits for one that's gone, or that ended without being done, nor round in a circle
// (only possible in a note changed by hand): it would never come back.
//
// On a list's lines it's written as Obsidian's Tasks plugin does: 🆔 k3f9a1 on the one waited
// for, ⛔ k3f9a1 on the one that waits. In a chore's note: after: [<the other's famlogic_id>]
// (or its name, if written by hand).

import (
	"regexp"
	"slices"
	"strings"
	"time"
)

var (
	idMarkRe    = regexp.MustCompile(`\s*🆔\s*([A-Za-z0-9_-]+)`)
	afterMarkRe = regexp.MustCompile(`\s*⛔\s*([A-Za-z0-9_-]+(?:\s*,\s*[A-Za-z0-9_-]+)*)`)
)

const maxAfter = 10 // how many a task can wait for

// leadsTo: whether from waits for target, or for something that does.
func leadsTo(from, target string, after func(string) []string) bool {
	seen := map[string]bool{}
	var walk func(string) bool
	walk = func(id string) bool {
		if seen[id] {
			return false
		}
		seen[id] = true
		return slices.ContainsFunc(after(id), func(next string) bool { return next == target || walk(next) })
	}
	return walk(from)
}

// checkAfter says what's wrong with id ("" for a new one) waiting for these.
func checkAfter(id string, want []string, known func(string) bool, after func(string) []string) string {
	if len(want) > maxAfter {
		return "it can wait for up to 10 others"
	}
	for _, w := range want {
		switch {
		case !known(w):
			return "what it waits for isn't there any more"
		case id != "" && (w == id || leadsTo(w, id, after)):
			return "they'd be waiting for each other"
		}
	}
	return ""
}

// ---- a list's items

// parseWaits reads an item's own mark and the marks it waits for off its text.
func parseWaits(it *ListItem, text string) string {
	if m := idMarkRe.FindStringSubmatch(text); m != nil {
		it.mark = m[1]
		text = idMarkRe.ReplaceAllString(text, "")
	}
	if m := afterMarkRe.FindStringSubmatch(text); m != nil {
		it.afterMarks = splitList(m[1])
		text = afterMarkRe.ReplaceAllString(text, "")
	}
	return text
}

func waitMarks(it ListItem) string {
	s := ""
	if it.mark != "" {
		s += " 🆔 " + it.mark
	}
	if len(it.afterMarks) > 0 {
		s += " ⛔ " + strings.Join(it.afterMarks, ",")
	}
	return s
}

// settleWaits works out which items are waiting for others, once it's known what's done.
func settleWaits(items []ListItem) {
	byMark, byID := map[string]string{}, map[string]*ListItem{}
	for i := range items {
		if items[i].mark != "" {
			byMark[items[i].mark] = items[i].ID
		}
		byID[items[i].ID] = &items[i]
	}
	for i := range items {
		items[i].After = nil
		for _, m := range items[i].afterMarks {
			if id, ok := byMark[m]; ok && !slices.Contains(items[i].After, id) {
				items[i].After = append(items[i].After, id)
			}
		}
	}
	after := func(id string) []string { return byID[id].After }
	for i := range items {
		it := &items[i]
		if it.Waiting { // settled before, for someone else's ticks
			it.NotYet, it.Waiting = it.notStarted, false
		}
		it.notStarted = it.NotYet
		it.Waiting = !it.Done && it.Ended == "" && !leadsTo(it.ID, it.ID, after) &&
			slices.ContainsFunc(it.After, func(id string) bool { return !byID[id].Done && byID[id].Ended == "" })
		it.NotYet = it.NotYet || it.Waiting
	}
}

// checkItemAfter says what's wrong with an item ("" for a new one) waiting for these on its list.
func checkItemAfter(l List, item string, want *[]string) string {
	if want == nil {
		return ""
	}
	find := func(id string) int { return slices.IndexFunc(l.Items, func(it ListItem) bool { return it.ID == id }) }
	return checkAfter(item, *want, func(id string) bool { return find(id) >= 0 },
		func(id string) []string {
			if i := find(id); i >= 0 {
				return l.Items[i].After
			}
			return nil
		})
}

// marksFor gives each of these items a mark of its own, if it has none, and returns the marks.
func marksFor(lines []string, items []string) ([]string, error) {
	at := make([]int, len(items))
	for i, id := range items {
		if at[i] = lineOf(lines, id); at[i] < 0 {
			return nil, errNoItem
		}
	}
	var marks []string
	for _, i := range at {
		if m := idMarkRe.FindStringSubmatch(lines[i]); m != nil {
			marks = append(marks, m[1])
			continue
		}
		mark := randomHex(3)
		// Before what the server keeps at the end of a line (✅ when, %%by whom%%).
		end := len(lines[i])
		for _, tail := range []string{" ✅", " %%"} {
			if j := strings.Index(lines[i], tail); j >= 0 {
				end = min(end, j)
			}
		}
		lines[i] = lines[i][:end] + " 🆔 " + mark + lines[i][end:]
		marks = append(marks, mark)
	}
	return marks, nil
}

// ---- chores

// settleChoreWaits works out which chores are waiting for others. away: those retired.
func settleChoreWaits(all []Chore, away map[string]bool) {
	byID, byName := map[string]*Chore{}, map[string]string{}
	for i := range all {
		if c := &all[i]; !away[c.ID] {
			byID[c.ID] = c
			byName[strings.ToLower(c.Title)] = c.ID
		}
	}
	for i := range all {
		var ids []string
		for _, a := range all[i].After {
			id := a
			if byID[id] == nil {
				id = byName[strings.ToLower(linkName(a))]
			}
			if id != "" && !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
		all[i].After = ids
	}
	after := func(id string) []string {
		if c := byID[id]; c != nil {
			return c.After
		}
		return nil
	}
	day := familyDay(time.Now()).Format(dayLayout)
	for i := range all {
		c := &all[i]
		c.Waiting = !c.Finished && c.Due <= day && !leadsTo(c.ID, c.ID, after) &&
			slices.ContainsFunc(c.After, func(id string) bool { return choreStillDue(*byID[id], day) })
		c.NotYet = c.NotYet || c.Waiting
	}
}

// choreStillDue: others wait for a one-off until it's done, and for a repeating one while it's due.
func choreStillDue(c Chore, day string) bool {
	if c.Every == "" {
		return !c.Finished
	}
	return c.Due <= day && !slices.ContainsFunc(c.Done, func(d ChoreDone) bool { return d.Date == day })
}

// checkChoreAfter says what's wrong with a chore ("" for a new one) waiting for these: chores me
// can see, or that it waits for already.
func (s *Server) checkChoreAfter(me *Member, id string, want *[]string) string {
	if want == nil {
		return ""
	}
	all, err := s.chores.list(s.chorePeople(), false)
	if err != nil {
		return "couldn't read the chores"
	}
	find := func(id string) *Chore {
		if i := slices.IndexFunc(all, func(c Chore) bool { return c.ID == id }); i >= 0 {
			return &all[i]
		}
		return nil
	}
	after := func(id string) []string {
		if c := find(id); c != nil {
			return c.After
		}
		return nil
	}
	already := after(id)
	return checkAfter(id, *want, func(w string) bool {
		c := find(w)
		return c != nil && (seesChore(me, *c) || slices.Contains(already, w))
	}, after)
}
