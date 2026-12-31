package main

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Parents' controls for children:
//   - the family's parent PIN, which unlocks settings on a child's device (and a
//     family display's), set by an admin;
//   - per child, which sections and features of the app they get, starting from
//     a preset (younger, older or teen) that parents can then fine-tune, and what's on
//     their home screen;
//   - chat moderation: a child's new group waits for a parent's OK, and parents
//     can pause, block or delete any chat with a child in it, and delete messages.

// KidSettings are a child's switches. Missing keys follow the preset.
type KidSettings struct {
	Preset string `json:"preset"` // "younger", "older" or "teen" (an older child's, by a parent's choice)
	// Each module's access level: off, view, add or full (see levels).
	Modules map[string]string `json:"modules,omitempty"`
	// Before 0.20: "map" and "chat" on or off (read as the Map and Chat modules).
	Sections map[string]bool `json:"sections,omitempty"`
	Features map[string]bool `json:"features,omitempty"`
}

// Access levels for a module, least to most.
const (
	LevelOff  = "off"  // hidden
	LevelView = "view" // can look, not change (e.g. recipes a child is learning)
	LevelAdd  = "add"  // can add their own things, not change or delete others'
	LevelFull = "full" // everything
)

var levels = []string{LevelOff, LevelView, LevelAdd, LevelFull}

func levelAtLeast(have, want string) bool {
	return slices.Index(levels, have) >= slices.Index(levels, want)
}

type kidModule struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Younger string `json:"younger"`
	Older   string `json:"older"`
	Teen    string `json:"teen"`
}

// Modules parents set a level for, per child. Keep ids stable: they're stored.
// Older children read and understand the calendar and money but don't make their own
// schedules or manage money yet; teens add to and change the calendar and keep a budget
// of their own (Budget: only their own, never the family's bills).
var kidModules = []kidModule{
	{"thereabouts", "Map", LevelFull, LevelFull, LevelFull},
	{"chat", "Chat", LevelFull, LevelFull, LevelFull},
	{"calendar", "Calendar", LevelView, LevelView, LevelFull},
	{"todos", "Tasks: to-dos and checklists", LevelView, LevelFull, LevelFull},
	{"chores", "Tasks: chores", LevelView, LevelFull, LevelFull},     // younger children see and tick off their own chores
	{"routines", "Tasks: routines", LevelView, LevelView, LevelView}, // children see the routines they are tagged for; parents make them
	{"meals", "Meals", LevelView, LevelFull, LevelFull},
	{"profiles", "Profiles", LevelView, LevelFull, LevelFull},   // children edit only their own (older ones)
	{"homestead", "Home Care", LevelView, LevelView, LevelView}, // parents set up the home
	{"meetings", "Meetings", LevelView, LevelView, LevelView},   // parents write the meetings
	{"maintenance", "Maintenance: other things the family looks after", LevelView, LevelView, LevelView},
	{"progress", "Progress Tracker", LevelView, LevelFull, LevelFull}, // their own trackers, and adding to the family's
	{"ledger", "Budget (their own)", LevelOff, LevelView, LevelFull},
	{"weatheralerts", "Weather Alerts", LevelOff, LevelFull, LevelFull}, // only for themselves and people sharing their location with them
}

// levelFor: a module's default level in a preset.
func (k kidModule) levelFor(preset string) string {
	switch preset {
	case "younger":
		return k.Younger
	case "teen":
		return k.Teen
	}
	return k.Older
}

type kidSwitch struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Module  string `json:"module,omitempty"` // shown under this module
	Younger bool   `json:"younger"`          // on in the "younger" preset
	Older   bool   `json:"older"`
}

