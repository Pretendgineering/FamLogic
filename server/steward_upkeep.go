package main

// Steward and Maintenance and the Progress Tracker: one action each, with an op, so they cost
// little of the prompt sent every time. Every op goes through the handler the console and the
// apps use, as the person talking, so Steward can do no more than they could; what changes is
// a vault note, journalled for Undo. A name that fits two things is asked about, not guessed.

import (
	"fmt"
	"net/url"
	"strings"
)

// pickByName: the one entry whose id or name is find (any case), or else whose name has every
// word of find in it. Several that fit: their names, to ask which.
func pickByName(list []any, find string) (map[string]any, []string) {
	find = strings.TrimSpace(strings.ToLower(find))
	if find == "" {
		return nil, nil
	}
	var fits []map[string]any
	for _, x := range list {
		m, _ := x.(map[string]any)
		if m == nil {
			continue
		}
		id, _ := m["id"].(string)
		name, _ := m["name"].(string)
		if name == "" {
			name, _ = m["title"].(string)
		}
		if strings.EqualFold(id, find) || strings.EqualFold(name, find) {
			return m, nil
		}
		ok := true
		for _, w := range strings.Fields(find) {
			ok = ok && strings.Contains(strings.ToLower(name), w)
		}
		if ok {
			fits = append(fits, m)
		}
	}
	if len(fits) == 1 {
		return fits[0], nil
	}
	var names []string
	for _, m := range fits {
		n, _ := m["name"].(string)
		if n == "" {
			n, _ = m["title"].(string)
		}
		names = append(names, n)
	}
	return nil, names
}

func listOf(v any, key string) []any {
	m, _ := v.(map[string]any)
	l, _ := m[key].([]any)
	return l
}

// copyArgs: the given fields of a, for a body (fields not given are left out, so they stay).
func copyArgs(a map[string]any, keys ...string) map[string]any {
	out := map[string]any{}
	for _, k := range keys {
		if v, ok := a[k]; ok {
			out[k] = v
		}
	}
	return out
}

func notFound(what, find string, names []string) map[string]any {
	if len(names) > 1 { // as the other edits do: ask, don't guess
		return map[string]any{"ask": fmt.Sprintf("more than one %s fits %q: ask which", what, find), "matches": names}
	}
	return map[string]any{"error": fmt.Sprintf("no %s called %q (list first)", what, find)}
}

