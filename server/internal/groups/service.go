package groups

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// ErrNotAllowed means the account lacks the permission for this action.
var ErrNotAllowed = errors.New("not allowed")

// Service is the group workspace's server side (core.groups).
type Service struct {
	DB  *sql.DB
	Now func() time.Time
	// RecoveryPeriod is how long a deleted group can be restored; zero means
	// the 30-day default.
	RecoveryPeriod time.Duration
}

func NewService(db *sql.DB, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{DB: db, Now: now}
}

// Summary is one of my memberships, with its group.
type Summary struct {
	GroupID      string
	GroupName    string
	MembershipID string
	DisplayName  string
	IsGroupAdmin bool
	Archived     bool
	// DeletionState is "", "requested" (waiting for a second admin) or
	// "recovering" (deleted, still restorable).
	DeletionState string
	// Suspended is true while an admin has suspended this membership.
	Suspended bool
}

// Create makes a group for an account that holds "create groups", and makes
// that account its first Group Admin (no special owner role, spec 02A).
func (s *Service) Create(ctx context.Context, accountID, groupName, displayName string) (Summary, error) {
	groupName = strings.TrimSpace(groupName)
	displayName = strings.TrimSpace(displayName)
	if groupName == "" || displayName == "" {
		return Summary{}, errors.New("a group needs a name, and you need a display name in it")
	}
	now := s.Now()
	var out Summary
	err := within(ctx, s.DB, func(tx *sql.Tx) error {
		// Starts with a write so a concurrent permission change is seen.
		res, err := tx.ExecContext(ctx, `UPDATE accounts SET id = id WHERE id = ? AND disabled_at IS NULL AND can_create_groups = 1`, accountID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotAllowed
		}
		g, err := CreateGroup(ctx, tx, groupName, now)
		if err != nil {
			return err
		}
		m, err := AddMembership(ctx, tx, g.ID, accountID, displayName, true, now)
		if err != nil {
			return err
		}
		out = Summary{GroupID: g.ID, GroupName: g.Name, MembershipID: m.ID, DisplayName: m.DisplayName, IsGroupAdmin: true}
		return nil
	})
	return out, err
}

const summarySQL = `SELECT g.id, g.name, m.id, m.display_name, m.is_group_admin, g.archived_at IS NOT NULL,
	CASE WHEN g.deleted_at IS NOT NULL THEN 'recovering' WHEN g.deletion_requested_at IS NOT NULL THEN 'requested' ELSE '' END,
	(m.suspended_at IS NOT NULL AND (m.suspended_until IS NULL OR m.suspended_until > ?))
	FROM memberships m JOIN groups g ON g.id = m.group_id
	WHERE m.account_id = ? AND m.removed_at IS NULL`

// List returns the groups an account is an active member of.
func (s *Service) List(ctx context.Context, accountID string) ([]Summary, error) {
	rows, err := s.DB.QueryContext(ctx, summarySQL+` ORDER BY g.created_at, g.id`, stamp(s.Now()), accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Summary{}
	for rows.Next() {
		var x Summary
		if err := rows.Scan(&x.GroupID, &x.GroupName, &x.MembershipID, &x.DisplayName, &x.IsGroupAdmin, &x.Archived, &x.DeletionState, &x.Suspended); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// Switch loads one membership's permissions for the active group. It refuses a
// group the account is not an active member of, with the same answer as a
// group that doesn't exist.
func (s *Service) Switch(ctx context.Context, accountID, groupID string) (Summary, error) {
	var x Summary
	err := s.DB.QueryRowContext(ctx, summarySQL+` AND g.id = ?`, stamp(s.Now()), accountID, groupID).
		Scan(&x.GroupID, &x.GroupName, &x.MembershipID, &x.DisplayName, &x.IsGroupAdmin, &x.Archived, &x.DeletionState, &x.Suspended)
	if errors.Is(err, sql.ErrNoRows) {
		return Summary{}, ErrNotFound
	}
	return x, err
}

// SetCanCreateGroups changes the 03A account permission (server admins only,
// enforced by the caller).
func (s *Service) SetCanCreateGroups(ctx context.Context, accountID string, allowed bool) error {
	v := 0
	if allowed {
		v = 1
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE accounts SET can_create_groups = ? WHERE id = ?`, v, accountID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