// Single features parents switch per child. Keep ids stable: they're stored.
var kidFeatures = []kidSwitch{
	{"sos", "SOS button", "thereabouts", true, true},
	{"checkin", "Check in (\"I'm here\")", "thereabouts", true, true},
	{"requests", "Ask for a pick-up or a call", "thereabouts", true, true},
	{"nudges", "Send nudges", "thereabouts", true, true},
	{"trips", "See other people's trips", "thereabouts", false, true},
	{"pause", "Pause sharing their location", "thereabouts", false, false},
	{"chat_start", "Start new chats and groups (groups with a child need a parent's OK)", "chat", true, true},
	{"chat_everyone", "Everyone they share a group with is already in their chats", "chat", true, false},
	{"chat_times", "Show times and dates in chats", "chat", false, true},
	{"chat_photos", "Send photos", "chat", true, true},
	{"chat_delete", "Delete their own messages", "chat", false, false},
	{"chat_mute", "Mute chats", "chat", false, false},
	{"voice", "Talk instead of typing, and hear messages read aloud", "chat", true, true},
	{"cal_3day", "Calendar: the 3 day view (younger children start on the 7 day view)", "calendar", false, true},
	{"cal_month", "Calendar: the month view", "calendar", false, true},
	{"feed", "The family feed, to the left of Home", "", false, true},
	{"steward", "Steward (only what they could do with a tap; bigger things it asks a parent)", "", false, true},
}

// Home screen tiles. Module tiles show once the module is available and on.
// Each can carry a size: "chat:half", "map:big" (half, wide or big; the map is never half).
// Home tiles. Some are placeholders for modules still being built (they show
// "coming soon"); "convo.<id>" is a shortcut to one chat.
var homeTiles = []string{"map", "chat", "sos", "checkin", "calendar", "todos", "chores", "meals", "routines", "nudges", "ride", "steward", "display", "meetings",
	"outings", "garage", "ledger", "pets", "profiles", "homestead", "contacts",
	// 0.50.1: glance tiles
	"today", "feed", "whoshome", "countdown", "clock", "note", "quickadd", "quiet", "weather",
	// 0.53: start a routine for someone (or on the TV)
	"startroutine",
	// a slideshow of photos chosen on each device
	"frame",
	// 0.91: Maintenance, the tools, and Tasks opened on one filter
	"maintenance", "fuel", "progress", "tools", "tasks.mine", "tasks.todos", "tasks.chores", "tasks.routines",
	// 0.99.7: Weather Alerts
	"weatheralerts",
	// 0.99.14: Screen Time (parents)
	"screentime"}

// retiredTiles are still accepted in saved layouts (so nothing else is lost) but no longer
// offered: Steward is in the corner of every screen now.
var retiredTiles = []string{"steward"}

// offeredTiles: the tiles that can be added.
func offeredTiles() []string {
	return slices.DeleteFunc(slices.Clone(homeTiles), func(id string) bool { return slices.Contains(retiredTiles, id) })
}

// "2x1@0": 2 columns, 1 row, in the first column.
var gridSize = regexp.MustCompile(`^[1-5]x[1-5](@[0-4](,[0-9]{1,2})?)?$`) // up to 5 across and 5 tall (one-button tiles: the app keeps them to 2 x 1)

var convoTile = regexp.MustCompile(`^convo\.[A-Za-z0-9_-]{1,64}$`)

// configuredTile: a tile set up when it was placed, so several can sit side by side: a "Start a
// routine" button for one routine ("startroutine.<routine id>"), one checklist ("checklist.<list id>") or a countdown to the person's own
// date and label ("countdown.<base64url of 2027-01-31|Label>"). What they point at is checked when
// they're used (a routine the person can no longer start just says so), not here.
var configuredTile = regexp.MustCompile(`^(startroutine\.[A-Za-z0-9_-]{1,240}|progress\.[A-Za-z0-9_-]{1,240}|checklist\.[A-Za-z0-9_-]{1,240}|countdown\.[A-Za-z0-9_-]{1,240}|board\.[A-Za-z0-9_-]{1,240})$`)

// Tile sizes: "WxH" (1-3 columns wide, 1-2 rows tall), and the older half/wide/big.
var tileSizes = []string{"1x1", "2x1", "3x1", "1x2", "2x2", "3x2", "half", "wide", "big"}

// maxHomeTiles only guards against nonsense: every tile there is, many times over.
const maxHomeTiles = 500

// presetFor: the defaults a child's switches start from, which follow their role (and,
// for an older child, whether a parent chose the teen defaults).
func presetFor(m *Member) string {
	if m.Display {
		return "younger"
	}
	if m.PasswordAllowed {
		if m.Kid != nil && m.Kid.Preset == "teen" {
			return "teen"
		}
		return "older"
	}
	return "younger"
}

