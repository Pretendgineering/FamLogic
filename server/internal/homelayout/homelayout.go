// Package homelayout stores each member's Home layout per surface and viewing
// mode (spec 06D, 06E). A layout is checked against the tile catalog on every
// save, so a client cannot store a tile or size the catalog does not offer, or a
// grid that overlaps itself.
package homelayout

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/tiles"
)

var (
	// ErrNone means no layout was ever saved, which is not the same as an empty one.
	ErrNone = errors.New("no saved layout")
	// ErrConflict means the layout changed since the version the caller read.
	ErrConflict = errors.New("the layout changed")
	// ErrLocked means a Group Admin manages this Home and the member may not change it.
	ErrLocked = errors.New("this Home is managed")
	// ErrInvalid wraps the reason a layout was refused.
	ErrInvalid = errors.New("invalid layout")
)

// Item is one placed tile instance.
type Item struct {
	ID   string `json:"id"`
	Tile string `json:"tile"`
	W    int    `json:"w"`
	H    int    `json:"h"`
	Col  int    `json:"col"`
	Row  int    `json:"row"`
	// Settings are this tile instance's own settings, limited to what the
	// catalog declares for the tile. Empty means the defaults.
	Settings map[string]any `json:"settings,omitempty"`
}

// Layout is one saved Home.
type Layout struct {
	Version  int64  `json:"version"`
	Columns  int    `json:"columns"`
	PageRows int    `json:"pageRows"`
	Items    []Item `json:"items"`
	// PageNames are the names of the pages by page number. On save, nil keeps
	// the names already stored; an empty list clears them.
	PageNames []string `json:"pageNames,omitempty"`
	// PageRules say which page opens first by weekday, time or kind of day (IDEA-022). On save, nil keeps
	// the rules already stored; mode "off" with no rules clears them.
	PageRules *PageRules `json:"pageRules,omitempty"`
	// Managed is true while a Group Admin has locked this Home.
	Managed bool `json:"managed"`
}

// Key names one layout of one member.
type Key struct {
	MembershipID string
	Surface      string
	Mode         string
}

// Service reads and saves layouts.
type Service struct {
	DB    *sql.DB
	Tiles *tiles.Catalog
	Now   func() time.Time
	// ToolOn says whether a group has switched a tool on. Starters leave out
	// tiles of a tool that is off. Nil leaves every tile in.
	ToolOn func(ctx context.Context, groupID, toolID string) (bool, error)
	// CanView says whether a person may view a capability area in a group.
	// Starters leave out tiles of an area the person cannot view, so the first
	// Home has no tile that cannot load. Nil leaves every tile in.
	CanView func(ctx context.Context, accountID, groupID, area string) (bool, error)
	// Silenced says whether a member's notification settings (a muted group or
	// a running temporary mute) silence ordinary notices in their group. Action
	// badges on Home follow it. Nil means no one is silenced.
	Silenced func(ctx context.Context, groupID, membershipID string) (bool, error)
}

// ActionBadges says whether Home tiles may show action badges (overdue, or
// waiting on this person) for a membership: not when the member has muted the
// group (IDEA-024).
func (s *Service) ActionBadges(ctx context.Context, membershipID string) (bool, error) {
	if s.Silenced == nil {
		return true, nil
	}
	var group string
	if err := s.DB.QueryRowContext(ctx, `SELECT group_id FROM memberships WHERE id = ?`, membershipID).Scan(&group); err != nil {
		return false, err
	}
	silenced, err := s.Silenced(ctx, group, membershipID)
	return !silenced, err
}

