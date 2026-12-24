// Package displays is the Family Display (spec 06AX, 04A): a shared TV, counter
// or wall screen that runs as a restricted destination, never as an adult
// account left unlocked.
//
// Two records make it up. A display profile is the editable look: pages of
// tiles, rotation, a time-and-day schedule, dimming and the Timeline bar. A
// registered display is one screen with its own permissions for an
// unidentified viewer. The viewer's permissions are the display's own and are
// never borrowed from whoever is editing, so the preview shows what the screen
// itself would show.
package displays

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/homelayout"
	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tiles"
)

// Area is the permission area.
const Area = "display"

// Errors, safe to show.
var (
	ErrBad        = errors.New("that display setting is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
	ErrConflict   = errors.New("the profile changed since you opened it")
)

// Limits (Proposed, engineering defaults).
const (
	MaxPages    = 12
	MaxRules    = 40
	MinRotation = 5
	MaxRotation = 600
)

// Page is one dashboard page: a grid of tiles, checked like a Home layout.
type Page struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Columns  int               `json:"columns"`
	PageRows int               `json:"pageRows"`
	Items    []homelayout.Item `json:"items"`
}

// Rotation turns the pages on a timer.
type Rotation struct {
	Enabled bool `json:"enabled"`
	Seconds int  `json:"seconds"`
}

// Rule picks a page for some weekdays and a span of the day. Weekdays are 0 for
// Monday to 6 for Sunday, times are minutes after midnight, and a span whose end
// is before its start runs overnight. The first rule that matches wins.
type Rule struct {
	ID     string `json:"id"`
	Days   []int  `json:"days"`
	Start  int    `json:"start"`
	End    int    `json:"end"`
	PageID string `json:"pageId"`
}

// Dimming is automatic dimming and the night mode.
type Dimming struct {
	// DimAfterMinutes is the idle time before the screen dims; 0 leaves it off.
	DimAfterMinutes int `json:"dimAfterMinutes"`
	// NightStart and NightEnd are minutes after midnight; both -1 means no night mode.
	NightStart int `json:"nightStart"`
	NightEnd   int `json:"nightEnd"`
	// NightMode is what the screen does at night: dim, clock or off.
	NightMode string `json:"nightMode"`
}

// TimelineBar is the persistent daily bar (spec 06AX, Taylor's priority). It is a
// clock showing time passing, never a measure of tasks completed.
type TimelineBar struct {
	Enabled bool `json:"enabled"`
	// TimelineID is a Timeline shared with the group; empty uses the display's own assignment.
	TimelineID string `json:"timelineId,omitempty"`
	Edge       string `json:"edge"`
	Size       string `json:"size"`
	// Ticks shows time ticks along the bar.
	Ticks bool `json:"ticks"`
}

// Appearance is light or dark on a screen: always light, always dark, or light by day
// (between LightFrom and LightUntil, minutes after midnight) and dark outside it.
// Left out, the screen keeps its own. The hours are the household's choice (Proposed);
// following the real sun needs a home place for the whole group, which does not exist yet.
type Appearance struct {
	Scheme     string `json:"scheme"`
	LightFrom  int    `json:"lightFrom,omitempty"`
	LightUntil int    `json:"lightUntil,omitempty"`
}

// Body is everything a profile holds besides its name.
type Body struct {
	Orientation string      `json:"orientation"`
	TextScale   int         `json:"textScale"`
	Pages       []Page      `json:"pages"`
	Rotation    Rotation    `json:"rotation"`
	Schedule    []Rule      `json:"schedule"`
	Dimming     Dimming     `json:"dimming"`
	Timeline    TimelineBar `json:"timeline"`
	Appearance  *Appearance `json:"appearance,omitempty"`
	// Theme is the colour theme the screen wears, by the ids in contracts/design/tokens.yaml. Left out, the
	// screen keeps the Default theme. It is how the screen looks, never what it may show.
	Theme string `json:"theme,omitempty"`
}

