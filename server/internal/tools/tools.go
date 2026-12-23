// Package tools is the Tools shell (spec 06AJ). It keeps, for each group, which
// tools are switched on, and for each member which shortcuts they have hidden.
// Access to a tool needs three things: the group has enabled it, the person has
// permission for that tool, and permission for what it links to. This package
// answers the first; hiding a shortcut changes only what one person sees.
package tools

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Area is the permission area for the shell. Each tool brings its own area too.
const Area = "tools"

// Tool is one entry in the catalog.
type Tool struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
	// Available says the tool is built. A tool that is not built yet is listed so
	// the catalog is honest about what is coming, but cannot be switched on.
	Available bool `json:"available"`
	Enabled   bool `json:"enabled"`
	Hidden    bool `json:"hidden"`
}

// Catalog is every tool the product plans, in the order the spec lists them
// (spec Tool index). Available flips to true when a slice builds the tool.
var Catalog = []struct {
	ID, Label, Description string
	Available              bool
}{
	{"timers", "Timers and stopwatches", "Named timers and stopwatches, shared with the people and screens that need them.", true},
	{"timelines", "Timelines", "The day laid out in blocks, linked to routines and the calendar.", true},
	{"wake", "Wake Up Clock", "A clock that tells a child whether it is time to stay in bed or to get up.", true},
	{"meeting", "Family meetings", "An agenda, notes and decisions for family meetings.", true},
	{"progress", "Progress tracker", "Streaks and gentle goals with no penalty for a broken streak.", true},
	{"ledger", "Budget", "A private personal ledger of accounts, categories and transactions, kept by manual entry.", true},
	{"weather", "Weather alerts", "Weather warnings for the places that matter to the family.", false},
	{"fuel", "Fuel and mileage", "Fill-ups and mileage for the family's vehicles.", false},
	{"screentime", "Screen time", "Screen limits for a child's device, set by their guardians.", true},
}

// Errors, safe to show.
var (
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
	// ErrUnavailable means the tool is planned but not built yet.
	ErrUnavailable = errors.New("that tool is not built yet")
)

// Service keeps tool enablement and shortcuts.
type Service struct {
	DB    *sql.DB
	Allow records.Authorize
	Now   func() time.Time
	// OnChange is told when a group switches a tool on or off, so the tool can
	// pause its own jobs and check rights again when it comes back. Optional.
	OnChange func(ctx context.Context, groupID, toolID string, enabled bool) error
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func known(id string) (int, bool) {
	for i, t := range Catalog {
		if t.ID == id {
			return i, true
		}
	}
	return 0, false
}

func (s *Service) membership(ctx context.Context, a records.Actor) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, a.GroupID, a.AccountID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

// Enabled says whether a group has switched a tool on. Other tools call this
// before they act, so a switched-off tool does nothing.
func (s *Service) Enabled(ctx context.Context, groupID, toolID string) (bool, error) {
	i, ok := known(toolID)
	if !ok || !Catalog[i].Available {
		return false, nil
	}
	var on int
	err := s.DB.QueryRowContext(ctx, `SELECT enabled FROM group_tools WHERE group_id = ? AND tool_id = ?`, groupID, toolID).Scan(&on)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return on == 1, err
}

// List shows the catalog as this member sees it. It needs the view grant.
func (s *Service) List(ctx context.Context, a records.Actor) ([]Tool, error) {
	if ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Area, "view"); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrNotAllowed
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return nil, err
	}
	on := map[string]bool{}
	rows, err := s.DB.QueryContext(ctx, `SELECT tool_id, enabled FROM group_tools WHERE group_id = ?`, a.GroupID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var e int
		if err := rows.Scan(&id, &e); err != nil {
			rows.Close()
			return nil, err
		}
		on[id] = e == 1
	}
	rows.Close()
	hid := map[string]bool{}
	hrows, err := s.DB.QueryContext(ctx, `SELECT tool_id FROM member_tool_hidden WHERE membership_id = ?`, me)
	if err != nil {
		return nil, err
	}
	for hrows.Next() {
		var id string
		if err := hrows.Scan(&id); err != nil {
			hrows.Close()
			return nil, err
		}
		hid[id] = true
	}
	hrows.Close()
	out := make([]Tool, 0, len(Catalog))
	for _, c := range Catalog {
		out = append(out, Tool{ID: c.ID, Label: c.Label, Description: c.Description, Available: c.Available, Enabled: c.Available && on[c.ID], Hidden: hid[c.ID]})
	}
	return out, nil
}

// SetEnabled switches a tool on or off for the whole group. Only a Group Admin
// (the manage_area grant) may. The tool's records and settings are kept.
func (s *Service) SetEnabled(ctx context.Context, a records.Actor, toolID string, enabled bool) error {
	if ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Area, "manage_area"); err != nil {
		return err
	} else if !ok {
		return ErrNotAllowed
	}
	i, ok := known(toolID)
	if !ok {
		return ErrNotFound
	}
	if enabled && !Catalog[i].Available {
		return ErrUnavailable
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return err
	}
	var was int
	_ = s.DB.QueryRowContext(ctx, `SELECT enabled FROM group_tools WHERE group_id = ? AND tool_id = ?`, a.GroupID, toolID).Scan(&was)
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO group_tools (group_id, tool_id, enabled, changed_by, changed_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (group_id, tool_id) DO UPDATE SET enabled = excluded.enabled, changed_by = excluded.changed_by, changed_at = excluded.changed_at`,
		a.GroupID, toolID, b2i(enabled), me, s.now().UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	if s.OnChange != nil && (was == 1) != enabled {
		return s.OnChange(ctx, a.GroupID, toolID, enabled)
	}
	return nil
}

// SetHidden hides or shows one's own shortcut. It changes nothing for anyone
// else and grants no access to a tool the group has not enabled.
func (s *Service) SetHidden(ctx context.Context, a records.Actor, toolID string, hidden bool) error {
	if ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Area, "view"); err != nil {
		return err
	} else if !ok {
		return ErrNotAllowed
	}
	if _, ok := known(toolID); !ok {
		return ErrNotFound
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return err
	}
	if hidden {
		_, err = s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO member_tool_hidden (membership_id, tool_id, hidden_at) VALUES (?, ?, ?)`, me, toolID, s.now().UTC().Format(time.RFC3339))
	} else {
		_, err = s.DB.ExecContext(ctx, `DELETE FROM member_tool_hidden WHERE membership_id = ? AND tool_id = ?`, me, toolID)
	}
	return err
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
