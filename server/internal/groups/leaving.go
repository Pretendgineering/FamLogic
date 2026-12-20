package groups

import (
	"context"
	"database/sql"
	"errors"

	"github.com/pretendgineering/famlogic/server/internal/journal"
)

// ErrCannotRemoveSelf points a Group Admin at Leave instead of Remove.
var ErrCannotRemoveSelf = errors.New("use leave to remove yourself")

// Leave ends the account's own membership. The last Group Admin cannot leave
// until a replacement is appointed, unless the group is being deleted (03B).
func (s *Service) Leave(ctx context.Context, accountID, groupID string) error {
	return s.endMembership(ctx, groupID, func(tx *sql.Tx) (string, error) {
		var id string
		err := tx.QueryRowContext(ctx, `SELECT id FROM memberships WHERE account_id = ? AND group_id = ? AND removed_at IS NULL`, accountID, groupID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrNotFound
		}
		return id, err
	})
}

// Remove ends another member's membership. Only an active Group Admin may; the
// group keeps at least one Group Admin.
func (s *Service) Remove(ctx context.Context, actorAccountID, groupID, membershipID string) error {
	now := s.Now()
	return s.endMembership(ctx, groupID, func(tx *sql.Tx) (string, error) {
		actor, err := adminOfAny(ctx, tx, actorAccountID, groupID, now)
		if err != nil {
			return "", err
		}
		if actor == membershipID {
			return "", ErrCannotRemoveSelf
		}
		var id string
		err = tx.QueryRowContext(ctx, `SELECT id FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, membershipID, groupID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrNotFound
		}
		return id, err
	})
}

func (s *Service) endMembership(ctx context.Context, groupID string, pick func(tx *sql.Tx) (string, error)) error {
	now := s.Now()
	return within(ctx, s.DB, func(tx *sql.Tx) error {
		// Start with a write so racing departures take turns.
		if _, err := tx.ExecContext(ctx, `UPDATE groups SET id = id WHERE id = ?`, groupID); err != nil {
			return err
		}
		mem, err := pick(tx)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE memberships SET removed_at = ? WHERE id = ?`, stamp(now), mem); err != nil {
			return err
		}
		if err := s.keepAnAdmin(ctx, tx, groupID); err != nil {
			return err
		}
		// Readers see the departure and drop open previews and subscriptions.
		_, err = journal.Append(ctx, tx, groupID, "membership.removed", mem, now)
		return err
	})
}

// keepAnAdmin enforces the floor, except for a group that is being deleted.
func (s *Service) keepAnAdmin(ctx context.Context, tx *sql.Tx, groupID string) error {
	var left int
	var deleting bool
	if err := tx.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM memberships m JOIN accounts a ON a.id = m.account_id
		 WHERE m.group_id = g.id AND m.is_group_admin = 1 AND m.removed_at IS NULL AND a.disabled_at IS NULL),
		g.deletion_requested_at IS NOT NULL OR g.deleted_at IS NOT NULL
		FROM groups g WHERE g.id = ?`, groupID).Scan(&left, &deleting); err != nil {
		return err
	}
	if left == 0 && !deleting {
		return ErrLastGroupAdmin
	}
	return nil
}