// Themes are the colour themes a screen can wear, in the order of contracts/design/tokens.yaml.
var Themes = []string{"dracula", "forest", "ocean", "paper", "noir", "orange", "chill", "nightshift", "gamer", "couch", "contrast", "hannah"}

func knownTheme(id string) bool {
	for _, t := range Themes {
		if t == id {
			return true
		}
	}
	return false
}

// Profile is a saved display profile.
type Profile struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version int64  `json:"version"`
	Body
	CanEdit bool `json:"canEdit"`
}

// Viewer is what an unidentified person at one screen may see and do (spec 04A).
// The defaults are the household calendar, the meal plan, the weather and
// timers, plus adding groceries to a list the household has authorised.
type Viewer struct {
	// Modules are the tile modules the screen may show.
	Modules []string `json:"modules"`
	// AddGroceries lets someone at the screen add to the household shopping list.
	AddGroceries bool `json:"addGroceries"`
	// Timers lets someone start and stop timers.
	Timers bool `json:"timers"`
	// Albums are the photo albums this screen may show, in the order to play them.
	// A screen sees no album that is not listed here.
	Albums []string `json:"albums,omitempty"`
	// Identify lets people at the screen identify themselves with a personal PIN to see
	// their own tasks for a short time (spec 04B). Off by default.
	Identify bool `json:"identify,omitempty"`
	// IdentifySeconds is how long the screen stays identified with nobody touching it:
	// 15 to 300, and 60 when zero.
	IdentifySeconds int `json:"identifySeconds,omitempty"`
	// IdentifyComplete lets the person identified here mark their own open tasks done
	// from the screen, as themselves. Off by default; it needs Identify.
	IdentifyComplete bool `json:"identifyComplete,omitempty"`
	// IdentifyPeople limits who this screen offers to identify: only these members of the group. Empty
	// means everyone who has set a PIN. A kids' tablet lists its children, so it never offers a grown-up
	// or another child, and refuses them the same way as a wrong PIN. Needs Identify.
	IdentifyPeople []string `json:"identifyPeople,omitempty"`
}

// Display is one registered screen.
type Display struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Room      string `json:"room"`
	ProfileID string `json:"profileId,omitempty"`
	Viewer    Viewer `json:"viewer"`
	CanEdit   bool   `json:"canEdit"`
	// Paired says a screen is paired to this display; LastSeenAt is when it last asked.
	Paired     bool   `json:"paired"`
	LastSeenAt string `json:"lastSeenAt,omitempty"`
}

// Input saves a profile. A zero Version creates it; any other must match.
type Input struct {
	ID      string
	Version int64
	Name    string
	Body
}

// DisplayInput saves a display.
type DisplayInput struct {
	ID        string
	Name      string
	Room      string
	ProfileID string
	Viewer    Viewer
}

// DefaultViewer is what a new display allows an unidentified viewer (spec 04A).
func DefaultViewer() Viewer {
	return Viewer{Modules: []string{"calendar", "meals", "weather", "timers"}, Timers: true}
}

// never are modules a shared screen can never show to an unidentified viewer,
// whatever its settings say: server health and account details are not a
// household's wall.
var never = map[string]bool{"server": true, "groups": true, "vault": true, "budget": true, "health": true}

// ShowsTile says whether an unidentified viewer at a screen sees a tile. Tiles
// with no module (the clock, a note) always show, personal tiles ("mine") never
// do, and everything else needs its module on the screen's list.
func ShowsTile(v Viewer, t tiles.Tile) bool {
	if strings.HasSuffix(t.ID, ".mine") || never[t.Module] {
		return false
	}
	if t.Module == "" {
		return true
	}
	for _, m := range v.Modules {
		if m == t.Module {
			return true
		}
	}
	return false
}

// Service runs displays.
type Service struct {
	DB    *sql.DB
	Allow records.Authorize
	Tiles *tiles.Catalog
	Clock func() time.Time
}

func (s *Service) now() time.Time {
	if s.Clock != nil {
		return s.Clock()
	}
	return time.Now()
}