// stewardUpkeep: Maintenance's other things (appliances, computers…) and vehicles.
func (s *Server) stewardUpkeep(me *Member, a map[string]any) any {
	op := argStr(a, "op")
	if op == "list" {
		hub := s.callAs(me, s.handleMaintenance, "GET", "/api/maintenance", nil, nil)
		if m, ok := hub.(map[string]any); ok && m["error"] == nil {
			if away := listOf(s.callAs(me, s.handleAssets, "GET", "/api/assets?putAway=1", nil, nil), "assets"); len(away) > 0 {
				m["putAway"] = away
			}
		}
		return hub
	}
	if op == "add" {
		return s.callAs(me, s.handleAddAsset, "POST", "/api/assets", nil, copyArgs(a, "name", "kind", "make", "model", "serial", "where", "bought", "warranty"))
	}
	find := argStr(a, "thing")
	// The thing: one of the other things, or a vehicle (put away ones for bringing back).
	things := listOf(s.callAs(me, s.handleAssets, "GET", "/api/assets", nil, nil), "assets")
	vehicles := []any{}
	if v, ok := s.callAs(me, s.handleVehicles, "GET", "/api/vehicles", nil, nil).(map[string]any); ok {
		vehicles, _ = v["vehicles"].([]any)
		if op == "restore" {
			vehicles, _ = v["putAway"].([]any)
		}
	}
	if op == "restore" {
		things = listOf(s.callAs(me, s.handleAssets, "GET", "/api/assets?putAway=1", nil, nil), "assets")
	}
	thing, names := pickByName(things, find)
	vehicle, vnames := pickByName(vehicles, find)
	if thing != nil && vehicle != nil {
		return notFound("thing", find, []string{thing["name"].(string) + " (a thing)", vehicle["name"].(string) + " (a vehicle)"})
	}
	if thing == nil && vehicle == nil {
		return notFound("thing or vehicle", find, append(names, vnames...))
	}
	if vehicle != nil {
		id := vehicle["id"].(string)
		path := map[string]string{"id": id}
		switch op {
		case "edit":
			return s.callAs(me, s.handleVehicle, "PUT", "/api/vehicles/"+url.PathEscape(id), path, copyArgs(a, "name", "kind", "make", "model", "year", "plate"))
		case "log":
			return s.callAs(me, s.handleAddService, "POST", "/api/vehicles/"+url.PathEscape(id)+"/service", path, copyArgs(a, "what", "date", "cost", "every", "odometer"))
		case "remove":
			return s.callAs(me, s.handleVehicle, "DELETE", "/api/vehicles/"+url.PathEscape(id), path, nil)
		case "restore":
			return s.callAs(me, s.handleRestoreVehicle, "POST", "/api/vehicles/"+url.PathEscape(id)+"/restore", path, nil)
		}
		return map[string]any{"error": "op is list, add, edit, log, remove or restore"}
	}
	id := thing["id"].(string)
	path := map[string]string{"id": id}
	switch op {
	case "edit":
		return s.callAs(me, s.handleAsset, "PUT", "/api/assets/"+url.PathEscape(id), path, copyArgs(a, "name", "kind", "make", "model", "serial", "where", "bought", "warranty"))
	case "log":
		return s.callAs(me, s.handleAssetService, "POST", "/api/assets/"+url.PathEscape(id)+"/service", path, copyArgs(a, "what", "date", "cost", "every"))
	case "remove":
		return s.callAs(me, s.handleAsset, "DELETE", "/api/assets/"+url.PathEscape(id), path, nil)
	case "restore":
		return s.callAs(me, s.handleRestoreAsset, "POST", "/api/assets/"+url.PathEscape(id)+"/restore", path, nil)
	}
	return map[string]any{"error": "op is list, add, edit, log, remove or restore"}
}

// stewardProgress: the Progress Tracker.
func (s *Server) stewardProgress(me *Member, a map[string]any) any {
	op := argStr(a, "op")
	switch op {
	case "list":
		out := s.callAs(me, s.handleTrackers, "GET", "/api/progress", nil, nil)
		if m, ok := out.(map[string]any); ok && m["error"] == nil {
			if away := listOf(s.callAs(me, s.handleTrackers, "GET", "/api/progress?putAway=1", nil, nil), "trackers"); len(away) > 0 {
				m["putAway"] = away
			}
		}
		return out
	case "add":
		return s.callAs(me, s.handleAddTracker, "POST", "/api/progress", nil, copyArgs(a, "title", "unit", "goal", "count", "mine"))
	}
	find := argStr(a, "tracker")
	from := "/api/progress"
	if op == "restore" {
		from += "?putAway=1"
	}
	t, names := pickByName(listOf(s.callAs(me, s.handleTrackers, "GET", from, nil, nil), "trackers"), find)
	if t == nil {
		return notFound("tracker", find, names)
	}
	id := t["id"].(string)
	path := map[string]string{"id": id}
	switch op {
	case "edit":
		return s.callAs(me, s.handleTracker, "PUT", "/api/progress/"+url.PathEscape(id), path, copyArgs(a, "title", "unit", "goal", "count"))
	case "log":
		return s.callAs(me, s.handleTrackerEntry, "POST", "/api/progress/"+url.PathEscape(id)+"/entries", path, copyArgs(a, "value", "date", "note"))
	case "remove":
		return s.callAs(me, s.handleTracker, "DELETE", "/api/progress/"+url.PathEscape(id), path, nil)
	case "restore":
		return s.callAs(me, s.handleRestoreTracker, "POST", "/api/progress/"+url.PathEscape(id)+"/restore", path, nil)
	case "unlog":
		// The entry on that day (with that value, when two share the day): never a guess.
		entries, _ := t["entries"].([]any)
		date := argStr(a, "date")
		var at []int
		for i, x := range entries {
			e, _ := x.(map[string]any)
			v, hasV := a["value"].(float64)
			if e["date"] == date && (!hasV || e["value"] == v) {
				at = append(at, i)
			}
		}
		if len(at) != 1 {
			return map[string]any{"error": fmt.Sprintf("%d entries fit that day; give the day (and value) of one", len(at))}
		}
		return s.callAs(me, s.handleDeleteTrackerEntry, "DELETE", fmt.Sprintf("/api/progress/%s/entries/%d", url.PathEscape(id), at[0]),
			map[string]string{"id": id, "i": fmt.Sprint(at[0])}, nil)
	}
	return map[string]any{"error": "op is list, add, edit, log, unlog, remove (put away) or restore"}
}

