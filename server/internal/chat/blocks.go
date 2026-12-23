package chat

import (
	"context"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Block hides one person from me in Chat. They are not told. Blocking is mine alone: it is not a report, it
// removes nobody from a conversation, and a guardian reading a supervised interval still reads everything.
func (s *Service) Block(ctx context.Context, a records.Actor, who string, block bool) error {
	if err := s.need(ctx, a, "interact"); err != nil {
		return err
	}
	me, err := s.me(ctx, a)
	if err != nil {
		return err
	}
	w, err := s.member(ctx, a.GroupID, who)
	if err != nil || w.removed != "" || w.id == me.id {
		return ErrBad
	}
	if !block {
		_, err := s.DB.ExecContext(ctx, `DELETE FROM chat_blocks WHERE group_id = ? AND membership_id = ? AND blocked_id = ?`, a.GroupID, me.id, w.id)
		return err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO chat_blocks (group_id, membership_id, blocked_id, created_at) VALUES (?, ?, ?, ?)`, a.GroupID, me.id, w.id, stamp(s.now()))
	return err
}

// Blocked lists the people I have blocked, by membership id.
func (s *Service) Blocked(ctx context.Context, a records.Actor) ([]Person, error) {
	if err := s.need(ctx, a, "view"); err != nil {
		return nil, err
	}
	me, err := s.me(ctx, a)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT b.blocked_id, COALESCE(x.display_name, '') FROM chat_blocks b LEFT JOIN memberships x ON x.id = b.blocked_id
		WHERE b.group_id = ? AND b.membership_id = ? ORDER BY x.display_name, b.blocked_id`, a.GroupID, me.id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Person{}
	for rows.Next() {
		var p Person
		if err := rows.Scan(&p.MembershipID, &p.Name); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// blockedEither reports whether either person has blocked the other.
func (s *Service) blockedEither(ctx context.Context, group, a, b string) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM chat_blocks WHERE group_id = ? AND ((membership_id = ? AND blocked_id = ?) OR (membership_id = ? AND blocked_id = ?))`, group, a, b, b, a).Scan(&n)
	return n > 0, err
}

// blockedSet is everyone I have blocked.
func (s *Service) blockedSet(ctx context.Context, group, me string) (map[string]bool, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT blocked_id FROM chat_blocks WHERE group_id = ? AND membership_id = ?`, group, me)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}