// kidView is a child's effective settings: the preset with the parents' changes on top.
type kidView struct {
	Preset  string            `json:"preset"`
	Modules map[string]string `json:"modules"`
	// Sections is the pre-0.20 view (map, chat on or off), for older apps.
	Sections map[string]bool `json:"sections"`
	Features map[string]bool `json:"features"`
}

func (m *Member) kidSettings() kidView {
	v := kidView{Preset: presetFor(m), Modules: map[string]string{}, Sections: map[string]bool{}, Features: map[string]bool{}}
	child := m.role() == RoleChild
	var k KidSettings
	if m.Kid != nil {
		k = *m.Kid
	}
	for _, mod := range kidModules {
		lvl := mod.levelFor(v.Preset)
		// Settings from before levels: map/chat on or off.
		old := map[string]string{"thereabouts": "map", "chat": "chat"}[mod.ID]
		if on, ok := k.Sections[old]; ok && old != "" {
			lvl = map[bool]string{true: LevelFull, false: LevelOff}[on]
		}
		if val, ok := k.Modules[mod.ID]; ok {
			lvl = val
		}
		if !child {
			lvl = LevelFull
		}
		v.Modules[mod.ID] = lvl
	}
	v.Sections["map"] = v.Modules["thereabouts"] != LevelOff
	v.Sections["chat"] = v.Modules["chat"] != LevelOff
	for _, sw := range kidFeatures {
		on := sw.Older
		if v.Preset == "younger" {
			on = sw.Younger
		}
		if val, ok := k.Features[sw.ID]; ok {
			on = val
		}
		v.Features[sw.ID] = on || !child
	}
	return v
}

// level is this person's access to a module ("full" for adults).
func (m *Member) level(module string) string {
	if m.role() != RoleChild {
		return LevelFull
	}
	if l, ok := m.kidSettings().Modules[module]; ok {
		return l
	}
	return LevelFull
}

// can says whether this person may use a module ("map" and "chat" are the
// Map and Chat modules) or a feature. Adults can use everything.
func (m *Member) can(id string) bool {
	if m.role() != RoleChild {
		return true
	}
	v := m.kidSettings()
	switch id {
	case "map":
		id = "thereabouts"
	}
	if l, ok := v.Modules[id]; ok {
		return l != LevelOff
	}
	return v.Features[id]
}

func knownSwitch(list []kidSwitch, id string) bool {
	return slices.ContainsFunc(list, func(s kidSwitch) bool { return s.ID == id })
}

func knownModule(id string) bool {
	return slices.ContainsFunc(kidModules, func(m kidModule) bool { return m.ID == id })
}

func cleanHome(tiles []string) ([]string, bool) {
	out := []string{}
	seen := []string{}
	for _, t := range tiles {
		id, size, sized := strings.Cut(t, ":")
		// A tile this server doesn't know (a newer app) is left out, not refused.
		if !(slices.Contains(homeTiles, id) || convoTile.MatchString(id) || configuredTile.MatchString(id)) {
			continue
		}
		if sized && !slices.Contains(tileSizes, size) && !gridSize.MatchString(size) {
			t = id // an odd size: the tile at its usual size
		}
		if !slices.Contains(seen, id) {
			seen = append(seen, id)
			out = append(out, t)
		}
	}
	return out, len(out) <= maxHomeTiles
}

var (
	ErrNotChild   = errors.New("these settings are for children")
	ErrNotAllowed = errors.New("a parent has switched that off")
)

// SetKidSettings stores a child's settings. A new preset starts them afresh from
// it; switches given alongside apply on top. home nil leaves it as is.
func (s *Store) SetKidSettings(id string, preset string, modules map[string]string, features map[string]bool, home []string) (*Member, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.d.Members[id]
	if !ok {
		return nil, ErrNotFound
	}
	if m.role() != RoleChild {
		return nil, ErrNotChild
	}
	if m.Kid == nil {
		m.Kid = &KidSettings{Preset: presetFor(m)}
	}
	// A preset asked for: start their switches again from their role's defaults (the home screen
	// stays). An older child can have the teen defaults instead.
	if preset != "" {
		base := *m
		base.Kid = nil
		p := presetFor(&base)
		if preset == "teen" && p == "older" {
			p = "teen"
		}
		m.Kid = &KidSettings{Preset: p}
	}
	set := func(dst *map[string]bool, src map[string]bool) {
		if len(src) == 0 {
			return
		}
		if *dst == nil {
			*dst = map[string]bool{}
		}
		for k, v := range src {
			(*dst)[k] = v
		}
	}
	if len(modules) > 0 {
		if m.Kid.Modules == nil {
			m.Kid.Modules = map[string]string{}
		}
		for k, v := range modules {
			m.Kid.Modules[k] = v
		}
		// Levels replace the older on/off sections.
		m.Kid.Sections = nil
	}
	set(&m.Kid.Features, features)
	if home != nil {
		m.Home = home
	}
	err := s.saveLocked() // before the copy: saving brings their preset and overrides up to date
	cp := *m
	return &cp, err
}