func (s *Service) may(ctx context.Context, a records.Actor, action string) bool {
	ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Area, action)
	return err == nil && ok
}

func bad(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrBad, fmt.Sprintf(format, args...))
}

// Validate checks a profile body. The pages follow the same grid and catalog
// rules as a Home layout, so a display never stores a tile that does not exist.
func (s *Service) Validate(ctx context.Context, groupID string, b Body) error {
	if b.Orientation != "landscape" && b.Orientation != "portrait" {
		return bad("orientation is landscape or portrait")
	}
	if b.TextScale < 80 || b.TextScale > 250 {
		return bad("text scale is from 80 to 250 percent")
	}
	if len(b.Pages) == 0 || len(b.Pages) > MaxPages {
		return bad("a profile has from 1 to %d pages", MaxPages)
	}
	grid := &homelayout.Service{Tiles: s.Tiles}
	pageIDs := map[string]bool{}
	for _, p := range b.Pages {
		if p.ID == "" || len(p.ID) > 64 || pageIDs[p.ID] {
			return bad("every page needs its own id")
		}
		pageIDs[p.ID] = true
		if n := strings.TrimSpace(p.Name); n == "" || len(n) > 40 {
			return bad("every page needs a name of up to 40 characters")
		}
		if err := grid.Validate(homelayout.Layout{Columns: p.Columns, PageRows: p.PageRows, Items: p.Items}); err != nil {
			return bad("page %q: %s", p.Name, strings.TrimPrefix(err.Error(), homelayout.ErrInvalid.Error()+": "))
		}
		for _, it := range p.Items {
			if t, _ := s.Tiles.Get(it.Tile); strings.HasSuffix(t.ID, ".mine") || never[t.Module] {
				return bad("%s cannot be shown on a shared screen", t.Label)
			}
		}
	}
	if b.Rotation.Enabled && (b.Rotation.Seconds < MinRotation || b.Rotation.Seconds > MaxRotation) {
		return bad("rotation is from %d to %d seconds", MinRotation, MaxRotation)
	}
	if len(b.Schedule) > MaxRules {
		return bad("a schedule holds at most %d rules", MaxRules)
	}
	ruleIDs := map[string]bool{}
	for _, r := range b.Schedule {
		if r.ID == "" || ruleIDs[r.ID] {
			return bad("every schedule rule needs its own id")
		}
		ruleIDs[r.ID] = true
		if !pageIDs[r.PageID] {
			return bad("a schedule rule names a page that is not in this profile")
		}
		if len(r.Days) == 0 {
			return bad("a schedule rule needs at least one day")
		}
		for _, d := range r.Days {
			if d < 0 || d > 6 {
				return bad("days are 0 for Monday to 6 for Sunday")
			}
		}
		if r.Start < 0 || r.Start > 1439 || r.End < 0 || r.End > 1439 || r.Start == r.End {
			return bad("a schedule rule needs a start and a different end within one day")
		}
	}
	d := b.Dimming
	if d.DimAfterMinutes < 0 || d.DimAfterMinutes > 240 {
		return bad("dimming starts after 0 to 240 idle minutes")
	}
	if d.NightMode != "dim" && d.NightMode != "clock" && d.NightMode != "off" {
		return bad("night mode is dim, clock or off")
	}
	nightOff := d.NightStart == -1 && d.NightEnd == -1
	if !nightOff && (d.NightStart < 0 || d.NightStart > 1439 || d.NightEnd < 0 || d.NightEnd > 1439 || d.NightStart == d.NightEnd) {
		return bad("night mode needs a start and a different end, or both left off")
	}
	if b.Theme != "" && !knownTheme(b.Theme) {
		return bad("a screen wears one of the known colour themes")
	}
	if a := b.Appearance; a != nil {
		if a.Scheme != "light" && a.Scheme != "dark" && a.Scheme != "day" {
			return bad("a screen is light, dark or light by day")
		}
		if a.Scheme == "day" && (a.LightFrom < 0 || a.LightFrom > 1439 || a.LightUntil < 0 || a.LightUntil > 1439 || a.LightFrom == a.LightUntil) {
			return bad("light by day needs a start and a different end within one day")
		}
	}
	t := b.Timeline
	if t.Edge != "top" && t.Edge != "bottom" && t.Edge != "left" && t.Edge != "right" {
		return bad("the Timeline bar sits on the top, bottom, left or right edge")
	}
	if t.Size != "small" && t.Size != "medium" && t.Size != "large" {
		return bad("the Timeline bar is small, medium or large")
	}
	if t.TimelineID != "" {
		var n int
		err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM timelines WHERE id = ? AND group_id = ? AND audience = 'group' AND retired_at IS NULL`, t.TimelineID, groupID).Scan(&n)
		if err != nil {
			return err
		}
		if n != 1 {
			return bad("a shared screen can show only a Timeline shared with the group")
		}
	}
	return nil
}

func (s *Service) member(ctx context.Context, a records.Actor) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, a.GroupID, a.AccountID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

func cleanName(n string) (string, error) {
	n = strings.TrimSpace(n)
	if n == "" || len(n) > 60 {
		return "", bad("a name of up to 60 characters is needed")
	}
	return n, nil
}

// SaveProfile creates a profile or replaces one. Creating needs create_shared;
// changing needs edit_shared.
func (s *Service) SaveProfile(ctx context.Context, a records.Actor, in Input) (Profile, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return Profile{}, err
	}
	action := "create_shared"
	if in.ID != "" {
		action = "edit_shared"
	}
	if !s.may(ctx, a, action) {
		return Profile{}, ErrNotAllowed
	}
	name, err := cleanName(in.Name)
	if err != nil {
		return Profile{}, err
	}
	if err := s.Validate(ctx, a.GroupID, in.Body); err != nil {
		return Profile{}, err
	}
	body, _ := json.Marshal(in.Body)
	now := s.now().UTC().Format(time.RFC3339)
	if in.ID == "" {
		id := ids.New("dp", s.now())
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO display_profiles (id, group_id, name, version, body, created_by, created_at, updated_at) VALUES (?, ?, ?, 1, ?, ?, ?, ?)`,
			id, a.GroupID, name, string(body), me, now, now); err != nil {
			return Profile{}, err
		}
		return s.GetProfile(ctx, a, id)
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE display_profiles SET name = ?, body = ?, version = version + 1, updated_at = ? WHERE id = ? AND group_id = ? AND retired_at IS NULL AND version = ?`,
		name, string(body), now, in.ID, a.GroupID, in.Version)
	if err != nil {
		return Profile{}, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		var have int
		if s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM display_profiles WHERE id = ? AND group_id = ? AND retired_at IS NULL`, in.ID, a.GroupID).Scan(&have) == nil && have == 1 {
			return Profile{}, ErrConflict
		}
		return Profile{}, ErrNotFound
	}
	return s.GetProfile(ctx, a, in.ID)
}

