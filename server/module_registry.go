package main

import (
	"net/http"
	"strings"
)

// The module registry: every module once, with the part of the server that is its own. A route
// belongs to a module here or to the core list below, never to neither (TestEveryRouteHasAnOwner),
// and one gate (moduleOff) refuses a module's routes while it's off, whoever asks: the app, the
// console, an agent's key, Steward or a display. A module's own code doesn't have to remember to.
//
// Off keeps the module's data; turning it on again shows it as it was.

// ModuleInfo describes one module. Available is false while it's still being built.
type ModuleInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"` // plain and clear: "Chat", "Calendar", "Meals"
	Description string `json:"description"`
	Available   bool   `json:"available"`
	// On by default for a new family (once available).
	Default bool `json:"default"`
	// PartOf: a part of another module, switched with it and not on its own ("tasks" for
	// To-Do, Chores and Routines). Kept as modules so stored settings, children's levels and
	// older apps (which ask for "module:todos") keep working.
	PartOf string `json:"partOf,omitempty"`
	// Group: where it's found. "maintenance": an area of Maintenance (with its own switch);
	// "tools": a tool, opened on its own from Tools (switched on and off there).
	Group string `json:"group,omitempty"`
}

// Module is a module and what belongs to it.
type Module struct {
	ModuleInfo
	// Routes are the path prefixes it owns ("{id}" matches any one segment). The longest prefix
	// wins. A path two modules share (vehicles) answers while either is on.
	Routes []string
}

// Modules, in the order the console shows them. Keep ids stable: they're stored.
var allModules = []Module{
	{ModuleInfo{"thereabouts", "Map", "Family map, SOS, check-ins, fences and trips.", true, true, "", ""},
		[]string{"/api/members/{id}/trail", "/api/members/{id}/trips", "/api/geocode", "/api/places", "/api/reminders", "/api/checkin", "/api/checkplans", "/api/admin/members/{id}/trail", "/api/admin/members/{id}/trips", "/api/admin/geocode", "/api/admin/places"}},
	{ModuleInfo{"chat", "Chat", "Family, group and one-to-one chat.", true, true, "", ""},
		[]string{"/api/chat", "/api/chat-media", "/api/admin/chat"}},
	{ModuleInfo{"calendar", "Calendar", "The family's shared calendar, with outside calendars too.", true, true, "", ""},
		[]string{"/api/events", "/api/calendar", "/api/me/calendars"}},
	{ModuleInfo{"tasks", "Tasks", "Everything to do in one place: to-dos and checklists, chores with points, and routines that come round at their times.", true, true, "", ""},
		nil},
	{ModuleInfo{"todos", "Checklists", "One-off jobs, errands and projects, and shared lists.", true, true, "tasks", ""},
		[]string{"/api/lists", "/api/me/list-order", "/api/tasks/changes"}},
	{ModuleInfo{"chores", "Chores", "Chores, with optional stars.", true, true, "tasks", ""},
		[]string{"/api/chores", "/api/rewards", "/api/habits", "/api/barters", "/api/members/{id}/stars", "/api/tasks/changes"}},
	{ModuleInfo{"routines", "Routines", "Checklists that change with the day.", true, true, "tasks", ""},
		[]string{"/api/routines", "/api/tasks/changes"}},
	{ModuleInfo{"meals", "Meals", "Meal plans and recipes.", true, false, "", ""},
		[]string{"/api/meals", "/api/recipes", "/api/pantry"}},
	{ModuleInfo{"display", "Family Display", "The family's day on the TV or a wall tablet: what's on, routines, meals, quiet time and messages from a phone.", true, false, "", ""},
		nil},
	{ModuleInfo{"agents", "Steward", "Your family's built-in AI helper: tell it what to add, change or remove.", true, false, "", ""},
		[]string{"/api/steward"}},
	// 0.93: keys for an agent of your own (Hermes, OpenClaw, Claude Desktop…) over MCP and the
	// HTTP API, on their own switch, so they work with Steward off.
	{ModuleInfo{"api", "AI & API access", "Keys for your own AI agent (Hermes, OpenClaw, Claude Desktop, any MCP client) or scripts, with or without Steward.", true, false, "", ""},
		[]string{"/api/me/keys", "/mcp"}},
	// Coming soon: they can be switched on now (a placeholder, and Assistant can keep
	// their notes in the vault already) and fill in as each is built.
	{ModuleInfo{"outings", "Health", "Walks, runs and rides, steps, meals and macros, and health data from phones and watches.", false, false, "", ""},
		nil},
	{ModuleInfo{"garage", "Vehicles", "Each vehicle, RV, boat or trailer: its services, costs and reminders.", true, false, "", "maintenance"},
		[]string{"/api/vehicles"}},
	{ModuleInfo{"ledger", "Budget", "Bills, spending, groceries and paying off debt.", false, false, "", ""},
		[]string{"/api/budget"}},
	{ModuleInfo{"profiles", "Profiles", "Everyone's allergies, medicines, sleep, likes and emergency contacts, the pets, and the family's address book; a page for sitters.", true, false, "", ""},
		[]string{"/api/profiles"}},
	{ModuleInfo{"meetings", "Family Meetings", "Family meetings: a short agenda to click through together on the TV, handing out jobs (or asking for volunteers) and keeping notes.", true, false, "", "tools"},
		[]string{"/api/meetings"}},
	{ModuleInfo{"homestead", "Home Care", "What your home has, and the upkeep it needs: trash day, filters, alarms, gutters, as chores and on the calendar.", true, false, "", "maintenance"},
		[]string{"/api/home"}},
	// 0.91: Maintenance gathers Home care, Vehicles and everything else the family looks after
	// (appliances, computers, servers, their own kinds). It's on whenever either of those is.
	{ModuleInfo{"maintenance", "Maintenance", "Everything the family looks after in one place: homes, vehicles, appliances, computers and more, with what's coming up, costs and history.", true, false, "", ""},
		[]string{"/api/maintenance", "/api/assets"}},
	// Tools: small things opened on their own.
	{ModuleInfo{"fuel", "Fuel & Mileage", "Log fill-ups and see mileage, economy and fuel spending for each vehicle.", true, false, "", "tools"},
		[]string{"/api/vehicles"}},
	{ModuleInfo{"progress", "Progress Tracker", "Track numbers over time toward a goal: savings, reading minutes, weight, practice.", true, false, "", "tools"},
		[]string{"/api/progress"}},
	// 0.99.7: alerts from the US National Weather Service for places each person chooses.
	{ModuleInfo{"weatheralerts", "Weather Alerts", "Official weather warnings for where you are, your places and family who share their location with you (United States).", true, false, "", "tools"},
		[]string{"/api/weather/alerts"}},
	// 0.99.14: how long each kids' tablet's apps were used, and questions for more time (parents).
	{ModuleInfo{"screentime", "Screen Time", "Each kids' tablet's minutes per app, the last 30 days, and answering \"Ask for more time\".", true, false, "", "tools"},
		[]string{"/api/launcher/usage", "/api/launcher/ask", "/api/launcher/{id}/asks", "/api/launcher/screen-report"}},
}

