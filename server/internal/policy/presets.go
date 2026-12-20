package policy

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/ids"
)

// Preset errors.
var (
	ErrBadPresetName = errors.New("a preset needs a name")
	ErrNeverGranted  = errors.New("presets never grant manage_area or operate_device")
	ErrNameTaken     = errors.New("this group already has a preset with that name")
)

// GroupPreset is one of a group's editable presets.
type GroupPreset struct {
	ID     string
	Label  string
	Grants []Grant
}

// Grant is one (area, action) pair.
type Grant struct{ Area, Action string }

// Change adds or removes one grant in a preset.
type Change struct {
	Area, Action string
	Allowed      bool
}

// ensureSeeded copies the catalog's starting presets into a group the first
// time its policy is used. Must run inside a write transaction.
func (s *Service) ensureSeeded(ctx context.Context, tx *sql.Tx, groupID string) error {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM group_presets WHERE group_id = ?`, groupID).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	now := stamp(s.Now())
	for _, p := range s.Cat.Presets {
		if _, err := tx.ExecContext(ctx, `INSERT INTO group_presets (group_id, id, label, created_at) VALUES (?, ?, ?, ?)`, groupID, p.ID, p.Label, now); err != nil {
			return err
		}
		for area, list := range p.Grants {
			for _, a := range list {
				if _, err := tx.ExecContext(ctx, `INSERT INTO group_preset_grants (group_id, preset, area, action) VALUES (?, ?, ?, ?)`, groupID, p.ID, area, a); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (s *Service) validChanges(changes []Change) error {
	for _, c := range changes {
		if !s.Cat.HasGrant(c.Area, c.Action) {
			return ErrUnknownGrant
		}
		if c.Allowed && (c.Action == "manage_area" || c.Action == "operate_device") {
			return ErrNeverGranted
		}
	}
	return nil
}

func presetGrants(ctx context.Context, q queryer, groupID, presetID string) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT area, action FROM group_preset_grants WHERE group_id = ? AND preset = ?`, groupID, presetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var a, x string
		if err := rows.Scan(&a, &x); err != nil {
			return nil, err
		}
		out[Key(a, x)] = true
	}
	return out, rows.Err()
}

func (s *Service) presetExists(ctx context.Context, q queryer, groupID, id string) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM group_presets WHERE group_id = ? AND id = ?`, groupID, id).Scan(&n)
	return n > 0, err
}

// admin runs fn in a write transaction after checking the actor is an active
// Group Admin and the group's presets exist.
func (s *Service) admin(ctx context.Context, actorAccountID, groupID string, fn func(tx *sql.Tx, actor string) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE groups SET id = id WHERE id = ?`, groupID); err != nil {
		return err
	}
	actor, err := s.requireAdmin(ctx, tx, actorAccountID, groupID)
	if err != nil {
		return err
	}
	if err := s.ensureSeeded(ctx, tx, groupID); err != nil {
		return err
	}
	if err := fn(tx, actor); err != nil {
		return err
	}
	return tx.Commit()
}

