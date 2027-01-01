package main

import "slices"

// The policy core: what each kind of person may do in each module, in one table, and one
// function (Decide) that answers "may they?" and says which rule gave the answer.
//
// A module asks with me.may("chores/complete") (policy_people.go). The modules move over one at a
// time; those that haven't still ask level(), can() and role() (kids.go, roles.go), and
// policy_test.go keeps this table equal to what those answer. movedAreas (policy_people_test.go)
// lists the ones that have moved.
// See docs/handoff/01-accounts-and-roles.md.
//
// How it works:
//   - A permission is an area and an action, written "chores/create_own". An area is a module
//     (the ids in modules.go), or the feed or the board, which have no module switch.
//   - Everyone has a preset (adult, teenager, …): a starting set of permissions.
//   - An override changes one permission for one person: allow or deny. Without one they follow
//     their preset, so a later change to the preset reaches them.
//   - Being an admin isn't part of any preset, and no override can give it.
//
// It answers for a kind of action, not for one item. Whose list it is, who shares a group with
// whom, and how far Admin Mode reaches (adminReaches) stay with each module, as does whether the
// family has the module switched on.

// The presets every family starts with. Keep ids stable: they're stored.
const (
	PresetAdult        = "adult"
	PresetTeenager     = "teenager"
	PresetOlderChild   = "older_child"
	PresetYoungerChild = "younger_child"
	PresetGrandparent  = "grandparent"
	PresetFriend       = "friend"
)

var policyPresets = []string{PresetAdult, PresetTeenager, PresetOlderChild, PresetYoungerChild, PresetGrandparent, PresetFriend}

// PresetScreen is a family display's: a device, not a person, so nobody is offered it and it isn't
// stored. It looks at the family's things and ticks them off for whoever did them.
const PresetScreen = "screen"

// screenPermissions are a display's, in the modules that have moved to Decide. Which parts a screen
// shows at all is set per screen (display_access.go).
var screenPermissions = []string{
	"display/view", "display/use", "agents/use", // it can ask Steward, with its own permissions
	"board/view", "feed/view",
	// Chat is off on a screen until it's given a level. What's said there isn't anyone's own.
	"chat/supervised",
	"thereabouts/view", "thereabouts/edit_places",
	"thereabouts/sos", // no screen sends one today, but the server never stands in the way of one
	"calendar/view",
	"meals/view", "meals/shop",
	"homestead/view",
	"ledger/view",                                    // a module screens don't show: there's nothing of its own to see
	"meetings/view", "meetings/vote", "meetings/run", // the family is gathered round it
	"progress/view", "progress/delete_own",
	"profiles/view", "profiles/edit_own", // its own note, which nobody sees
	"chores/view", "chores/view_all", "chores/complete", "chores/complete_others", "chores/request_reward", "chores/trade",
	"todos/view", "todos/view_others", "todos/complete", "todos/complete_others",
	"routines/view", "routines/view_all", "routines/complete", "routines/complete_others",
}

// presetHas: whether a preset starts with this permission.
func presetHas(preset, area string, act *policyAction) bool {
	if preset == PresetScreen {
		return slices.Contains(screenPermissions, area+"/"+act.ID)
	}
	return slices.Contains(act.Presets, preset)
}

// What an override says. No override (or "") follows the preset.
const (
	OverrideAllow = "allow"
	OverrideDeny  = "deny"
)

// Which rule gave a decision.
const (
	SourceAdmin      = "admin"       // they're using admin authority
	SourceOverride   = "override"    // set for this person
	SourcePreset     = "preset"      // their preset has it
	SourceNotGranted = "not_granted" // nothing gives it to them (or there's no such permission)
)

// Decision is the answer to "may they?", and why.
type Decision struct {
	Allowed bool   `json:"allowed"`
	Source  string `json:"source"`
}

// PolicySubject is what Decide needs to know about someone.
type PolicySubject struct {
	// Preset is one of policyPresets. Someone without one (a family member who doesn't use the
	// app) is granted nothing here. A family display's is PresetScreen.
	Preset string
	// Overrides: "area/action" → allow or deny.
	Overrides map[string]string
	// Admin: they're using admin authority now (Admin Mode, or the main admin's console; see
	// actingAdmin), not just that they could. With Admin Mode off an admin is like any adult.
	Admin bool
}

