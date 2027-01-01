package main

import (
	"net/http"
	"slices"
	"strings"
)

// The module registry: every module once, with the part of the server that is its own. A route
// belongs to a module here or to the core list below, never to neither (TestEveryRouteHasAnOwner),
// and one gate (moduleOff) refuses a module's routes while it's off, whoever asks: the app, the
// console, an agent's key, Steward or a display. A module's own code doesn't have to remember to.
// Its alerts and Steward's actions go the same way.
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
	// Events are the alerts and timeline items it makes; they aren't delivered or shown while it's off.
	Events []string
	// Tools are the actions it gives Steward and outside agents. An action two modules share is
	// there while either is on.
	Tools []string
	// Data is its section of the data file, if it keeps anything there (see data, in store.go).
	Data any
}

// Modules, in the order the console shows them. Keep ids stable: they're stored.
var allModules = []Module{
	{ModuleInfo: ModuleInfo{"thereabouts", "Map", "Family map, SOS, check-ins, fences and trips.", true, true, "", ""},
		Routes: []string{"/api/members/{id}/trail", "/api/members/{id}/trips", "/api/geocode", "/api/places", "/api/reminders", "/api/checkin", "/api/checkplans", "/api/admin/members/{id}/trail", "/api/admin/members/{id}/trips", "/api/admin/geocode", "/api/admin/places"},
		Events: []string{EventArrived, EventLeft, EventCheckIn, EventTrip, EventDriveStart, EventBatteryLow, EventSilent, EventReminder, EventCheckRemind, EventCheckinMissed, EventPlacePrompt, EventRideHere},
		Tools:  []string{"list_reminders", "add_reminder"},
		Data:   mapData{},
	},
	{ModuleInfo: ModuleInfo{"chat", "Chat", "Family, group and one-to-one chat.", true, true, "", ""},
		Routes: []string{"/api/chat", "/api/chat-media", "/api/admin/chat"},
		Events: []string{EventChat, EventChatUpdate},
		Tools:  []string{"send_message", "read_chat"},
	},
	{ModuleInfo: ModuleInfo{"calendar", "Calendar", "The family's shared calendar, with outside calendars too.", true, true, "", ""},
		Routes: []string{"/api/events", "/api/calendar", "/api/me/calendars"},
		Tools:  []string{"list_events", "add_event", "edit_event", "delete_event"},
		Data:   calendarData{},
	},
	{ModuleInfo: ModuleInfo{"tasks", "Tasks", "Everything to do in one place: to-dos and checklists, chores with points, and routines that come round at their times.", true, true, "", ""}},
	{ModuleInfo: ModuleInfo{"todos", "Checklists", "One-off jobs, errands and projects, and shared lists.", true, true, "tasks", ""},
		Routes: []string{"/api/lists", "/api/me/list-order", "/api/tasks/changes"},
		Tools:  []string{"list_lists", "add_to_list", "make_list", "tick_list_item", "edit_list_item", "remove_list_item"},
	},
	{ModuleInfo: ModuleInfo{"chores", "Chores", "Chores, with optional stars.", true, true, "tasks", ""},
		Routes: []string{"/api/chores", "/api/rewards", "/api/habits", "/api/barters", "/api/members/{id}/stars", "/api/tasks/changes"},
		Events: []string{EventChore, EventChoreDone, EventReward, EventRewarded, EventPointsTaken, EventBarter, EventStars},
		Tools:  []string{"list_chores", "add_chore", "complete_chore", "update_chore", "list_rewards"},
		Data:   choresData{},
	},
	{ModuleInfo: ModuleInfo{"routines", "Routines", "Checklists that change with the day.", true, true, "tasks", ""},
		Routes: []string{"/api/routines", "/api/tasks/changes"},
		Events: []string{EventRoutineStart, EventRoutineEnd},
		Tools:  []string{"list_routines", "add_routine", "start_routine", "stop_routine", "update_routine"},
		Data:   routinesData{},
	},
	{ModuleInfo: ModuleInfo{"meals", "Meals", "Meal plans and recipes.", true, false, "", ""},
		Routes: []string{"/api/meals", "/api/recipes", "/api/pantry"},
		Tools:  []string{"list_meals", "plan_meal", "add_recipe", "shop_recipe", "list_pantry", "add_pantry"},
		Data:   mealsData{},
	},
	{ModuleInfo: ModuleInfo{"display", "Family Display", "The family's day on the TV or a wall tablet: what's on, routines, meals, quiet time and messages from a phone.", true, false, "", ""},
		Tools: []string{"tv_quiet", "tv_message"},
		Data:  displayData{},
	},
	{ModuleInfo: ModuleInfo{"agents", "Steward", "Your family's built-in AI helper: tell it what to add, change or remove.", true, false, "", ""},
		Routes: []string{"/api/steward"},
		Data:   stewardData{},
	},
	// 0.93: keys for an agent of your own (Hermes, OpenClaw, Claude Desktop…) over MCP and the
	// HTTP API, on their own switch, so they work with Steward off.
	{ModuleInfo: ModuleInfo{"api", "AI & API access", "Keys for your own AI agent (Hermes, OpenClaw, Claude Desktop, any MCP client) or scripts, with or without Steward.", true, false, "", ""},
		Routes: []string{"/api/me/keys", "/mcp"},
		Data:   keysData{},
	},
	// Coming soon: they can be switched on now (a placeholder, and Assistant can keep
	// their notes in the vault already) and fill in as each is built.
	{ModuleInfo: ModuleInfo{"outings", "Health", "Walks, runs and rides, steps, meals and macros, and health data from phones and watches.", false, false, "", ""}},
	{ModuleInfo: ModuleInfo{"garage", "Vehicles", "Each vehicle, RV, boat or trailer: its services, costs and reminders.", true, false, "", "maintenance"},
		Routes: []string{"/api/vehicles"},
		Tools:  []string{"list_vehicles", "log_fuel", "log_service"},
		Data:   vehiclesData{},
	},
	{ModuleInfo: ModuleInfo{"ledger", "Budget", "Bills, spending, groceries and paying off debt.", false, false, "", ""},
		Routes: []string{"/api/budget"},
		Tools:  []string{"bills"},
	},
	{ModuleInfo: ModuleInfo{"profiles", "Profiles", "Everyone's allergies, medicines, sleep, likes and emergency contacts, the pets, and the family's address book; a page for sitters.", true, false, "", ""},
		Routes: []string{"/api/profiles"},
		Tools:  []string{"list_profiles", "set_profile"},
	},
	{ModuleInfo: ModuleInfo{"meetings", "Family Meetings", "Family meetings: a short agenda to click through together on the TV, handing out jobs (or asking for volunteers) and keeping notes.", true, false, "", "tools"},
		Routes: []string{"/api/meetings"},
		Tools:  []string{"list_meetings", "create_meeting", "update_meeting", "end_meeting"},
	},
	{ModuleInfo: ModuleInfo{"homestead", "Home Care", "What your home has, and the upkeep it needs: trash day, filters, alarms, gutters, as chores and on the calendar.", true, false, "", "maintenance"},
		Routes: []string{"/api/home"},
		Tools:  []string{"get_home", "set_home"},
	},
	// 0.91: Maintenance gathers Home care, Vehicles and everything else the family looks after
	// (appliances, computers, servers, their own kinds). It's on whenever either of those is.
	{ModuleInfo: ModuleInfo{"maintenance", "Maintenance", "Everything the family looks after in one place: homes, vehicles, appliances, computers and more, with what's coming up, costs and history.", true, false, "", ""},
		Routes: []string{"/api/maintenance", "/api/assets"},
		Tools:  []string{"upkeep"},
	},
	// Tools: small things opened on their own.
	{ModuleInfo: ModuleInfo{"fuel", "Fuel & Mileage", "Log fill-ups and see mileage, economy and fuel spending for each vehicle.", true, false, "", "tools"},
		Routes: []string{"/api/vehicles"},
		Tools:  []string{"list_vehicles", "log_fuel", "log_service"},
	},
	{ModuleInfo: ModuleInfo{"progress", "Progress Tracker", "Track numbers over time toward a goal: savings, reading minutes, weight, practice.", true, false, "", "tools"},
		Routes: []string{"/api/progress"},
		Tools:  []string{"progress"},
	},
	// 0.99.7: alerts from the US National Weather Service for places each person chooses.
	{ModuleInfo: ModuleInfo{"weatheralerts", "Weather Alerts", "Official weather warnings for where you are, your places and family who share their location with you (United States).", true, false, "", "tools"},
		Routes: []string{"/api/weather/alerts"},
		Tools:  []string{"weather"},
	},
	// 0.99.14: how long each kids' tablet's apps were used, and questions for more time (parents).
	{ModuleInfo: ModuleInfo{"screentime", "Screen Time", "Each kids' tablet's minutes per app, the last 30 days, and answering \"Ask for more time\".", true, false, "", "tools"},
		Routes: []string{"/api/launcher/usage", "/api/launcher/ask", "/api/launcher/{id}/asks", "/api/launcher/screen-report"},
	},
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
	"/api/location", "/api/events/wait", "/api/alerts", "/api/undo", "/api/sos", "/api/requests", "/api/index",
	"/api/feed", "/api/wrapup", "/api/morning", "/api/board", "/api/fridge", "/api/weather", "/api/voice", "/api/v1", "/api/console",
	"/api/calendar/week-start", // the family's first day of the week, used beyond the calendar
	// The Launcher's own set-up: a paired tablet or TV works whether or not Family Display is on,
	// and a kids' tablet keeps its limits and bedtime with the Screen Time tool off.
	"/api/launcher", "/api/display",
	// The console's settings. (Steward's are here so it can be set up before it's switched on.)
	"/api/admin/login", "/api/admin/logout", "/api/admin/session", "/api/admin/owner", "/api/admin/members", "/api/admin/dependents",
	"/api/admin/presets", "/api/admin/circles", "/api/admin/invites", "/api/admin/modules", "/api/admin/backup", "/api/admin/restore", "/api/admin/reports",
	"/api/admin/logs.md", "/api/admin/family", "/api/admin/pin", "/api/admin/vault", "/api/admin/keys", "/api/admin/steward", "/api/admin/chatgpt",
}

