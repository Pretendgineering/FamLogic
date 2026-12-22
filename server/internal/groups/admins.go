package groups

import (
	"context"
	"database/sql"
	"errors"

	"github.com/pretendgineering/famlogic/server/internal/ids"
)

// ErrNotConfirmed means an appointment or removal was sent without the
// confirmation 03B asks for.
var ErrNotConfirmed = errors.New("confirm the change first")

// Member is one active member of a group, as other members see them.
type Member struct {
	MembershipID     string
	DisplayName      string
	IsGroupAdmin     bool
	Suspended        bool
	Preset           string // shown to Group Admins only
	AwaitingApproval bool   // shown to Group Admins only
}

// Members lists a group's active members. Only an active member may ask; a
// non-member gets ErrNotFound, as for a group that doesn't exist.
func (s *Service) Members(ctx context.Context, accountID, groupID string) ([]Member, error) {
	me, err := s.Switch(ctx, accountID, groupID)
	if err != nil {
		return nil, err
	}
	if me.Suspended {
		return nil, ErrSuspended
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, display_name, is_group_admin,
		(suspended_at IS NOT NULL AND (suspended_until IS NULL OR suspended_until > ?)), preset, awaiting_approval_at IS NOT NULL
		FROM memberships WHERE group_id = ? AND removed_at IS NULL ORDER BY created_at, id`, stamp(s.Now()), groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Member{}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.MembershipID, &m.DisplayName, &m.IsGroupAdmin, &m.Suspended, &m.Preset, &m.AwaitingApproval); err != nil {
			return nil, err
		}
		if !me.IsGroupAdmin && m.AwaitingApproval {
			continue // someone waiting to be approved is not yet a member to others
		}
		if !me.IsGroupAdmin {
			m.Suspended = false // only Group Admins see who is suspended
			m.Preset = ""
			m.AwaitingApproval = false
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SetAdmin appoints or removes a Group Admin. Any active Group Admin may, all
// are equal, and a group is never left without one (even under racing
// changes). Each change is logged with who made it.
func (s *Service) SetAdmin(ctx context.Context, actorAccountID, groupID, membershipID string, admin, confirmed bool) (Member, error) {
	if !confirmed {
		return Member{}, ErrNotConfirmed
	}
	now := s.Now()
	var out Member
	err := within(ctx, s.DB, func(tx *sql.Tx) error {
		// Start with a write so racing changes take turns.
		if _, err := tx.ExecContext(ctx, `UPDATE groups SET id = id WHERE id = ?`, groupID); err != nil {
			return err
		}
		actor, err := s.adminMembership(ctx, tx, actorAccountID, groupID)
		if err != nil {
			return err
		}
		v := 0
		if admin {
			v = 1
		}
		res, err := tx.ExecContext(ctx, `UPDATE memberships SET is_group_admin = ? WHERE id = ? AND group_id = ? AND removed_at IS NULL`, v, membershipID, groupID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		if err := checkGroupFloor(ctx, tx, membershipID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO admin_appointments (id, group_id, membership_id, appointed, by_membership, at) VALUES (?, ?, ?, ?, ?, ?)`,
			ids.New("apt", now), groupID, membershipID, v, actor, stamp(now)); err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, `SELECT id, display_name, is_group_admin FROM memberships WHERE id = ?`, membershipID).
			Scan(&out.MembershipID, &out.DisplayName, &out.IsGroupAdmin)
	})
	return out, err
}