// policyAction is one thing someone may do in an area, and the presets that start with it.
type policyAction struct {
	ID      string
	Means   string
	Presets []string
	// AdminOnly: only admin authority gives it. An override can't.
	AdminOnly bool
	// Personal: it describes the person, so admin authority doesn't switch it on (whether their
	// own chats are supervised, say).
	Personal bool
	// Apart: works without the area's "view". An SOS doesn't depend on seeing the map.
	Apart bool
	// Always: an override can't take it from a preset that has it. A child's SOS always gets
	// through; their SOS switch only hides the button.
	Always bool
	// Only: an override can give it only to these presets (nil: to any), and is ignored for others.
	Only []string
}

type policyArea struct {
	ID      string // a module's id where there is one
	Name    string
	Actions []policyAction
}

// Who has a permission from the start. Friend is in only the lists that name it.
var (
	presetsParents    = []string{PresetAdult}
	presetsGrownUps   = []string{PresetAdult, PresetGrandparent}
	presetsTeensUp    = []string{PresetAdult, PresetGrandparent, PresetTeenager}
	presetsNotYounger = []string{PresetAdult, PresetGrandparent, PresetTeenager, PresetOlderChild}
	presetsFamily     = []string{PresetAdult, PresetGrandparent, PresetTeenager, PresetOlderChild, PresetYoungerChild}
	presetsAll        = policyPresets
	presetsChildren   = []string{PresetTeenager, PresetOlderChild, PresetYoungerChild}
	presetsYounger    = []string{PresetYoungerChild}
)

// actionView opens an area: without it nothing else in the area is allowed (unless Apart).
const actionView = "view"