// coreEvents reach people whatever is on.
var coreEvents = []string{EventSOS, EventSOSEnd, EventSOSRemote, EventSOSSeen, EventRequest, EventUnlock, EventBoard, EventAskParent, EventWrapUp, EventMorning}

// coreTools are the actions Steward always has.
var coreTools = []string{"ask_a_parent", "list_people", "read_feed", "bulletin_board", "famlogic_help", "web_search",
	"read_vault_guide", "list_notes", "read_note", "write_note", "edit_note"} // notes are the family's own files, whatever is on

// eventModules and toolModules: the modules each event and action belongs to.
var eventModules, toolModules = map[string][]string{}, map[string][]string{}

func init() {
	for _, m := range allModules {
		for _, e := range m.Events {
			eventModules[e] = append(eventModules[e], m.ID)
		}
		for _, t := range m.Tools {
			toolModules[t] = append(toolModules[t], m.ID)
		}
	}
}

// anyOn: one of a thing's modules is on, or it has none (it's core).
func anyOn(on map[string]bool, modules []string) bool {
	return len(modules) == 0 || slices.ContainsFunc(modules, func(id string) bool { return on[id] })
}

// writeModuleOff is the answer for a module that's switched off.
func writeModuleOff(w http.ResponseWriter, id string) {
	m, _ := moduleCatalogByID(id)
	writeJSON(w, http.StatusForbidden, map[string]string{
		"error": m.Name + " is switched off for your family", "reason": "module_off", "module": id})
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
	writeModuleOff(w, owners[0].ID)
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
