package main

// Steward changing what's already there: an event's time, place or people; a to-do's words or
// day; a chore's schedule; a routine's steps or times. Each action goes through the same handler
// the console and the apps use, as the person talking (their role, sharing, Admin Mode and the
// creator rules for deleting), so Steward can do no more than they could themselves, and each
// change is journalled for Undo like any other (see assistant_undo.go). Fields not given are
// left as they are.

import (
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var clockOnlyRe = regexp.MustCompile(`^\d{1,2}:\d{2}$`)

// has: whether an argument was given at all (even empty, which clears it).
func given(a map[string]any, k string) bool { _, ok := a[k]; return ok }

// eventMatches: the events whose title has every word of find in it (and, with on, that are on
// that day: a one-off starting then, or a repeat that started by then).
func (s *Server) eventMatches(me *Member, find, on string) []CalEvent {
	words := strings.Fields(strings.ToLower(find))
	var out []CalEvent
	for _, e := range s.cal.all(s.store.Members()) {
		if !s.seesEvent(me, e) {
			continue // someone's personal event: not even its title
		}
		t := strings.ToLower(e.Title)
		ok := len(words) > 0
		for _, w := range words {
			ok = ok && strings.Contains(t, w)
		}
		if !ok {
			continue
		}
		if on != "" {
			day := e.Start[:min(10, len(e.Start))]
			if e.RRule == "" && day != on || e.RRule != "" && day > on {
				continue
			}
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}

// stewardEditEvent changes an event: found by id, or by words of its title (and a day). Two or
// more that fit: it asks which, rather than guess.
func (s *Server) stewardEditEvent(me *Member, a map[string]any) any {
	if s.cal == nil {
		return map[string]any{"error": "the calendar needs the notes vault, which isn't set up"}
	}
	members := s.store.Members()
	id := argStr(a, "event_id")
	var ev CalEvent
	if id == "" {
		found := s.eventMatches(me, argStr(a, "find"), argStr(a, "on"))
		switch len(found) {
		case 0:
			return map[string]any{"error": "no event matches that; look with list_events"}
		case 1:
			ev = found[0]
		default:
			var opts []map[string]string
			for _, e := range found[:min(len(found), 6)] {
				opts = append(opts, map[string]string{"id": e.ID, "title": e.Title, "start": e.Start})
			}
			return map[string]any{"ask": "More than one event fits: ask which they mean, then use its event_id.", "matches": opts}
		}
	} else {
		var err error
		if ev, err = s.cal.event(id, members); err != nil || !s.seesEvent(me, ev) {
			return map[string]any{"error": "no such event"}
		}
	}
	body := map[string]any{}
	for _, k := range []string{"title", "where", "notes"} {
		if given(a, k) {
			body[k] = argStr(a, k)
		}
	}
	if given(a, "who") {
		body["who"] = s.peopleIDs(a["who"])
	}
	oldDay := ev.Start[:min(10, len(ev.Start))]
	start, end := argStr(a, "start"), argStr(a, "end")
	// A time without a day keeps the event's day ("make it 3pm").
	if clockOnlyRe.MatchString(start) {
		start = oldDay + "T" + pad2(start)
	}
	newDay := oldDay
	if start != "" {
		newDay = start[:min(10, len(start))]
	}
	if clockOnlyRe.MatchString(end) {
		end = newDay + "T" + pad2(end)
	}
	if start != "" {
		body["start"] = start
		if !given(a, "end") {
			// Moving the start: an all-day event given a time has no end yet (it's an hour);
			// a timed one keeps its length; one made all day loses its time.
			switch {
			case ev.AllDay || len(start) == 10:
				body["end"] = ""
			case ev.End != "" && len(ev.End) > 10:
				if os0, err1 := time.ParseInLocation("2006-01-02T15:04", ev.Start, time.Local); err1 == nil {
					if oe, err2 := time.ParseInLocation("2006-01-02T15:04", ev.End, time.Local); err2 == nil {
						if ns, err3 := time.ParseInLocation("2006-01-02T15:04", start, time.Local); err3 == nil {
							body["end"] = ns.Add(oe.Sub(os0)).Format("2006-01-02T15:04")
						}
					}
				}
			}
		}
	}
	if given(a, "end") {
		body["end"] = end
	}
	if len(body) == 0 {
		return map[string]any{"error": "say what to change (start, end, where, title, who or notes)"}
	}
	return s.callAs(me, s.handleSaveEvent, "PATCH", "/api/events/"+url.PathEscape(ev.ID), map[string]string{"id": ev.ID}, body)
}

// pad2: 9:30 → 09:30.
func pad2(clock string) string {
	if len(clock) == 4 {
		return "0" + clock
	}
	return clock
}

// optional copies the arguments that were given into a request body (under the handler's names).
func optional(a map[string]any, body map[string]any, keys map[string]string) {
	for from, to := range keys {
		if given(a, from) {
			body[to] = a[from]
		}
	}
}

var stewardEditTools = []assistantTool{
	{"edit_event", "Change an event already on the calendar: its time (all day to a time, or a new time), place, name, people or notes. Anything not given stays as it is.", obj(map[string]any{
		"event_id": str("The event's id (from list_events or add_event); or leave empty and give find"),
		"find":     str("Words of its name, to find it when you don't have the id"),
		"on":       str("With find: the day it's on, YYYY-MM-DD"),
		"start":    str("New start: YYYY-MM-DDTHH:MM, HH:MM (same day), or YYYY-MM-DD for all day"),
		"end":      str("New end, same forms; empty to clear it"),
		"where":    str("New place"),
		"title":    str("New name"),
		"who":      map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Names: who it's for now"},
		"notes":    str("New notes"),
	}),
		func(s *Server, me *Member, a map[string]any) any { return s.stewardEditEvent(me, a) }},
	{"delete_event", "Take an event off the calendar (whoever added it, or an admin, may). For one showing of a repeat give at.", obj(map[string]any{
		"event_id": str("The event's id"),
		"at":       map[string]any{"type": "integer", "description": "Optional: one showing's start (unix ms, from list_events): only that one goes"},
		"which":    str("With at: one, after (it and later) or before (earlier ones)"),
	}, "event_id"),
		func(s *Server, me *Member, a map[string]any) any {
			id := argStr(a, "event_id")
			target := "/api/events/" + url.PathEscape(id)
			if at, ok := a["at"].(float64); ok && at > 0 {
				which := argStr(a, "which")
				if which != DeleteAfter && which != DeleteBefore {
					which = DeleteOne
				}
				target += "?scope=" + which + "&at=" + strconv.FormatInt(int64(at), 10)
			}
			return s.callAs(me, s.handleDeleteEvent, "DELETE", target, map[string]string{"id": id}, nil)
		}},
	{"edit_list_item", "Change an item on a list or to-do: its words, who it's for, its day, link or points. Anything not given stays as it is.", obj(map[string]any{
		"list_id":     str("The list's id"),
		"item_id":     str("The item's id"),
		"text":        str("New words"),
		"who":         str("Name of who it's for now (empty: anyone)"),
		"due":         str("Day it's due, YYYY-MM-DD (empty to clear)"),
		"url":         str("A link (https://…), empty to clear"),
		"points":      map[string]any{"type": "integer", "description": "Points for doing it (parents only)"},
		"startArrive": str("Place: starts on arriving"),
		"endsAt":      str("YYYY-MM-DD HH:MM it ends by"),
		"endLeave":    str("Place: ends on leaving"),
		"after":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Item ids it waits for"},
	}, "list_id", "item_id"),
		func(s *Server, me *Member, a map[string]any) any {
			body := map[string]any{}
			optional(a, body, map[string]string{"text": "text", "due": "due", "url": "url", "points": "points", "startArrive": "startArrive", "endsAt": "endsAt", "endLeave": "endLeave", "after": "after"})
			if given(a, "who") {
				body["who"] = ""
				if w := argStr(a, "who"); w != "" {
					body["who"] = s.personID(w)
				}
			}
			if len(body) == 0 {
				return map[string]any{"error": "say what to change"}
			}
			id, item := argStr(a, "list_id"), argStr(a, "item_id")
			return s.callAs(me, s.handleTickItem, "PATCH", "/api/lists/"+url.PathEscape(id)+"/items/"+url.PathEscape(item), map[string]string{"id": id, "item": item}, body)
		}},
	{"remove_list_item", "Take an item off a list (whoever added it, or an admin, may).", obj(map[string]any{
		"list_id": str("The list's id"),
		"item_id": str("The item's id"),
	}, "list_id", "item_id"),
		func(s *Server, me *Member, a map[string]any) any {
			id, item := argStr(a, "list_id"), argStr(a, "item_id")
			return s.callAs(me, s.handleRemoveItem, "DELETE", "/api/lists/"+url.PathEscape(id)+"/items/"+url.PathEscape(item), map[string]string{"id": id, "item": item}, nil)
		}},
	{"update_chore", "Change a chore (parents); anything not given stays as it is.", obj(map[string]any{
		"chore_id":    str("The chore's id (from list_chores)"),
		"title":       str("New name"),
		"who":         map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Names of who does it now"},
		"every":       str("day, weekdays, week, 2 weeks, month, or days like mon,thu; empty for once"),
		"due":         str("Next day it's due, YYYY-MM-DD"),
		"when":        str("Time of day: morning, evening, or HH:MM"),
		"stars":       map[string]any{"type": "integer", "description": "Stars for doing it"},
		"notes":       str("Notes"),
		"fence":       str("Fence to remind at; or empty"),
		"ends":        str("HH:MM it's missed by; empty for none"),
		"endLeave":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Places: missed on leaving"},
		"starts":      str("HH:MM it starts"),
		"startArrive": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Places: starts on arriving"},
		"after":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Chore ids it waits for"},
	}, "chore_id"),
		func(s *Server, me *Member, a map[string]any) any {
			body := map[string]any{}
			optional(a, body, map[string]string{"title": "title", "every": "every", "due": "due", "when": "when", "stars": "stars", "notes": "notes", "fence": "fence", "ends": "ends", "endLeave": "endLeave", "starts": "starts", "startArrive": "startArrive", "after": "after"})
			if given(a, "who") {
				body["who"] = s.peopleIDs(a["who"])
			}
			if len(body) == 0 {
				return map[string]any{"error": "say what to change"}
			}
			id := argStr(a, "chore_id")
			return s.callAs(me, s.handleUpdateChore, "PATCH", "/api/chores/"+url.PathEscape(id), map[string]string{"id": id}, body)
		}},
	{"update_routine", "Change a routine; anything not given stays.", obj(map[string]any{
		"routine_id":  str("Its id"),
		"title":       str(""),
		"who":         map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Names"},
		"starts":      str("HH:MM"),
		"ends":        str("HH:MM"),
		"allDay":      map[string]any{"type": "boolean"},
		"days":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "mon..sun"},
		"items":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "All steps, in order"},
		"paused":      map[string]any{"type": "boolean", "description": "Off"},
		"startArrive": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Places: on once there"},
		"endLeave":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Places: ends on leaving"},
		"endWhenDone": map[string]any{"type": "boolean", "description": "Ends once all done"},
	}, "routine_id"),
		func(s *Server, me *Member, a map[string]any) any {
			body := map[string]any{}
			optional(a, body, map[string]string{"title": "title", "starts": "starts", "ends": "ends", "allDay": "allDay", "days": "days", "items": "items",
				"paused": "paused", "startArrive": "startArrive", "endLeave": "endLeave", "endWhenDone": "endDone"})
			if given(a, "who") {
				body["who"] = s.peopleIDs(a["who"])
			}
			if len(body) == 0 {
				return map[string]any{"error": "say what to change"}
			}
			id := argStr(a, "routine_id")
			return s.callAs(me, s.handleUpdateRoutine, "PUT", "/api/routines/"+url.PathEscape(id), map[string]string{"id": id}, body)
		}},
	{"stop_routine", "Take a routine off now (it comes round again).", obj(map[string]any{
		"routine_id": str("Its id"),
		"who":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Names; empty: the asker"},
	}, "routine_id"),
		func(s *Server, me *Member, a map[string]any) any {
			id := argStr(a, "routine_id")
			return s.callAs(me, s.handleStartRoutine, "POST", "/api/routines/"+url.PathEscape(id)+"/stop", map[string]string{"id": id, "action": "stop"},
				map[string]any{"who": s.peopleIDs(a["who"])})
		}},
}

func init() {
	assistantTools = append(assistantTools, stewardEditTools...)
	more := map[string][]string{
		"calendar": {"edit_event", "delete_event"},
		"lists":    {"edit_list_item", "remove_list_item"},
		"chores":   {"update_chore"},
		"routines": {"update_routine", "stop_routine"},
	}
	rules := map[string]string{
		"calendar": "\n- To change an event that's there (a time, all day to a time, a place), use edit_event: never add a second one. Only what they said changes.",
		"lists":    "\n- To change an item's words, person or day, edit_list_item (new words give it a new id: use the one it sends back); to take one off, remove_list_item.",
		"chores":   "\n- To change a chore (who, how often, when), update_chore.",
		"routines": "\n- Change one with update_routine.",
	}
	for i := range assistantSkills {
		if acts, ok := more[assistantSkills[i].Name]; ok {
			assistantSkills[i].Actions = append(assistantSkills[i].Actions, acts...)
			assistantSkills[i].Rules += rules[assistantSkills[i].Name]
		}
	}
}
