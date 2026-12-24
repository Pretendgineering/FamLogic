package chat

import (
	"context"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/ids"
)

// ensureDefaults starts Chat Supervision for members who hold the "supervised" grant (by default Younger Child,
// spec 02B) and have never been supervised in this group. Every Group Admin who may supervise becomes a guardian,
// supervision covers only messages sent from this moment (02C), and everyone in the supervised person's
// conversations is told who can read and that it began now. A guardian who switched it off, or an earlier interval,
// is never restarted: this only fills a gap, it never overrides a decision. Groups whose preset does not hold the
// grant, and Group Admins, are untouched.
func (s *Service) ensureDefaults(ctx context.Context, group string) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT m.id FROM memberships m WHERE m.group_id = ? AND m.removed_at IS NULL AND m.is_group_admin = 0
		AND NOT EXISTS (SELECT 1 FROM chat_supervision v WHERE v.group_id = m.group_id AND v.supervised = m.id)`, group)
	if err != nil {
		return err
	}
	var candidates []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		candidates = append(candidates, id)
	}
	rows.Close()
	if len(candidates) == 0 {
		return nil
	}
	var guardians []member
	arows, err := s.DB.QueryContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND removed_at IS NULL AND is_group_admin = 1 ORDER BY display_name, id`, group)
	if err != nil {
		return err
	}
	var adminIDs []string
	for arows.Next() {
		var id string
		if err := arows.Scan(&id); err != nil {
			arows.Close()
			return err
		}
		adminIDs = append(adminIDs, id)
	}
	arows.Close()
	for _, id := range adminIDs {
		g, err := s.member(ctx, group, id)
		if err != nil {
			return err
		}
		if ok, err := s.authority(ctx, group, g); err != nil {
			return err
		} else if ok {
			guardians = append(guardians, g)
		}
	}
	if len(guardians) == 0 {
		return nil // nobody is authorised to supervise, so nothing starts and nobody is told it has
	}
	names := make([]string, 0, len(guardians))
	for _, g := range guardians {
		names = append(names, g.name)
	}
	who := strings.Join(names[:len(names)-1], ", ")
	if who != "" {
		who += " and "
	}
	who += names[len(names)-1]
	for _, id := range candidates {
		sm, err := s.member(ctx, group, id)
		if err != nil {
			return err
		}
		if ok, err := s.can(ctx, sm.account, group, "supervised"); err != nil {
			return err
		} else if !ok {
			continue
		}
		now := stamp(s.now())
		for _, g := range guardians {
			if _, err := s.DB.ExecContext(ctx, `INSERT INTO chat_supervision (id, group_id, supervised, guardian, start_at) VALUES (?, ?, ?, ?, ?)`, ids.New("sup", s.now()), group, sm.id, g.id, now); err != nil {
				return err
			}
		}
		if err := s.notice(ctx, group, "Chat Supervision is on for "+sm.name+", as it is by default for this role. "+who+" can read messages and polls sent from now on, not earlier ones.", sm); err != nil {
			return err
		}
	}
	return nil
}