// policyAreas is the catalog. Keep area and action ids stable: overrides are stored by them.
var policyAreas = []policyArea{
	{"thereabouts", "Map", []policyAction{
		{ID: "view", Means: "See the map and the people who share with them", Presets: presetsAll},
		{ID: "edit_places", Means: "Add, change and remove fences", Presets: presetsFamily},
		{ID: "view_trips", Means: "See other people's trips", Presets: presetsNotYounger},
		{ID: "sos", Means: "Send an SOS", Presets: presetsFamily, Apart: true, Always: true},
		{ID: "check_in", Means: "Check in (\"I'm here\")", Presets: presetsFamily, Apart: true},
		{ID: "request", Means: "Ask for a pick-up or a call", Presets: presetsFamily, Apart: true},
		{ID: "nudge", Means: "Send nudges", Presets: presetsFamily, Apart: true},
		{ID: "nudge_grown_ups", Means: "Send the nudges that are between grown-ups", Presets: presetsGrownUps, Apart: true},
		// A friend too: it's only their own, and it's the app's "Share my location" switch.
		{ID: "pause", Means: "Pause sharing their own location", Presets: append([]string{PresetFriend}, presetsGrownUps...), Apart: true},
		{ID: "view_check_plans", Means: "See everyone's planned check-ins, not only their own", Presets: presetsGrownUps, Apart: true},
		{ID: "manage_check_plans", Means: "Set planned check-ins for someone", Presets: presetsParents, Apart: true},
	}},
	{"chat", "Chat", []policyAction{
		{ID: "view", Means: "Read the chats they're in", Presets: presetsAll},
		{ID: "send", Means: "Send messages", Presets: presetsFamily},
		{ID: "send_photo", Means: "Send photos", Presets: presetsFamily},
		{ID: "start", Means: "Start new chats and groups", Presets: presetsFamily},
		{ID: "start_everyone", Means: "Have everyone they share a group with in their chats already", Presets: append([]string{PresetYoungerChild}, presetsGrownUps...)},
		{ID: "delete_own", Means: "Delete their own messages", Presets: presetsGrownUps},
		{ID: "mute", Means: "Mute chats", Presets: presetsGrownUps},
		{ID: "show_times", Means: "See times and dates in chats", Presets: presetsNotYounger},
		{ID: "voice", Means: "Talk instead of typing, and hear messages read aloud", Presets: presetsFamily, Apart: true},
		{ID: "moderate", Means: "Approve, pause, block or delete chats with a child in them, and look after the family chat", Presets: presetsParents, Only: presetsGrownUps},
		// Parents alone: a supervised child is told that it's their parents who can read.
		{ID: "supervise", Means: "Read the chats of children who are supervised", Presets: presetsParents, Only: presetsParents},
		// The owner's decision of 30 December 2026: on for younger children; for older children and
		// teenagers off until it's set for that child, who is always told.
		{ID: "supervised", Means: "Their own chats can be read by a parent", Presets: presetsYounger, Personal: true, Apart: true, Only: presetsChildren},
	}},
	{"calendar", "Calendar", []policyAction{
		{ID: "view", Means: "See the calendar", Presets: presetsAll},
		{ID: "view_3day", Means: "Use the 3 day view", Presets: presetsNotYounger},
		{ID: "view_month", Means: "Use the month view", Presets: presetsNotYounger},
		{ID: "create", Means: "Add events", Presets: presetsTeensUp},
		{ID: "edit_shared", Means: "Change events they can see", Presets: presetsTeensUp},
		{ID: "delete_own", Means: "Delete events they added", Presets: presetsTeensUp},
		{ID: "delete_shared", Means: "Delete events someone else added", AdminOnly: true},
		{ID: "manage_feeds", Means: "Add and remove outside calendars", Presets: presetsParents},
		{ID: "manage", Means: "Say which day the week starts on", Presets: presetsGrownUps},
	}},
	{"todos", "To-dos and checklists", []policyAction{
		{ID: "view", Means: "See the family's lists and their own", Presets: presetsFamily},
		{ID: "view_others", Means: "See lists given to other people (never someone's own list)", Presets: presetsGrownUps},
		{ID: "complete", Means: "Tick things off", Presets: presetsFamily},
		{ID: "complete_others", Means: "Tick something off for someone else", Presets: presetsGrownUps},
		{ID: "create_own", Means: "Make a to-do list of their own", Presets: presetsNotYounger},
		{ID: "create_shared", Means: "Make lists for the family or other people", Presets: presetsNotYounger},
		{ID: "edit_items", Means: "Add and change things on lists they can see", Presets: presetsNotYounger},
		{ID: "edit_shared", Means: "Change a list itself: its name, kind and who it's for", Presets: presetsNotYounger},
		{ID: "share", Means: "Share their own list with someone", Presets: presetsNotYounger},
		{ID: "edit_given", Means: "Change someone's own list when it's shared with them to change", Presets: presetsNotYounger},
		{ID: "set_points", Means: "Put points on things", Presets: presetsParents},
		{ID: "delete_own", Means: "Delete what they added", Presets: presetsNotYounger},
		{ID: "delete_shared", Means: "Delete what someone else added", AdminOnly: true},
	}},
	{"chores", "Chores", []policyAction{
		{ID: "view", Means: "See chores given to them", Presets: presetsFamily},
		{ID: "view_all", Means: "See chores not given to them by name", Presets: presetsNotYounger},
		{ID: "complete", Means: "Tick off their chores", Presets: presetsFamily},
		{ID: "complete_others", Means: "Tick off a chore for someone else", Presets: presetsGrownUps},
		{ID: "create_own", Means: "Add chores for themselves", Presets: presetsNotYounger},
		{ID: "create_shared", Means: "Add chores for anyone, with points", Presets: presetsNotYounger},
		{ID: "edit_shared", Means: "Change and retire any chore", Presets: presetsNotYounger},
		{ID: "trade", Means: "Trade chores with a brother or sister", Presets: presetsChildren, Personal: true, Only: presetsChildren},
		{ID: "undo_trade", Means: "Undo a trade", Presets: presetsParents},
		{ID: "request_reward", Means: "Ask for a reward", Presets: presetsFamily},
		{ID: "approve_reward", Means: "Answer when someone asks for a reward", Presets: presetsGrownUps},
		{ID: "manage_rewards", Means: "Add, change and remove rewards", Presets: presetsNotYounger},
		{ID: "adjust_points", Means: "Give, spend and take off points by hand", Presets: presetsParents},
	}},
	{"routines", "Routines", []policyAction{
		{ID: "view", Means: "See routines given to them", Presets: presetsFamily},
		{ID: "view_all", Means: "See routines not given to them by name", Presets: presetsNotYounger},
		{ID: "complete", Means: "Tick off their routines", Presets: presetsFamily},
		{ID: "complete_others", Means: "Tick off a routine for someone else", Presets: presetsGrownUps},
		{ID: "edit_shared", Means: "Make and change routines", Presets: presetsGrownUps},
		{ID: "remove", Means: "Remove routines", Presets: presetsGrownUps},
	}},
	{"meals", "Meals", []policyAction{
		{ID: "view", Means: "See the meal plan, recipes and pantry", Presets: presetsFamily},
		{ID: "edit_plan", Means: "Change the meal plan", Presets: presetsNotYounger},
		{ID: "edit_pantry", Means: "Change the pantry", Presets: presetsNotYounger},
		{ID: "shop", Means: "Put a recipe's ingredients on Shopping", Presets: presetsFamily},
		{ID: "create", Means: "Add recipes", Presets: presetsNotYounger},
		{ID: "edit_own", Means: "Change and remove recipes they added", Presets: presetsNotYounger},
		{ID: "edit_shared", Means: "Change and remove anyone's recipes, unless locked", Presets: presetsNotYounger},
		{ID: "edit_locked", Means: "Change and unlock a locked recipe", Presets: presetsParents},
		{ID: "manage", Means: "Choose which meals the week shows", Presets: presetsGrownUps},
	}},
	{"display", "Family Display", []policyAction{
		{ID: "view", Means: "See what the family's screens show", Presets: presetsFamily},
		{ID: "use", Means: "End quiet time, take a message down and set an app's picture, as the screen itself can", Presets: presetsGrownUps},
		{ID: "control", Means: "Send messages, start quiet time and choose what's on a screen", Presets: presetsGrownUps},
		{ID: "manage", Means: "Say what a screen is, choose its apps and reset it", Presets: presetsParents},
	}},
	// Steward also needs the family's "everyone may use it" setting for a child.
	{"agents", "Steward", []policyAction{
		{ID: "use", Means: "Ask Steward, which can do only what they could", Presets: presetsNotYounger},
	}},
	{"api", "AI & API access", []policyAction{
		{ID: "use", Means: "Make and stop keys for an agent of their own", Presets: presetsGrownUps},
	}},
	{"garage", "Vehicles", []policyAction{
		{ID: "view", Means: "See the vehicles", Presets: presetsFamily},
		{ID: "edit_shared", Means: "Add and change vehicles and their services", Presets: presetsNotYounger},
		{ID: "manage", Means: "Choose miles or kilometres for the family", Presets: presetsParents},
	}},
	{"fuel", "Fuel & Mileage", []policyAction{
		{ID: "view", Means: "See fill-ups and mileage", Presets: presetsFamily},
		{ID: "edit_shared", Means: "Log and remove fill-ups", Presets: presetsNotYounger},
	}},
	{"ledger", "Budget", []policyAction{
		{ID: "view", Means: "See a budget of their own", Presets: presetsNotYounger},
		{ID: "edit_own", Means: "Change their own budget", Presets: presetsTeensUp},
		{ID: "view_shared", Means: "See the family's bills", Presets: presetsGrownUps},
		{ID: "edit_shared", Means: "Change the family's bills", Presets: presetsGrownUps},
	}},
	{"profiles", "Profiles", []policyAction{
		{ID: "view", Means: "See everyone's profile, the pets and the address book", Presets: presetsFamily},
		{ID: "edit_own", Means: "Change their own profile", Presets: presetsNotYounger},
		{ID: "edit_children", Means: "Change the profiles of children and people who don't use the app", Presets: presetsParents},
		{ID: "edit_shared", Means: "Change the pets and the address book", Presets: presetsNotYounger},
	}},
	{"meetings", "Family Meetings", []policyAction{
		{ID: "view", Means: "See the meetings", Presets: presetsFamily},
		{ID: "vote", Means: "Vote for themselves", Presets: presetsFamily},
		{ID: "run", Means: "Run a meeting: hand out jobs and points, take notes, vote for someone", Presets: presetsParents},
		{ID: "edit_shared", Means: "Write, change and remove meetings", Presets: presetsParents},
	}},
	{"homestead", "Home Care", []policyAction{
		{ID: "view", Means: "See the home and its upkeep", Presets: presetsFamily},
		{ID: "edit_shared", Means: "Set up the home and its upkeep", Presets: presetsParents},
	}},
	{"maintenance", "Maintenance", []policyAction{
		{ID: "view", Means: "See what the family looks after", Presets: presetsFamily},
		{ID: "edit_shared", Means: "Add and change things, and log work on them", Presets: presetsParents},
	}},
	{"progress", "Progress Tracker", []policyAction{
		{ID: "view", Means: "See the family's trackers and their own", Presets: presetsFamily},
		{ID: "create_own", Means: "Start and fill in trackers of their own", Presets: presetsNotYounger},
		{ID: "edit_shared", Means: "Start and add to the family's trackers", Presets: presetsNotYounger},
		{ID: "delete_own", Means: "Remove trackers they started", Presets: presetsFamily},
		{ID: "delete_shared", Means: "Remove trackers someone else started", AdminOnly: true},
	}},
	{"weatheralerts", "Weather Alerts", []policyAction{
		{ID: "view", Means: "Get and set up their own weather alerts", Presets: presetsNotYounger},
	}},
	{"screentime", "Screen Time", []policyAction{
		{ID: "view", Means: "See the kids' tablets' minutes", Presets: presetsParents},
		{ID: "manage", Means: "Set limits and answer \"Ask for more time\"", Presets: presetsParents},
	}},
	// Not modules: always there.
	{"feed", "Family feed", []policyAction{
		{ID: "view", Means: "See the family feed", Presets: presetsNotYounger},
	}},
	{"board", "Bulletin board", []policyAction{
		{ID: "view", Means: "Read the board", Presets: presetsFamily},
		{ID: "create", Means: "Post on the board", Presets: presetsGrownUps},
		{ID: "delete_own", Means: "Take down their own posts", Presets: presetsFamily},
		{ID: "delete_shared", Means: "Take down someone else's post", AdminOnly: true},
	}},
}