var stewardUpkeepTools = []assistantTool{
	{"upkeep", "Maintenance: things looked after (appliances, computers, servers, tools) and vehicles. op list: what's there and coming up; add, edit (fields not given stay), log (a job done; every makes it repeat), remove (put away), restore.", obj(map[string]any{
		"op":    str("list, add, edit, log, remove or restore"),
		"thing": str("Its name or id (not for list or add)"),
		"name":  str("add or edit"), "kind": str("appliance, computer, server, tool, other; a vehicle: car, truck, van, rv, boat, trailer…"),
		"make": str(""), "model": str(""), "serial": str(""), "where": str(""), "year": str("vehicle"), "plate": str("vehicle"),
		"bought": str("YYYY-MM-DD"), "warranty": str("YYYY-MM-DD it runs to"),
		"what": str("log: what was done"), "date": str("log: YYYY-MM-DD if not today"), "cost": map[string]any{"type": "number"},
		"every": str("log: how often it comes round, e.g. 6 months; empty if not"), "odometer": map[string]any{"type": "number"},
	}, "op"), (*Server).stewardUpkeep},
	{"progress", "Progress Tracker: numbers over time toward a goal. op list, add (title, unit, goal, count, mine), edit (fields not given stay), log (value, date, note), unlog (date, value), remove (put away), restore.", obj(map[string]any{
		"op":      str("list, add, edit, log or unlog"),
		"tracker": str("Its title or id (not for list or add)"),
		"title":   str(""), "unit": str("$, minutes, kg…"), "goal": map[string]any{"type": "number"},
		"count": str("total (entries add up) or latest (the last is where it stands)"), "mine": map[string]any{"type": "boolean", "description": "add: just the asker's own"},
		"value": map[string]any{"type": "number"}, "date": str("YYYY-MM-DD if not today"), "note": str(""),
	}, "op"), (*Server).stewardProgress},
}

func init() {
	assistantTools = append(assistantTools, stewardUpkeepTools...)
	for i := range assistantSkills {
		switch assistantSkills[i].Name {
		case "home":
			assistantSkills[i].Actions = append(assistantSkills[i].Actions, "upkeep")
			assistantSkills[i].Rules += "\n- Other things looked after (appliances, computers) and changes to vehicles: upkeep. Removing puts a thing away; restore brings it back. Two that fit a name: ask which."
			assistantSkills[i].Words = append(assistantSkills[i].Words, "maintenance", "appliance", "dishwasher", "laptop", "computer", "server", "warranty", "serviced")
		case "family":
			assistantSkills[i].Actions = append(assistantSkills[i].Actions, "progress")
			assistantSkills[i].Rules += "\n- Numbers tracked toward a goal (savings, reading minutes, practice): progress. Two trackers that fit a name: ask which."
			assistantSkills[i].Words = append(assistantSkills[i].Words, "progress", "tracker", "goal", "saved", "minutes read", "practice")
		}
	}
}
