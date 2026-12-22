package groups

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/journal"
)

// ErrSuspended means the account's membership in this group is suspended.
var ErrSuspended = errors.New("your membership in this group is suspended")

// Suspend blocks one membership's access to this group (02Q, GRP-02) while
// keeping the person a member, with their records and settings untouched.
// Other groups are unaffected. A Group Admin cannot be suspended (remove their
// admin role first), and nobody can suspend themselves. until is optional.
func (s *Service) Suspend(ctx context.Context, actorAccountID, groupID, membershipID, reason string, until *time.Time, confirmed bool) error {
	if !confirmed {
		return ErrNotConfirmed
	}
	now := s.Now()
	if until != nil && !until.After(now) {
		return errors.New("the end of a suspension must be in the future")
	}
	return within(ctx, s.DB, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE groups SET id = id WHERE id = ?`, groupID); err != nil {
			return err
		}
		actor, err := adminOfAny(ctx, tx, actorAccountID, groupID, now)
		if err != nil {
			return err
		}
		var isAdmin bool
		err = tx.QueryRowContext(ctx, `SELECT is_group_admin FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, membershipID, groupID).Scan(&isAdmin)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if actor == membershipID || isAdmin {
			return ErrWrongState
		}
		var u any
		if until != nil {
			u = stamp(*until)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE memberships SET suspended_at = ?, suspended_by = ?, suspended_reason = ?, suspended_until = ? WHERE id = ?`,
			stamp(now), actor, strings.TrimSpace(reason), u, membershipID); err != nil {
			return err
		}
		_, err = journal.Append(ctx, tx, groupID, "membership.suspended", membershipID, now)
		return err
	})
}

// Reinstate lifts a suspension. History, records and the member's place in the
// group are exactly as they were.
func (s *Service) Reinstate(ctx context.Context, actorAccountID, groupID, membershipID string, confirmed bool) error {
	if !confirmed {
		return ErrNotConfirmed
	}
	now := s.Now()
	return within(ctx, s.DB, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE groups SET id = id WHERE id = ?`, groupID); err != nil {
			return err
		}
		if _, err := adminOfAny(ctx, tx, actorAccountID, groupID, now); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE memberships SET suspended_at = NULL, suspended_by = NULL, suspended_reason = NULL, suspended_until = NULL, awaiting_approval_at = NULL
			WHERE id = ? AND group_id = ? AND removed_at IS NULL AND suspended_at IS NOT NULL`, membershipID, groupID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		_, err = journal.Append(ctx, tx, groupID, "membership.reinstated", membershipID, now)
		return err
	})
}