// GetProfile returns one profile. Needs view.
func (s *Service) GetProfile(ctx context.Context, a records.Actor, id string) (Profile, error) {
	if _, err := s.member(ctx, a); err != nil {
		return Profile{}, err
	}
	if !s.may(ctx, a, "view") {
		return Profile{}, ErrNotAllowed
	}
	var p Profile
	var body string
	var retired sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT id, name, version, body, retired_at FROM display_profiles WHERE id = ? AND group_id = ?`, id, a.GroupID).
		Scan(&p.ID, &p.Name, &p.Version, &body, &retired)
	if errors.Is(err, sql.ErrNoRows) || retired.Valid {
		return Profile{}, ErrNotFound
	}
	if err != nil {
		return Profile{}, err
	}
	if err := json.Unmarshal([]byte(body), &p.Body); err != nil {
		return Profile{}, err
	}
	p.CanEdit = s.may(ctx, a, "edit_shared")
	return p, nil
}

// ListProfiles returns the group's profiles, oldest first. Needs view.
func (s *Service) ListProfiles(ctx context.Context, a records.Actor) ([]Profile, error) {
	if _, err := s.member(ctx, a); err != nil {
		return nil, err
	}
	if !s.may(ctx, a, "view") {
		return nil, ErrNotAllowed
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM display_profiles WHERE group_id = ? AND retired_at IS NULL ORDER BY created_at, id`, a.GroupID)
	if err != nil {
		return nil, err
	}
	var idl []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		idl = append(idl, id)
	}
	rows.Close()
	out := []Profile{}
	for _, id := range idl {
		p, err := s.GetProfile(ctx, a, id)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// DuplicateProfile copies a profile under a new name, leaving the original
// unchanged (spec 06AX, acceptance example for templates). Needs create_shared.
func (s *Service) DuplicateProfile(ctx context.Context, a records.Actor, id, name string) (Profile, error) {
	src, err := s.GetProfile(ctx, a, id)
	if err != nil {
		return Profile{}, err
	}
	return s.SaveProfile(ctx, a, Input{Name: name, Body: src.Body})
}

// RetireProfile removes a profile. Screens that used it fall back to no profile
// and show a neutral clock until one is chosen. Needs edit_shared.
func (s *Service) RetireProfile(ctx context.Context, a records.Actor, id string) error {
	if _, err := s.member(ctx, a); err != nil {
		return err
	}
	if !s.may(ctx, a, "edit_shared") {
		return ErrNotAllowed
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE display_profiles SET retired_at = ? WHERE id = ? AND group_id = ? AND retired_at IS NULL`, s.now().UTC().Format(time.RFC3339), id, a.GroupID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `UPDATE displays SET profile_id = NULL WHERE profile_id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func cleanViewer(v Viewer) (Viewer, error) {
	known := map[string]bool{"calendar": true, "meals": true, "weather": true, "timers": true, "tasks": true, "chores": true, "routines": true, "board": true, "feed": true, "shopping": true, "recipes": true, "maintenance": true, "profiles": true, "wakeclock": true, "photos": true, "contacts": true, "cameras": true}
	seen := map[string]bool{}
	out := []string{}
	for _, m := range v.Modules {
		if never[m] {
			return v, bad("%s can never be shown on a shared screen", m)
		}
		if !known[m] {
			return v, bad("%q is not something a screen can show", m)
		}
		if !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	sort.Strings(out)
	v.Modules = out
	if v.IdentifyComplete && !v.Identify {
		return v, bad("people can mark tasks done at a screen only where they can identify themselves")
	}
	if len(v.IdentifyPeople) > 0 && !v.Identify {
		return v, bad("a screen limits who identifies only where people can identify themselves")
	}
	if len(v.IdentifyPeople) > 30 {
		return v, bad("a screen can name up to 30 people")
	}
	people := []string{}
	seenP := map[string]bool{}
	for _, m := range v.IdentifyPeople {
		if m == "" || len(m) > 64 {
			return v, bad("every person named is a member of this group")
		}
		if !seenP[m] {
			seenP[m] = true
			people = append(people, m)
		}
	}
	sort.Strings(people)
	v.IdentifyPeople = people
	if len(people) == 0 {
		v.IdentifyPeople = nil
	}
	if v.IdentifySeconds != 0 && (v.IdentifySeconds < 15 || v.IdentifySeconds > 300) {
		return v, bad("a screen stays identified for 15 to 300 seconds with nobody touching it")
	}
	if len(v.Albums) > 20 {
		return v, bad("a screen can show up to 20 albums")
	}
	seenAlbum := map[string]bool{}
	albums := []string{}
	for _, id := range v.Albums {
		if id == "" || len(id) > 100 {
			return v, bad("an album is named by its id")
		}
		if !seenAlbum[id] {
			seenAlbum[id] = true
			albums = append(albums, id)
		}
	}
	v.Albums = albums
	return v, nil
}

// SaveDisplay registers a screen or changes one. Needs manage_area, because a
// screen's own permissions decide what anyone standing at it can reach.
func (s *Service) SaveDisplay(ctx context.Context, a records.Actor, in DisplayInput) (Display, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return Display{}, err
	}
	if !s.may(ctx, a, "manage_area") {
		return Display{}, ErrNotAllowed
	}
	name, err := cleanName(in.Name)
	if err != nil {
		return Display{}, err
	}
	room := strings.TrimSpace(in.Room)
	if len(room) > 60 {
		return Display{}, bad("a room name of up to 60 characters")
	}
	v, err := cleanViewer(in.Viewer)
	if err != nil {
		return Display{}, err
	}
	for _, m := range v.IdentifyPeople {
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, m, a.GroupID).Scan(&n); err != nil {
			return Display{}, err
		}
		if n != 1 {
			return Display{}, bad("every person named is a member of this group")
		}
	}
	var profile any
	if in.ProfileID != "" {
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM display_profiles WHERE id = ? AND group_id = ? AND retired_at IS NULL`, in.ProfileID, a.GroupID).Scan(&n); err != nil {
			return Display{}, err
		}
		if n != 1 {
			return Display{}, bad("that profile is not in this group")
		}
		profile = in.ProfileID
	}
	vj, _ := json.Marshal(v)
	if in.ID == "" {
		id := ids.New("ds", s.now())
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO displays (id, group_id, name, room, profile_id, viewer, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			id, a.GroupID, name, room, profile, string(vj), me, s.now().UTC().Format(time.RFC3339)); err != nil {
			return Display{}, err
		}
		return s.GetDisplay(ctx, a, id)
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE displays SET name = ?, room = ?, profile_id = ?, viewer = ? WHERE id = ? AND group_id = ? AND retired_at IS NULL`,
		name, room, profile, string(vj), in.ID, a.GroupID)
	if err != nil {
		return Display{}, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return Display{}, ErrNotFound
	}
	return s.GetDisplay(ctx, a, in.ID)
}

// GetDisplay returns one screen. Needs view.
func (s *Service) GetDisplay(ctx context.Context, a records.Actor, id string) (Display, error) {
	if _, err := s.member(ctx, a); err != nil {
		return Display{}, err
	}
	if !s.may(ctx, a, "view") {
		return Display{}, ErrNotAllowed
	}
	var d Display
	var profile sql.NullString
	var viewer string
	var retired sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT id, name, room, profile_id, viewer, retired_at FROM displays WHERE id = ? AND group_id = ?`, id, a.GroupID).
		Scan(&d.ID, &d.Name, &d.Room, &profile, &viewer, &retired)
	if errors.Is(err, sql.ErrNoRows) || retired.Valid {
		return Display{}, ErrNotFound
	}
	if err != nil {
		return Display{}, err
	}
	d.ProfileID = profile.String
	if err := json.Unmarshal([]byte(viewer), &d.Viewer); err != nil {
		return Display{}, err
	}
	d.CanEdit = s.may(ctx, a, "manage_area")
	d.Paired, d.LastSeenAt = s.pairedState(ctx, d.ID)
	return d, nil
}

// ListDisplays returns the group's screens. Needs view.
func (s *Service) ListDisplays(ctx context.Context, a records.Actor) ([]Display, error) {
	if _, err := s.member(ctx, a); err != nil {
		return nil, err
	}
	if !s.may(ctx, a, "view") {
		return nil, ErrNotAllowed
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM displays WHERE group_id = ? AND retired_at IS NULL ORDER BY created_at, id`, a.GroupID)
	if err != nil {
		return nil, err
	}
	var idl []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		idl = append(idl, id)
	}
	rows.Close()
	out := []Display{}
	for _, id := range idl {
		d, err := s.GetDisplay(ctx, a, id)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// RetireDisplay removes a screen. Needs manage_area.
func (s *Service) RetireDisplay(ctx context.Context, a records.Actor, id string) error {
	if _, err := s.member(ctx, a); err != nil {
		return err
	}
	if !s.may(ctx, a, "manage_area") {
		return ErrNotAllowed
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE displays SET retired_at = ? WHERE id = ? AND group_id = ? AND retired_at IS NULL`, s.now().UTC().Format(time.RFC3339), id, a.GroupID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrNotFound
	}
	return nil
}

// PreviewPage is one page as an unidentified viewer sees it.
type PreviewPage struct {
	Page
	// Hidden lists the tiles removed because the screen may not show them.
	Hidden []Hidden `json:"hidden"`
}

// Hidden says which tile was left out and why, so an editor sees the reason.
type Hidden struct {
	ItemID string `json:"itemId"`
	Tile   string `json:"tile"`
	Reason string `json:"reason"`
}

// Preview is a profile as one screen's own viewer would see it (spec 06AX,
// "Preview as unidentified user"). It never uses the editor's rights.
type Preview struct {
	DisplayID string        `json:"displayId"`
	Profile   Profile       `json:"profile"`
	Viewer    Viewer        `json:"viewer"`
	Pages     []PreviewPage `json:"pages"`
}

// Preview shows a profile as the given screen's unidentified viewer would see
// it. Needs view. With an empty displayID it uses the default viewer.
func (s *Service) Preview(ctx context.Context, a records.Actor, profileID, displayID string) (Preview, error) {
	p, err := s.GetProfile(ctx, a, profileID)
	if err != nil {
		return Preview{}, err
	}
	v := DefaultViewer()
	if displayID != "" {
		d, err := s.GetDisplay(ctx, a, displayID)
		if err != nil {
			return Preview{}, err
		}
		v = d.Viewer
	}
	out := Preview{DisplayID: displayID, Profile: p, Viewer: v}
	for _, pg := range p.Pages {
		pp := PreviewPage{Page: pg, Hidden: []Hidden{}}
		pp.Items = []homelayout.Item{}
		for _, it := range pg.Items {
			t, _ := s.Tiles.Get(it.Tile)
			if ShowsTile(v, t) {
				pp.Items = append(pp.Items, it)
				continue
			}
			reason := "This screen is not set to show " + t.Module + "."
			if strings.HasSuffix(t.ID, ".mine") {
				reason = "Personal tiles are never shown to an unidentified viewer."
			} else if never[t.Module] {
				reason = "A shared screen never shows this."
			}
			pp.Hidden = append(pp.Hidden, Hidden{ItemID: it.ID, Tile: it.Tile, Reason: reason})
		}
		out.Pages = append(out.Pages, pp)
	}
	return out, nil
}

// PageAt picks the page a profile shows at an instant, in the given time zone:
// the first schedule rule that matches, otherwise the first page. It is pure, so
// a screen that holds the last profile runs the same rule offline.
func PageAt(b Body, at time.Time, loc *time.Location) Page {
	local := at.In(loc)
	day := (int(local.Weekday()) + 6) % 7
	min := local.Hour()*60 + local.Minute()
	for _, r := range b.Schedule {
		match := false
		for _, d := range r.Days {
			if d == day {
				match = true
			}
		}
		if !match {
			continue
		}
		var in bool
		if r.Start < r.End {
			in = min >= r.Start && min < r.End
		} else {
			in = min >= r.Start || min < r.End
		}
		if in {
			for _, p := range b.Pages {
				if p.ID == r.PageID {
					return p
				}
			}
		}
	}
	return b.Pages[0]
}

// IsNight says whether the night mode applies at an instant.
func IsNight(d Dimming, at time.Time, loc *time.Location) bool {
	if d.NightStart == -1 && d.NightEnd == -1 {
		return false
	}
	local := at.In(loc)
	min := local.Hour()*60 + local.Minute()
	if d.NightStart < d.NightEnd {
		return min >= d.NightStart && min < d.NightEnd
	}
	return min >= d.NightStart || min < d.NightEnd
}