// viewArea is the capability area a tile's module reads. Modules with no
// area of their own (the group summary, the server tile) are never left out
// here; routines are read through the tasks area.
func viewArea(module string) string {
	switch module {
	case "groups", "server", "":
		return ""
	case "routines":
		return "tasks"
	}
	return module
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// Validate checks a layout against the grid rules and the tile catalog.
func (s *Service) Validate(l Layout) error {
	if l.Columns < 2 || l.Columns > 8 {
		return invalid("columns must be from 2 to 8")
	}
	if l.PageRows < 2 || l.PageRows > 12 {
		return invalid("pageRows must be from 2 to 12")
	}
	if _, err := cleanNames(l.PageNames); err != nil {
		return err
	}
	if _, err := cleanRules(l.PageRules); err != nil {
		return err
	}
	if len(l.Items) > 200 {
		return invalid("a layout holds at most 200 tiles")
	}
	seen := map[string]bool{}
	for _, it := range l.Items {
		if it.ID == "" || len(it.ID) > 64 {
			return invalid("every tile needs an id of up to 64 characters")
		}
		if seen[it.ID] {
			return invalid("tile id %q is used twice", it.ID)
		}
		seen[it.ID] = true
		t, ok := s.Tiles.Get(it.Tile)
		if !ok {
			return invalid("%q is not a tile in the catalog", it.Tile)
		}
		if err := t.ValidateSettings(it.Settings); err != nil {
			return invalid("%v", err)
		}
		if !t.Offers(fmt.Sprintf("%dx%d", it.W, it.H)) {
			return invalid("%s does not come in %dx%d", it.Tile, it.W, it.H)
		}
		if it.Col < 0 || it.Col+it.W > l.Columns {
			return invalid("%s leaves the grid sideways", it.ID)
		}
		if it.Row < 0 {
			return invalid("%s is above the grid", it.ID)
		}
		if it.H > l.PageRows || it.Row/l.PageRows != (it.Row+it.H-1)/l.PageRows {
			return invalid("%s crosses a page boundary", it.ID)
		}
	}
	for a := range l.Items {
		for b := a + 1; b < len(l.Items); b++ {
			x, y := l.Items[a], l.Items[b]
			if x.Col < y.Col+y.W && y.Col < x.Col+x.W && x.Row < y.Row+y.H && y.Row < x.Row+x.H {
				return invalid("%s overlaps %s", x.ID, y.ID)
			}
		}
	}
	return nil
}

// MaxPageNames and MaxPageNameLen bound the page names a layout carries.
const (
	MaxPageNames   = 20
	MaxPageNameLen = 40
)

// cleanNames trims each name and drops trailing blanks, so a list of blanks
// is stored as no names at all.
func cleanNames(in []string) ([]string, error) {
	if len(in) > MaxPageNames {
		return nil, invalid("a layout names at most %d pages", MaxPageNames)
	}
	out := make([]string, len(in))
	for i, n := range in {
		n = strings.TrimSpace(n)
		if utf8.RuneCountInString(n) > MaxPageNameLen {
			return nil, invalid("a page name is at most %d characters", MaxPageNameLen)
		}
		out[i] = n
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out, nil
}

// Get returns the saved layout, or ErrNone.
func (s *Service) Get(ctx context.Context, k Key) (Layout, error) {
	var l Layout
	var items, names, rules string
	err := s.DB.QueryRowContext(ctx,
		`SELECT version, columns, page_rows, items, page_names, page_rules FROM home_layouts WHERE membership_id = ? AND surface = ? AND mode = ?`,
		k.MembershipID, k.Surface, k.Mode).Scan(&l.Version, &l.Columns, &l.PageRows, &items, &names, &rules)
	if errors.Is(err, sql.ErrNoRows) {
		return Layout{}, ErrNone
	}
	if err != nil {
		return Layout{}, err
	}
	if err := json.Unmarshal([]byte(items), &l.Items); err != nil {
		return Layout{}, err
	}
	if l.Items == nil {
		l.Items = []Item{}
	}
	if err := json.Unmarshal([]byte(names), &l.PageNames); err != nil {
		return Layout{}, err
	}
	if len(l.PageNames) == 0 {
		l.PageNames = nil
	}
	if l.PageRules, err = parseStoredRules(rules); err != nil {
		return Layout{}, err
	}
	l.Managed, err = s.Locked(ctx, k)
	return l, err
}

// Locked reports whether a Group Admin manages this Home.
func (s *Service) Locked(ctx context.Context, k Key) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM home_locks WHERE membership_id = ? AND surface = ? AND mode = ?`,
		k.MembershipID, k.Surface, k.Mode).Scan(&n)
	return n > 0, err
}

// Save stores a layout if baseVersion is the current version (0 for the first
// save) and returns it with its new version. savedBy is the membership that
// made the change, which may differ from the owner once Home is managed.
func (s *Service) Save(ctx context.Context, k Key, savedBy string, baseVersion int64, in Layout) (Layout, error) {
	locked, err := s.Locked(ctx, k)
	if err != nil {
		return Layout{}, err
	}
	if locked {
		return Layout{}, ErrLocked
	}
	return s.save(ctx, k, savedBy, baseVersion, in, nil)
}

// SaveManaged is a Group Admin saving someone else's Home. lock says whether it
// stays locked for the member afterwards.
func (s *Service) SaveManaged(ctx context.Context, k Key, adminMembershipID string, baseVersion int64, in Layout, lock bool) (Layout, error) {
	return s.save(ctx, k, adminMembershipID, baseVersion, in, &lock)
}

func (s *Service) save(ctx context.Context, k Key, savedBy string, baseVersion int64, in Layout, lock *bool) (Layout, error) {
	if err := s.Validate(in); err != nil {
		return Layout{}, err
	}
	if in.Items == nil {
		in.Items = []Item{}
	}
	raw, err := json.Marshal(in.Items)
	if err != nil {
		return Layout{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Layout{}, err
	}
	defer tx.Rollback()
	var cur int64
	var oldNames, oldRules string
	err = tx.QueryRowContext(ctx,
		`SELECT version, page_names, page_rules FROM home_layouts WHERE membership_id = ? AND surface = ? AND mode = ?`,
		k.MembershipID, k.Surface, k.Mode).Scan(&cur, &oldNames, &oldRules)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Layout{}, err
	}
	// A save that leaves the names out keeps them, so an older app cannot wipe them.
	names := in.PageNames
	if names == nil && oldNames != "" {
		if err := json.Unmarshal([]byte(oldNames), &names); err != nil {
			return Layout{}, err
		}
	}
	names, err = cleanNames(names)
	if err != nil {
		return Layout{}, err
	}
	namesRaw, err := json.Marshal(names)
	if err != nil {
		return Layout{}, err
	}
	// A save that leaves the rules out keeps them, so an older app cannot wipe them.
	rules := in.PageRules
	if rules == nil && oldRules != "" {
		if rules, err = parseStoredRules(oldRules); err != nil {
			return Layout{}, err
		}
	}
	if rules, err = cleanRules(rules); err != nil {
		return Layout{}, err
	}
	rulesRaw := "{}"
	if rules != nil && (rules.Mode != PageRulesOff || len(rules.Rules) > 0) {
		b, err := json.Marshal(rules)
		if err != nil {
			return Layout{}, err
		}
		rulesRaw = string(b)
	}
	if cur != baseVersion {
		return Layout{}, ErrConflict
	}
	next := cur + 1
	at := s.now().Format(time.RFC3339Nano)
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO home_layouts (membership_id, surface, mode, version, columns, page_rows, items, page_names, page_rules, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (membership_id, surface, mode) DO UPDATE SET version = excluded.version, columns = excluded.columns,
		   page_rows = excluded.page_rows, items = excluded.items, page_names = excluded.page_names, page_rules = excluded.page_rules, updated_at = excluded.updated_at`,
		k.MembershipID, k.Surface, k.Mode, next, in.Columns, in.PageRows, string(raw), string(namesRaw), rulesRaw, at); err != nil {
		return Layout{}, err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO home_layout_history (membership_id, surface, mode, version, columns, page_rows, items, page_names, page_rules, saved_at, saved_by)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		k.MembershipID, k.Surface, k.Mode, next, in.Columns, in.PageRows, string(raw), string(namesRaw), rulesRaw, at, savedBy); err != nil {
		return Layout{}, err
	}
	if lock != nil {
		if *lock {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO home_locks (membership_id, surface, mode, locked_by, locked_at) VALUES (?, ?, ?, ?, ?)
				 ON CONFLICT (membership_id, surface, mode) DO UPDATE SET locked_by = excluded.locked_by, locked_at = excluded.locked_at`,
				k.MembershipID, k.Surface, k.Mode, savedBy, at); err != nil {
				return Layout{}, err
			}
		} else if _, err := tx.ExecContext(ctx,
			`DELETE FROM home_locks WHERE membership_id = ? AND surface = ? AND mode = ?`, k.MembershipID, k.Surface, k.Mode); err != nil {
			return Layout{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Layout{}, err
	}
	in.Version = next
	in.PageNames = names
	if len(names) == 0 {
		in.PageNames = nil
	}
	in.PageRules = nil
	if rulesRaw != "{}" {
		in.PageRules = rules
	}
	if lock != nil {
		in.Managed = *lock
	}
	return in, nil
}

// parseStoredRules reads what was stored: "{}" or empty means no rules.
func parseStoredRules(raw string) (*PageRules, error) {
	if raw == "" || raw == "{}" {
		return nil, nil
	}
	var r PageRules
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		return nil, err
	}
	if r.Rules == nil {
		r.Rules = []PageRule{}
	}
	return &r, nil
}

// Saved is one of a member's saved Homes, with the screen size and mode it is for.
type Saved struct {
	Surface string `json:"surface"`
	Mode    string `json:"mode"`
	Layout  Layout `json:"layout"`
}

// Saved lists every Home the member has saved, for their own export.
func (s *Service) Saved(ctx context.Context, membershipID string) ([]Saved, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT surface, mode FROM home_layouts WHERE membership_id = ? ORDER BY surface, mode`, membershipID)
	if err != nil {
		return nil, err
	}
	var keys []Key
	for rows.Next() {
		k := Key{MembershipID: membershipID}
		if err := rows.Scan(&k.Surface, &k.Mode); err != nil {
			rows.Close()
			return nil, err
		}
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	out := []Saved{}
	for _, k := range keys {
		l, err := s.Get(ctx, k)
		if errors.Is(err, ErrNone) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, Saved{Surface: k.Surface, Mode: k.Mode, Layout: l})
	}
	return out, nil
}