// SetHome stores someone's own home screen (adults arrange their own).
func (s *Store) SetHome(id string, home []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.d.Members[id]
	if !ok {
		return ErrNotFound
	}
	m.Home = home
	return s.saveLocked()
}

// ---- the parent PIN

var pinPattern = regexp.MustCompile(`^[0-9]{4,8}$`)

func (s *Store) SetParentPIN(hash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.d.ParentPIN = hash
	return s.saveLocked()
}

func (s *Store) ParentPINHash() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.d.ParentPIN
}

func (s *Server) setPIN(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PIN string `json:"pin"` // "" removes it
	}
	if !readJSON(w, r, &body) {
		return
	}
	hash := ""
	if body.PIN != "" {
		if !pinPattern.MatchString(body.PIN) {
			writeError(w, http.StatusBadRequest, "the PIN is 4 to 8 digits")
			return
		}
		var err error
		if hash, err = HashPassword(body.PIN); err != nil {
			writeError(w, http.StatusInternalServerError, "could not save")
			return
		}
	}
	if err := s.store.SetParentPIN(hash); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminPIN(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]bool{"set": s.store.ParentPINHash() != ""})
		return
	}
	s.setPIN(w, r)
}

// handleFamilyPIN lets an admin set the PIN from their phone.
func (s *Server) handleFamilyPIN(w http.ResponseWriter, r *http.Request, me *Member) {
	if !me.Admin || me.role() != RoleParent {
		writeError(w, http.StatusForbidden, "only an admin can set the parent PIN")
		return
	}
	s.setPIN(w, r)
}

