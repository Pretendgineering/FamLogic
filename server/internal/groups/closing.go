package groups

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// DefaultRecoveryPeriod is how long a deleted group can be restored (06A).
const DefaultRecoveryPeriod = 30 * 24 * time.Hour

// Closing errors.
var (
	// ErrNeedsSecondAdmin: the admin who asked for deletion cannot also approve it.
	ErrNeedsSecondAdmin = errors.New("a second Group Admin must approve this deletion")
	ErrWrongState       = errors.New("the group is not in a state that allows that")
)

func (s *Service) recovery() time.Duration {
	if s.RecoveryPeriod > 0 {
		return s.RecoveryPeriod
	}
	return DefaultRecoveryPeriod
}

// adminOfAny finds the account's Group Admin membership whatever the group's
// state, so admins can still reactivate, cancel or restore.
func adminOfAny(ctx context.Context, q DBTX, accountID, groupID string, now time.Time) (string, error) {
	var id string
	err := q.QueryRowContext(ctx, `SELECT id FROM memberships WHERE account_id = ? AND group_id = ? AND removed_at IS NULL AND is_group_admin = 1
		AND NOT (suspended_at IS NOT NULL AND (suspended_until IS NULL OR suspended_until > ?))`,
		accountID, groupID, stamp(now)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotAllowed
	}
	return id, err
}

type groupState struct {
	archived, requested, deleted sql.NullString
	requestedBy                  sql.NullString
}

func (s *Service) change(ctx context.Context, accountID, groupID string, confirmed bool, fn func(tx *sql.Tx, st groupState, actor string, now time.Time) error) error {
	if !confirmed {
		return ErrNotConfirmed
	}
	now := s.Now()
	return within(ctx, s.DB, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE groups SET id = id WHERE id = ?`, groupID); err != nil {
			return err
		}
		actor, err := adminOfAny(ctx, tx, accountID, groupID, now)
		if err != nil {
			return err
		}
		var st groupState
		if err := tx.QueryRowContext(ctx, `SELECT archived_at, deletion_requested_at, deleted_at, deletion_requested_by FROM groups WHERE id = ?`, groupID).
			Scan(&st.archived, &st.requested, &st.deleted, &st.requestedBy); err != nil {
			return err
		}
		if st.deleted.Valid {
			if t, _ := time.Parse(time.RFC3339Nano, st.deleted.String); !now.Before(t.Add(s.recovery())) {
				return ErrNotAllowed // past recovery: nothing can be done
			}
		}
		return fn(tx, st, actor, now)
	})
}

// Archive hides the group from normal use but keeps everything readable.
func (s *Service) Archive(ctx context.Context, accountID, groupID string, confirmed bool) error {
	return s.change(ctx, accountID, groupID, confirmed, func(tx *sql.Tx, st groupState, _ string, now time.Time) error {
		if st.deleted.Valid || st.requested.Valid || st.archived.Valid {
			return ErrWrongState
		}
		_, err := tx.ExecContext(ctx, `UPDATE groups SET archived_at = ? WHERE id = ?`, stamp(now), groupID)
		return err
	})
}

// Reactivate returns an archived group to active use.
func (s *Service) Reactivate(ctx context.Context, accountID, groupID string, confirmed bool) error {
	return s.change(ctx, accountID, groupID, confirmed, func(tx *sql.Tx, st groupState, _ string, _ time.Time) error {
		if !st.archived.Valid || st.deleted.Valid || st.requested.Valid {
			return ErrWrongState
		}
		_, err := tx.ExecContext(ctx, `UPDATE groups SET archived_at = NULL WHERE id = ?`, groupID)
		return err
	})
}

// RequestDeletion starts deletion. A group with one Group Admin is deleted at
// once (the recovery period starts); with several, a second admin must approve.
func (s *Service) RequestDeletion(ctx context.Context, accountID, groupID string, confirmed bool) error {
	return s.change(ctx, accountID, groupID, confirmed, func(tx *sql.Tx, st groupState, actor string, now time.Time) error {
		if st.deleted.Valid || st.requested.Valid {
			return ErrWrongState
		}
		var admins int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE group_id = ? AND is_group_admin = 1 AND removed_at IS NULL`, groupID).Scan(&admins); err != nil {
			return err
		}
		if admins <= 1 {
			_, err := tx.ExecContext(ctx, `UPDATE groups SET deletion_requested_at = ?, deletion_requested_by = ?, deleted_at = ? WHERE id = ?`, stamp(now), actor, stamp(now), groupID)
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE groups SET deletion_requested_at = ?, deletion_requested_by = ? WHERE id = ?`, stamp(now), actor, groupID)
		return err
	})
}

// ApproveDeletion is the second Group Admin's approval; the one who asked
// cannot give it.
func (s *Service) ApproveDeletion(ctx context.Context, accountID, groupID string, confirmed bool) error {
	return s.change(ctx, accountID, groupID, confirmed, func(tx *sql.Tx, st groupState, actor string, now time.Time) error {
		if !st.requested.Valid || st.deleted.Valid {
			return ErrWrongState
		}
		if st.requestedBy.String == actor {
			return ErrNeedsSecondAdmin
		}
		_, err := tx.ExecContext(ctx, `UPDATE groups SET deleted_at = ? WHERE id = ?`, stamp(now), groupID)
		return err
	})
}

// CancelDeletion withdraws a pending request, or restores a deleted group
// that is still inside its recovery period.
func (s *Service) CancelDeletion(ctx context.Context, accountID, groupID string, confirmed bool) error {
	return s.change(ctx, accountID, groupID, confirmed, func(tx *sql.Tx, st groupState, _ string, _ time.Time) error {
		if !st.requested.Valid && !st.deleted.Valid {
			return ErrWrongState
		}
		_, err := tx.ExecContext(ctx, `UPDATE groups SET deletion_requested_at = NULL, deletion_requested_by = NULL, deleted_at = NULL WHERE id = ?`, groupID)
		return err
	})
}

// PurgeExpired permanently removes groups whose recovery period has passed:
// the group, its memberships, invitations, appointment log, journal and keys.
// Accounts are never deleted. Returns how many groups were purged.
func (s *Service) PurgeExpired(ctx context.Context) (int, error) {
	cutoff := stamp(s.Now().Add(-s.recovery()))
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM groups WHERE deleted_at IS NOT NULL AND deleted_at <= ?`, cutoff)
	if err != nil {
		return 0, err
	}
	var gone []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		gone = append(gone, id)
	}
	rows.Close()
	for _, id := range gone {
		err := within(ctx, s.DB, func(tx *sql.Tx) error {
			for _, q := range []string{
				`DELETE FROM admin_appointments WHERE group_id = ?`,
				`DELETE FROM invitations WHERE group_id = ?`,
				`DELETE FROM journal WHERE group_id = ?`,
				`DELETE FROM journal_heads WHERE group_id = ?`,
				`DELETE FROM data_keys WHERE group_id = ?`,
				`DELETE FROM group_keys WHERE group_id = ?`,
				`UPDATE groups SET deletion_requested_by = NULL WHERE id = ?`,
				`DELETE FROM memberships WHERE group_id = ?`,
				`DELETE FROM groups WHERE id = ?`,
			} {
				if _, err := tx.ExecContext(ctx, q, id); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return 0, err
		}
	}
	return len(gone), nil
}