// policyActionFor finds a permission in the catalog; opens is its area's "view", if it needs it.
func policyActionFor(area, action string) (act, opens *policyAction) {
	for i := range policyAreas {
		if policyAreas[i].ID != area {
			continue
		}
		for j := range policyAreas[i].Actions {
			a := &policyAreas[i].Actions[j]
			if a.ID == action {
				act = a
			}
			if a.ID == actionView {
				opens = a
			}
		}
	}
	if act == nil || act.Apart || act == opens {
		opens = nil
	}
	return act, opens
}

// Decide says whether someone may do an action in an area, and which rule says so. In order:
//  1. A permission that isn't in the catalog, or someone without a preset: no.
//  2. Admin authority in use: yes (except for what only describes the person).
//  3. What only an admin may do: no, whatever their override says.
//  4. They can't open the area: no, for the reason they can't.
//  5. An override for them: what it says (it can't deny what their preset always has, or give
//     what's only for other presets).
//  6. Their preset.
func Decide(who PolicySubject, area, action string) Decision {
	act, opens := policyActionFor(area, action)
	if act == nil || !(who.Preset == PresetScreen || slices.Contains(policyPresets, who.Preset)) {
		return Decision{false, SourceNotGranted}
	}
	if who.Admin && !act.Personal {
		return Decision{true, SourceAdmin}
	}
	if act.AdminOnly {
		return Decision{false, SourceNotGranted}
	}
	if opens != nil {
		if d := who.decideOne(area, opens); !d.Allowed && !who.Admin {
			return d
		}
	}
	return who.decideOne(area, act)
}

// decideOne: an override if there is one, else the preset.
func (who PolicySubject) decideOne(area string, act *policyAction) Decision {
	inPreset := presetHas(who.Preset, area, act)
	if o := who.Overrides[area+"/"+act.ID]; o != "" && !(act.Always && inPreset) && !(o == OverrideAllow && act.Only != nil && who.Preset != PresetScreen && !slices.Contains(act.Only, who.Preset)) {
		return Decision{o == OverrideAllow, SourceOverride} // anything but "allow" denies
	}
	if inPreset {
		return Decision{true, SourcePreset}
	}
	return Decision{false, SourceNotGranted}
}

// EffectivePermission is one line of "what can they do?".
type EffectivePermission struct {
	Area   string `json:"area"`
	Action string `json:"action"`
	Means  string `json:"means"`
	Decision
}

// Effective is every permission in the catalog with the answer for someone, in catalog order.
func Effective(who PolicySubject) []EffectivePermission {
	var out []EffectivePermission
	for _, area := range policyAreas {
		for _, act := range area.Actions {
			out = append(out, EffectivePermission{area.ID, act.ID, act.Means, Decide(who, area.ID, act.ID)})
		}
	}
	return out
}