// handleCheckPIN: a device asks whether the PIN someone typed is right. Wrong
// guesses lock it for a while, like passwords.
func (s *Server) handleCheckPIN(w http.ResponseWriter, r *http.Request, me *Member) {
	var body struct {
		PIN string `json:"pin"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if st, msg := s.checkParentPIN(me, body.PIN); st != 0 {
		writeError(w, st, msg)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// checkParentPIN: 0 if pin is the family's parent PIN, else the status and why. Wrong tries
// count against this device, as with /api/pin/check.
func (s *Server) checkParentPIN(me *Member, pin string) (int, string) {
	hash := s.store.ParentPINHash()
	if hash == "" {
		return http.StatusNotFound, "no parent PIN is set; an admin sets one in the web console"
	}
	key := "pin:" + me.ID
	if d := s.limiter.Locked(key); d > 0 {
		return http.StatusTooManyRequests, "too many wrong tries; try again in " + minutesText(d)
	}
	if !VerifyPassword(pin, hash) {
		s.limiter.Fail(key)
		return http.StatusForbidden, "that's not the parent PIN"
	}
	s.limiter.Succeed(key)
	return 0, ""
}

// ---- a child's (or grandparent's) settings, for parents (app or console) and admins

type kidResponse struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	Access   string      `json:"access"`
	Settings *kidView    `json:"settings,omitempty"` // children only
	Home     []string    `json:"home"`
	HomeSet  bool        `json:"homeSet"`  // arranged (an empty home stays empty)
	Big      bool        `json:"big"`      // larger buttons and text
	Pictures bool        `json:"pictures"` // picture icons instead of the usual ones
	Modules  []kidModule `json:"modules"`  // the catalog, with each preset's defaults
	Features []kidSwitch `json:"features"`
	Levels   []string    `json:"levels"`
	Tiles    []string    `json:"tiles"`
	Sizes    []string    `json:"sizes"`
	Summary  []string    `json:"summary,omitempty"` // what they can see and do, in plain words
	// How a child's app lays out Home (for the console's preview): tiles across, and pages or one long board.
	HomeColumns string `json:"homeColumns,omitempty"`
	HomeMode    string `json:"homeMode,omitempty"`
}

func kidResponseFor(m *Member) kidResponse {
	home := m.Home
	if home == nil {
		home = []string{}
	}
	out := kidResponse{ID: m.ID, Name: m.Name, Access: m.access(), Home: home, HomeSet: m.Home != nil, Big: m.big(), Pictures: m.pictures(),
		Modules: kidModules, Features: kidFeatures, Levels: levels, Tiles: offeredTiles(), Sizes: tileSizes}
	if m.role() == RoleChild {
		v := m.kidSettings()
		out.Settings = &v
		out.HomeColumns, out.HomeMode = m.AppPrefs["homeColumns"], m.AppPrefs["homeMode"]
	}
	return out
}

// big and pictures: on by default for younger children, off for everyone else.
func (m *Member) big() bool {
	if m.Big != nil {
		return *m.Big
	}
	return m.access() == AccessYoungerChild
}

func (m *Member) pictures() bool {
	if m.Pictures != nil {
		return *m.Pictures
	}
	return m.access() == AccessYoungerChild
}

// SetAssist sets someone's larger buttons and picture icons (nil leaves one as is).
func (s *Store) SetAssist(id string, big, pictures *bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.d.Members[id]
	if !ok {
		return ErrNotFound
	}
	if big != nil {
		v := *big
		m.Big = &v
	}
	if pictures != nil {
		v := *pictures
		m.Pictures = &v
	}
	return s.saveLocked()
}

func (s *Server) kidSettingsHTTP(w http.ResponseWriter, r *http.Request) {
	m, ok := s.store.MemberByID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "no such person")
		return
	}
	child := m.role() == RoleChild
	if !child && m.role() != RoleGrandparent {
		writeError(w, http.StatusBadRequest, "these settings are for children and grandparents")
		return
	}
	if r.Method == http.MethodGet {
		out := kidResponseFor(m)
		out.Summary = s.accessSummary(m)
		writeJSON(w, http.StatusOK, out)
		return
	}
	var body struct {
		Preset   string            `json:"preset"`
		Modules  map[string]string `json:"modules"`
		Sections map[string]bool   `json:"sections"` // before 0.20
		Features map[string]bool   `json:"features"`
		Home     []string          `json:"home"`
		Usual    bool              `json:"usualHome"` // back to the app's usual home for their role
		Big      *bool             `json:"big"`
		Pictures *bool             `json:"pictures"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Preset != "" && body.Preset != "younger" && body.Preset != "older" && body.Preset != "teen" {
		writeError(w, http.StatusBadRequest, `preset is "younger", "older" or "teen"`)
		return
	}
	if body.Preset == "teen" && !m.PasswordAllowed {
		writeError(w, http.StatusBadRequest, "the teen defaults are for older children (their own sign-in)")
		return
	}
	if body.Modules == nil {
		body.Modules = map[string]string{}
	}
	for id, on := range body.Sections {
		mod := map[string]string{"map": "thereabouts", "chat": "chat"}[id]
		if mod == "" {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown section %q", id))
			return
		}
		body.Modules[mod] = map[bool]string{true: LevelFull, false: LevelOff}[on]
	}
	for id, lvl := range body.Modules {
		if !knownModule(id) || !slices.Contains(levels, lvl) {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown module %q or level %q (off, view, add or full)", id, lvl))
			return
		}
	}
	for id := range body.Features {
		if !knownSwitch(kidFeatures, id) {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown feature %q", id))
			return
		}
	}
	var home []string
	if body.Home != nil {
		var ok bool
		if home, ok = cleanHome(body.Home); !ok {
			writeError(w, http.StatusBadRequest, "too many home tiles")
			return
		}
	}
	if child && (body.Preset != "" || len(body.Modules) > 0 || len(body.Features) > 0) {
		if _, err := s.store.SetKidSettings(m.ID, body.Preset, body.Modules, body.Features, nil); err != nil {
			writeError(w, http.StatusInternalServerError, "could not save")
			return
		}
	}
	if body.Usual {
		s.store.SetHome(m.ID, nil)
	} else if home != nil {
		s.store.SetHome(m.ID, home)
	}
	if body.Big != nil || body.Pictures != nil {
		s.store.SetAssist(m.ID, body.Big, body.Pictures)
	}
	m, _ = s.store.MemberByID(m.ID)
	out := kidResponseFor(m)
	out.Summary = s.accessSummary(m)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleKidSettings(w http.ResponseWriter, r *http.Request, me *Member) {
	if me.role() != RoleParent {
		writeError(w, http.StatusForbidden, "only parents can change these settings")
		return
	}
	s.kidSettingsHTTP(w, r)
}

// ---- opening settings on a child's device from afar

const EventUnlock = "unlock" // to one device's person: settings may open for Duration ms

func (s *Server) unlockHTTP(w http.ResponseWriter, r *http.Request, by string) {
	m, ok := s.store.MemberByID(r.PathValue("id"))
	if !ok || m.role() == RoleDependent {
		writeError(w, http.StatusNotFound, "no such person")
		return
	}
	var body struct {
		Minutes int `json:"minutes"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Minutes <= 0 || body.Minutes > 60 {
		body.Minutes = 10
	}
	s.store.Unlock(m.ID, by, time.Duration(body.Minutes)*time.Minute)
	w.WriteHeader(http.StatusNoContent)
}

// Unlock lets settings open on someone's device for a while.
func (s *Store) Unlock(id, byName string, d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.addEventLocked(Event{Type: EventUnlock, To: id, MemberID: id, Name: byName, Duration: d.Milliseconds()})
	_ = s.saveLocked()
}

func (s *Server) handleUnlock(w http.ResponseWriter, r *http.Request, me *Member) {
	if me.role() != RoleParent {
		writeError(w, http.StatusForbidden, "only parents can do that")
		return
	}
	s.unlockHTTP(w, r, me.Name)
}

func (s *Server) handleAdminUnlock(w http.ResponseWriter, r *http.Request) {
	name := "A parent"
	if m := s.session(r).Member; m != nil {
		name = m.Name
	}
	s.unlockHTTP(w, r, name)
}

// ---- chat moderation

// hasChild says whether a conversation has a child in it (parents oversee those).
func hasChild(conv *Conversation, people map[string]Member) bool {
	for _, id := range conv.Members {
		if m, ok := people[id]; ok && m.role() == RoleChild {
			return true
		}
	}
	return false
}

// parentIDs are everyone who can approve a child's group.
func (s *Server) parentIDs(except string) []string {
	var out []string
	for _, m := range s.store.Members() {
		if m.role() == RoleParent && m.ID != except {
			out = append(out, m.ID)
		}
	}
	return out
}

// askParents tells parents that a child's group needs their OK.
func (s *Server) askParents(conv *Conversation, from *Member, people map[string]Member) {
	var names []string
	for _, id := range conv.Members {
		if id != from.ID {
			if m, ok := people[id]; ok {
				names = append(names, m.Name)
			}
		}
	}
	note := fmt.Sprintf("%s wants a group, %q, with %s. Open it to say yes or no.", from.Name, conv.Name, joinNames(names))
	s.store.ChatEvents(s.parentIDs(from.ID), from.ID, from.Name, conv.ID, "A new group needs your OK", note, 0)
}

func joinNames(n []string) string {
	switch len(n) {
	case 0:
		return "nobody yet"
	case 1:
		return n[0]
	}
	return fmt.Sprintf("%s and %s", strings.Join(n[:len(n)-1], ", "), n[len(n)-1])
}

// moderate applies a parent's (or the main admin's) decision to a chat with a child in it.
func (s *Server) moderate(w http.ResponseWriter, r *http.Request, by *Member) {
	if !s.chatReady(w) {
		return
	}
	users, people := s.chatUsers()
	conv, err := s.chat.conversation(r.PathValue("id"), users)
	if err != nil {
		writeError(w, http.StatusNotFound, "no such conversation")
		return
	}
	if conv.Kind == ConvFamily {
		writeError(w, http.StatusBadRequest, "the family chat can't be paused, blocked or deleted")
		return
	}
	if by != nil && !hasChild(conv, people) {
		writeError(w, http.StatusForbidden, "parents manage chats with a child in them")
		return
	}
	var body struct {
		Action string `json:"action"` // approve, pause, resume, block, unblock, delete
	}
	if !readJSON(w, r, &body) {
		return
	}
	status := ""
	switch body.Action {
	case "approve", "resume", "unblock":
	case "pause":
		status = ChatPaused
	case "block":
		status = ChatBlocked
	case "delete":
		if err := s.chat.DeleteConversation(conv.ID); err != nil {
			writeError(w, http.StatusInternalServerError, "could not delete")
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	default:
		writeError(w, http.StatusBadRequest, "action is approve, pause, resume, block, unblock or delete")
		return
	}
	if err := s.chat.SetStatus(conv.ID, status); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save")
		return
	}
	if body.Action == "approve" && conv.Status == ChatPending {
		from := &Member{Name: "A parent"}
		if by != nil {
			from = by
		}
		var to []string
		for _, id := range conv.Members {
			if by == nil || id != by.ID {
				to = append(to, id)
			}
		}
		s.store.ChatEvents(to, from.ID, from.Name, conv.ID, conv.Name, "Said yes to this group. You can chat now!", 0)
	}
	conv.Status = status
	viewer := ""
	if by != nil {
		viewer = by.ID
	}
	post := by != nil && slices.Contains(conv.Members, by.ID) && status == ""
	writeJSON(w, http.StatusOK, s.view(conv, viewer, !post, people))
}

func (s *Server) handleChatModerate(w http.ResponseWriter, r *http.Request, me *Member) {
	if me.role() != RoleParent {
		writeError(w, http.StatusForbidden, "only parents can do that")
		return
	}
	s.moderate(w, r, me)
}

func (s *Server) handleAdminChatModerate(w http.ResponseWriter, r *http.Request) {
	s.moderate(w, r, s.session(r).Member)
}

// deleteMessage: people delete their own messages; parents (and the main admin)
// any message in a chat with a child in it.
func (s *Server) deleteMessage(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.chatReady(w) {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("mid"), 10, 64)
	msg, err := s.chat.Message(id)
	if err != nil || msg.Conv != r.PathValue("id") {
		writeError(w, http.StatusNotFound, "no such message")
		return
	}
	if me != nil {
		users, people := s.chatUsers()
		conv, err := s.chat.conversation(msg.Conv, users)
		if err != nil {
			writeError(w, http.StatusNotFound, "no such message")
			return
		}
		_, read := access(me, conv, people)
		own := msg.SenderID == me.ID && me.can("chat_delete")
		oversee := me.role() == RoleParent && hasChild(conv, people)
		if !read || !(own || oversee) {
			writeError(w, http.StatusForbidden, "you can delete your own messages; parents can delete messages in children's chats")
			return
		}
	}
	if err := s.chat.DeleteMessage(id); err != nil {
		writeError(w, http.StatusInternalServerError, "could not delete")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleChatDeleteMessage(w http.ResponseWriter, r *http.Request, me *Member) {
	s.deleteMessage(w, r, me)
}

func (s *Server) handleAdminChatDeleteMessage(w http.ResponseWriter, r *http.Request) {
	s.deleteMessage(w, r, s.session(r).Member)
}

// kidChatOK refuses chat to a child whose parents switched it off.
func kidChatOK(w http.ResponseWriter, me *Member) bool {
	if !me.can("chat") {
		writeError(w, http.StatusForbidden, "chat is switched off for you")
		return false
	}
	return true
}

// assignedOnly: a younger child, by default, ticks off (and sees) only the chores and routines
// given to them by name: not ones for nobody in particular, or for the whole family, just
// because they're there. An admin can give a child more by setting the module to Full for them
// (console → Family → the child). Ticking off never lets them change, reassign or delete anything.
func assignedOnly(m *Member, module string) bool {
	return m != nil && !m.Display && m.access() == AccessYoungerChild && !levelAtLeast(m.level(module), LevelFull)
}

// mayTick: whether me may tick off something for these people (see assignedOnly).
func mayTick(me *Member, module string, who []string) bool {
	return !assignedOnly(me, module) || slices.Contains(who, me.ID)
}