// Presets lists the group's presets with their grants. Any active member may
// look, since people can see what a role means.
func (s *Service) Presets(ctx context.Context, accountID, groupID string) ([]GroupPreset, error) {
	if _, _, err := s.load(ctx, s.DB, ` AND m.account_id = ?`, groupID, accountID); err != nil {
		return nil, ErrNotFound
	}
	var out []GroupPreset
	err := s.withSeed(ctx, groupID, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT id, label FROM group_presets WHERE group_id = ? ORDER BY created_at, id`, groupID)
		if err != nil {
			return err
		}
		var list []GroupPreset
		for rows.Next() {
			var p GroupPreset
			if err := rows.Scan(&p.ID, &p.Label); err != nil {
				rows.Close()
				return err
			}
			list = append(list, p)
		}
		rows.Close()
		for _, p := range list {
			g, err := presetGrants(ctx, tx, groupID, p.ID)
			if err != nil {
				return err
			}
			for k := range g {
				i := strings.Index(k, "/")
				p.Grants = append(p.Grants, Grant{k[:i], k[i+1:]})
			}
			sort.Slice(p.Grants, func(i, j int) bool {
				if p.Grants[i].Area != p.Grants[j].Area {
					return p.Grants[i].Area < p.Grants[j].Area
				}
				return p.Grants[i].Action < p.Grants[j].Action
			})
			out = append(out, p)
		}
		return nil
	})
	return out, err
}

func (s *Service) withSeed(ctx context.Context, groupID string, fn func(tx *sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE groups SET id = id WHERE id = ?`, groupID); err != nil {
		return err
	}
	if err := s.ensureSeeded(ctx, tx, groupID); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// CreatePreset makes a new custom preset as a copy of an existing one with
// optional changes: the way to "save the edits as a new preset instead of
// changing the original" (03H).
func (s *Service) CreatePreset(ctx context.Context, actorAccountID, groupID, label, copyFrom string, changes []Change) (string, error) {
	label = strings.TrimSpace(label)
	if label == "" {
		return "", ErrBadPresetName
	}
	if err := s.validChanges(changes); err != nil {
		return "", err
	}
	id := ids.New("pst", s.Now())
	err := s.admin(ctx, actorAccountID, groupID, func(tx *sql.Tx, _ string) error {
		if ok, err := s.presetExists(ctx, tx, groupID, copyFrom); err != nil || !ok {
			if err != nil {
				return err
			}
			return ErrUnknownPreset
		}
		var taken int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM group_presets WHERE group_id = ? AND lower(label) = lower(?)`, groupID, label).Scan(&taken); err != nil {
			return err
		}
		if taken > 0 {
			return ErrNameTaken
		}
		g, err := presetGrants(ctx, tx, groupID, copyFrom)
		if err != nil {
			return err
		}
		for _, c := range changes {
			if c.Allowed {
				g[Key(c.Area, c.Action)] = true
			} else {
				delete(g, Key(c.Area, c.Action))
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO group_presets (group_id, id, label, created_at) VALUES (?, ?, ?, ?)`, groupID, id, label, stamp(s.Now())); err != nil {
			return err
		}
		for k := range g {
			i := strings.Index(k, "/")
			if _, err := tx.ExecContext(ctx, `INSERT INTO group_preset_grants (group_id, preset, area, action) VALUES (?, ?, ?, ?)`, groupID, id, k[:i], k[i+1:]); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

// Impact is one member's change from a preset edit.
type Impact struct {
	MembershipID, DisplayName, Area, Action string
	// Effect is "gains", "loses", "kept_by_override" (an explicit Allow or
	// Deny keeps the old result, 03H) or "no_change".
	Effect string
}

// PreviewPresetChange shows, before anything is applied, which members and
// permissions an edit would affect. Members with an explicit override are
// listed as kept, never silently changed.
func (s *Service) PreviewPresetChange(ctx context.Context, actorAccountID, groupID, presetID string, changes []Change) ([]Impact, error) {
	if err := s.validChanges(changes); err != nil {
		return nil, err
	}
	var out []Impact
	err := s.admin(ctx, actorAccountID, groupID, func(tx *sql.Tx, _ string) error {
		if ok, err := s.presetExists(ctx, tx, groupID, presetID); err != nil || !ok {
			if err != nil {
				return err
			}
			return ErrUnknownPreset
		}
		old, err := presetGrants(ctx, tx, groupID, presetID)
		if err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT id, display_name FROM memberships WHERE group_id = ? AND preset = ? AND removed_at IS NULL ORDER BY created_at, id`, groupID, presetID)
		if err != nil {
			return err
		}
		type mem struct{ id, name string }
		var members []mem
		for rows.Next() {
			var m mem
			if err := rows.Scan(&m.id, &m.name); err != nil {
				rows.Close()
				return err
			}
			members = append(members, m)
		}
		rows.Close()
		for _, m := range members {
			ov := map[string]string{}
			orows, err := tx.QueryContext(ctx, `SELECT area, action, state FROM member_overrides WHERE membership_id = ?`, m.id)
			if err != nil {
				return err
			}
			for orows.Next() {
				var a, x, st string
				if err := orows.Scan(&a, &x, &st); err != nil {
					orows.Close()
					return err
				}
				ov[Key(a, x)] = st
			}
			orows.Close()
			for _, c := range changes {
				k := Key(c.Area, c.Action)
				if old[k] == c.Allowed {
					continue
				}
				effect := "loses"
				if c.Allowed {
					effect = "gains"
				}
				if ov[k] != "" {
					effect = "kept_by_override"
				}
				out = append(out, Impact{m.id, m.name, c.Area, c.Action, effect})
			}
		}
		return nil
	})
	return out, err
}

// UpdatePreset edits a preset in place. Members following it inherit the new
// values; explicit overrides are untouched even when they now match the preset
// (03H).
func (s *Service) UpdatePreset(ctx context.Context, actorAccountID, groupID, presetID string, changes []Change) error {
	if err := s.validChanges(changes); err != nil {
		return err
	}
	return s.admin(ctx, actorAccountID, groupID, func(tx *sql.Tx, _ string) error {
		if ok, err := s.presetExists(ctx, tx, groupID, presetID); err != nil || !ok {
			if err != nil {
				return err
			}
			return ErrUnknownPreset
		}
		for _, c := range changes {
			var err error
			if c.Allowed {
				_, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO group_preset_grants (group_id, preset, area, action) VALUES (?, ?, ?, ?)`, groupID, presetID, c.Area, c.Action)
			} else {
				_, err = tx.ExecContext(ctx, `DELETE FROM group_preset_grants WHERE group_id = ? AND preset = ? AND area = ? AND action = ?`, groupID, presetID, c.Area, c.Action)
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// ResetOverrides sets selected grants (or all, when none are named) back to
// Inherit for one member, leaving their other overrides intact (03H).
func (s *Service) ResetOverrides(ctx context.Context, actorAccountID, groupID, membershipID string, only []Grant) error {
	return s.admin(ctx, actorAccountID, groupID, func(tx *sql.Tx, _ string) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, membershipID, groupID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		if len(only) == 0 {
			_, err := tx.ExecContext(ctx, `DELETE FROM member_overrides WHERE membership_id = ?`, membershipID)
			return err
		}
		for _, g := range only {
			if !s.Cat.HasGrant(g.Area, g.Action) {
				return fmt.Errorf("%w", ErrUnknownGrant)
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM member_overrides WHERE membership_id = ? AND area = ? AND action = ?`, membershipID, g.Area, g.Action); err != nil {
				return err
			}
		}
		return nil
	})
}