func moduleCatalogByID(id string) (ModuleInfo, bool) {
	for _, m := range allModules {
		if m.ID == id {
			return m.ModuleInfo, true
		}
	}
	return ModuleInfo{}, false
}

// coreRoutes always answer: who's in the family and signing in, what's on, SOS, and what several
// modules share. Two of them say less while Map is off (see map_off.go): /api/members leaves out
// where people are, and /api/location forgets what it's told.
var coreRoutes = []string{
	"/healthz", "/join", "/api/info", "/api/join", "/api/invites", "/api/signin",
	"/api/me", "/api/members", "/api/avatars", "/api/pin", "/api/family", "/api/modules", "/api/report",
	"/api/location", "/api/events/wait", "/api/sos", "/api/requests", "/api/index",
	"/api/feed", "/api/wrapup", "/api/board", "/api/fridge", "/api/weather", "/api/voice", "/api/v1", "/api/console",
	"/api/calendar/week-start", // the family's first day of the week, used beyond the calendar
	// The Launcher's own set-up: a paired tablet or TV works whether or not Family Display is on,
	// and a kids' tablet keeps its limits and bedtime with the Screen Time tool off.
	"/api/launcher", "/api/display",
	// The console's settings. (Steward's are here so it can be set up before it's switched on.)
	"/api/admin/login", "/api/admin/logout", "/api/admin/session", "/api/admin/owner", "/api/admin/members", "/api/admin/dependents",
	"/api/admin/circles", "/api/admin/invites", "/api/admin/modules", "/api/admin/backup", "/api/admin/restore", "/api/admin/reports",
	"/api/admin/logs.md", "/api/admin/family", "/api/admin/pin", "/api/admin/vault", "/api/admin/keys", "/api/admin/steward", "/api/admin/chatgpt",
}

// pathUnder reports whether path is at or under a prefix, and how many segments that prefix has.
func pathUnder(path, prefix string) (int, bool) {
	p, want := strings.Split(strings.Trim(path, "/"), "/"), strings.Split(strings.Trim(prefix, "/"), "/")
	if len(p) < len(want) {
		return 0, false
	}
	for i, seg := range want {
		if seg != p[i] && !strings.HasPrefix(seg, "{") {
			return 0, false
		}
	}
	return len(want), true
}

// routeOwners: the modules a path belongs to (none: it's core), and whether it's listed at all.
func routeOwners(path string) (owners []ModuleInfo, listed bool) {
	best := 0
	for _, c := range coreRoutes {
		if n, ok := pathUnder(path, c); ok && n > best {
			best = n
		}
	}
	for _, m := range allModules {
		for _, c := range m.Routes {
			n, ok := pathUnder(path, c)
			switch {
			case !ok || n < best || (n == best && len(owners) == 0):
			case n > best:
				best, owners = n, []ModuleInfo{m.ModuleInfo}
			default:
				owners = append(owners, m.ModuleInfo)
			}
		}
	}
	return owners, best > 0
}

// moduleOff answers a request for a module that's switched off, and reports that it did.
func (s *Server) moduleOff(w http.ResponseWriter, r *http.Request) bool {
	owners, _ := routeOwners(r.URL.Path)
	if len(owners) == 0 {
		return false
	}
	on := s.store.Modules().Enabled
	for _, m := range owners {
		if on[m.ID] {
			return false
		}
	}
	writeJSON(w, http.StatusForbidden, map[string]string{
		"error": owners[0].Name + " is switched off for your family", "reason": "module_off", "module": owners[0].ID})
	return true
}

// gated is a handler behind the module gate.
func (s *Server) gated(h deviceHandler) deviceHandler {
	return func(w http.ResponseWriter, r *http.Request, me *Member) {
		if !s.moduleOff(w, r) {
			h(w, r, me)
		}
	}
}

// router is the server's mux; it remembers every route, so a test can check each has an owner.
type router struct {
	*http.ServeMux
	patterns []string
}

func (rt *router) HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request)) {
	rt.patterns = append(rt.patterns, pattern)
	rt.ServeMux.HandleFunc(pattern, h)
}
