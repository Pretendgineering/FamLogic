package policy

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Errors the API maps to statuses.
var (
	ErrNotAllowed    = errors.New("only a Group Admin can change permissions")
	ErrNotFound      = errors.New("not found")
	ErrUnknownGrant  = errors.New("that action does not exist in that area")
	ErrUnknownPreset = errors.New("no such preset")
	ErrBadState      = errors.New("state must be inherit, allow or deny")
)

// Service reads and changes memberships' presets and overrides.
type Service struct {
	DB  *sql.DB
	Cat *Catalog
	Now func() time.Time
}

func NewService(db *sql.DB, cat *Catalog, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{DB: db, Cat: cat, Now: now}
}

// Catalog returns the loaded catalog.
func (s *Service) Catalog() *Catalog { return s.Cat }

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

const memberSQL = `SELECT m.id, m.preset, m.is_group_admin,
	(m.suspended_at IS NOT NULL AND (m.suspended_until IS NULL OR m.suspended_until > ?))
	FROM memberships m JOIN groups g ON g.id = m.group_id
	WHERE m.group_id = ? AND m.removed_at IS NULL`

func (s *Service) load(ctx context.Context, q queryer, where string, args ...any) (string, Member, error) {
	var id string
	m := Member{Overrides: map[string]string{}}
	a := append([]any{stamp(s.Now())}, args...)
	err := q.QueryRowContext(ctx, memberSQL+where, a...).Scan(&id, &m.Preset, &m.IsGroupAdmin, &m.Suspended)
	if errors.Is(err, sql.ErrNoRows) {
		return "", Member{}, ErrNotFound
	}
	if err != nil {
		return "", Member{}, err
	}
	rows, err := q.QueryContext(ctx, `SELECT area, action, state FROM member_overrides WHERE membership_id = ?`, id)
	if err != nil {
		return "", Member{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var area, action, state string
		if err := rows.Scan(&area, &action, &state); err != nil {
			return "", Member{}, err
		}
		m.Overrides[Key(area, action)] = state
	}
	return id, m, rows.Err()
}

// Check is policy.Decide for an account in a group. A person who is not an
// active member of the group is denied, with the same answer as any other
// denial.
func (s *Service) Check(ctx context.Context, accountID, groupID, area, action string) (Decision, error) {
	_, m, err := s.load(ctx, s.DB, ` AND m.account_id = ?`, groupID, accountID)
	if errors.Is(err, ErrNotFound) {
		return Decision{false, SourceNone}, nil
	}
	if err != nil {
		return Decision{}, err
	}
	return s.Cat.Decide(m, area, action), nil
}

// requireAdmin returns the acting admin's membership id.
func (s *Service) requireAdmin(ctx context.Context, q queryer, accountID, groupID string) (string, error) {
	id, m, err := s.load(ctx, q, ` AND m.account_id = ?`, groupID, accountID)
	if errors.Is(err, ErrNotFound) || (err == nil && (!m.IsGroupAdmin || m.Suspended)) {
		return "", ErrNotAllowed
	}
	return id, err
}

// SetPreset moves a membership to another preset. Overrides stay as they are
// (03H). Only an active Group Admin may.
func (s *Service) SetPreset(ctx context.Context, actorAccountID, groupID, membershipID, preset string) error {
	if !s.Cat.HasPreset(preset) {
		return ErrUnknownPreset
	}
	if _, err := s.requireAdmin(ctx, s.DB, actorAccountID, groupID); err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE memberships SET preset = ? WHERE id = ? AND group_id = ? AND removed_at IS NULL`, preset, membershipID, groupID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetOverride sets one member's Inherit, Allow or Deny for one grant. A Group
// Admin can only hand out grants they hold themselves, and nothing here
// confers or removes Group Admin authority (03I): appointments are separate.
func (s *Service) SetOverride(ctx context.Context, actorAccountID, groupID, membershipID, area, action, state string) error {
	if !s.Cat.HasGrant(area, action) {
		return ErrUnknownGrant
	}
	if state != Inherit && state != Allow && state != Deny {
		return ErrBadState
	}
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
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, membershipID, groupID).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return ErrNotFound
	}
	if state == Inherit {
		_, err = tx.ExecContext(ctx, `DELETE FROM member_overrides WHERE membership_id = ? AND area = ? AND action = ?`, membershipID, area, action)
	} else {
		_, err = tx.ExecContext(ctx, `INSERT INTO member_overrides (membership_id, area, action, state, set_by, set_at) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (membership_id, area, action) DO UPDATE SET state = excluded.state, set_by = excluded.set_by, set_at = excluded.set_at`,
			membershipID, area, action, state, actor, stamp(s.Now()))
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// Entry is one row of the effective-permissions preview.
type Entry struct {
	Area, Action string
	Allowed      bool
	Source       string
}

// Effective lists every grant for one membership with the rule behind it. A
// member may see their own; a Group Admin may see anyone's in the group.
func (s *Service) Effective(ctx context.Context, requesterAccountID, groupID, membershipID string) ([]Entry, error) {
	_, me, err := s.load(ctx, s.DB, ` AND m.account_id = ?`, groupID, requesterAccountID)
	if err != nil {
		return nil, ErrNotFound
	}
	meID, _, _ := s.load(ctx, s.DB, ` AND m.account_id = ?`, groupID, requesterAccountID)
	if meID != membershipID && (!me.IsGroupAdmin || me.Suspended) {
		return nil, ErrNotFound
	}
	_, target, err := s.load(ctx, s.DB, ` AND m.id = ?`, groupID, membershipID)
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, g := range s.Cat.Grants() {
		d := s.Cat.Decide(target, g[0], g[1])
		out = append(out, Entry{g[0], g[1], d.Allowed, d.Source})
	}
	return out, nil
}
