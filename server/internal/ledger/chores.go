package ledger

import (
	"context"
	"database/sql"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Chores for bills (S28, spec 06AV, IDEA-180). A bill can ask for a chore a few days before each due date. The
// chore is an ordinary task: completing it never marks the bill paid, because payment is confirmed on the bill,
// and FamLogic never pays anything. When the due date is paid or skipped on the bill, its chore is closed.
// A personal bill's chore is private to its owner. A family bill's chore is for the people the bill names, and
// only people who may see the family's bills can be named, so a task never carries a bill to someone who
// could not open it. The chore is titled "Pay <bill name>" and carries no amount.
type TaskMaker interface {
	// MakeTask makes a task as the member and returns its id. With no assignees it is private to the member.
	MakeTask(ctx context.Context, group, asMembership, title, due string, assignees []string, changeID string) (string, error)
	// CloseTask completes a task as the member. A task that is gone or already done is not an error.
	CloseTask(ctx context.Context, group, asMembership, taskID string) error
}

type choreMember struct{ group, account, membership string }

func (s *Service) members(ctx context.Context, now time.Time) ([]choreMember, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT g.id, m.account_id, m.id FROM groups g JOIN memberships m ON m.group_id = g.id
		WHERE g.archived_at IS NULL AND m.removed_at IS NULL
		AND NOT (m.suspended_at IS NOT NULL AND (m.suspended_until IS NULL OR m.suspended_until > ?))
		ORDER BY g.id, m.id`, now.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []choreMember
	for rows.Next() {
		var m choreMember
		if err := rows.Scan(&m.group, &m.account, &m.membership); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SweepChores makes the chores that are due and closes those whose due date is settled. A bill is handled
// as the person who made it, reading only what that person may read, so nothing is read across people.
func (s *Service) SweepChores(ctx context.Context, now time.Time) (int, error) {
	if s.DB == nil || s.Tasks == nil {
		return 0, nil
	}
	ms, err := s.members(ctx, now)
	if err != nil {
		return 0, err
	}
	today := time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day(), 0, 0, 0, 0, time.UTC)
	made := 0
	for _, m := range ms {
		if s.Enabled != nil {
			if on, err := s.Enabled(ctx, m.group, Tool); err != nil || !on {
				continue
			}
		}
		a := records.Actor{AccountID: m.account, GroupID: m.group}
		sn, err := s.load(ctx, a)
		if err != nil {
			continue
		}
		for id, r := range sn.bills {
			if r.CreatedBy != m.membership {
				continue
			}
			b := billOf(r)
			if b.Archived {
				continue
			}
			hi := today.AddDate(0, 0, b.ChoreLead)
			occs, err := s.occurrencesFrom(sn, today.AddDate(0, 0, -30), hi, id)
			if err != nil {
				continue
			}
			for _, o := range occs {
				open := o.Status != StPaid && o.Status != StSkipped
				d, ok := day(o.Date)
				if !ok {
					continue
				}
				task, have, err := s.choreOf(ctx, id, o.Date)
				if err != nil {
					return made, err
				}
				switch {
				case have && !open:
					if err := s.closeChore(ctx, m, id, o.Date, task, now); err != nil {
						return made, err
					}
				case !have && open && b.ChoreLead > 0 && !d.Before(today) && !d.After(hi):
					assignees := s.viewers(ctx, m.group, b.ChoreAssignees)
					tid, err := s.Tasks.MakeTask(ctx, m.group, m.membership, "Pay "+b.Name, o.Date+"T09:00:00Z", assignees, "bill-chore:"+id+":"+o.Date)
					if err != nil {
						return made, err
					}
					if _, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO bill_chores (bill_id, occurrence, task_id, group_id, made_by, made_at) VALUES (?, ?, ?, ?, ?, ?)`,
						id, o.Date, tid, m.group, m.membership, now.UTC().Format(time.RFC3339Nano)); err != nil {
						return made, err
					}
					made++
				}
			}
		}
	}
	return made, nil
}

// viewers keeps the named people who are still in the group and may see the family's bills. A personal bill
// names nobody, so its chore stays private.
func (s *Service) viewers(ctx context.Context, group string, named []string) []string {
	if !s.Household {
		return nil
	}
	var out []string
	for _, id := range named {
		var acc string
		if err := s.DB.QueryRowContext(ctx, `SELECT account_id FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, id, group).Scan(&acc); err != nil {
			continue
		}
		if ok, err := s.Allow(ctx, acc, group, HouseholdFamily, "view"); err == nil && ok {
			out = append(out, id)
		}
	}
	return out
}

func (s *Service) choreOf(ctx context.Context, bill, occ string) (string, bool, error) {
	var task string
	var closed sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT task_id, closed_at FROM bill_chores WHERE bill_id = ? AND occurrence = ?`, bill, occ).Scan(&task, &closed)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	// A chore already closed counts as handled, so a reopened due date does not make a second one.
	return task, err == nil && !closed.Valid, err
}

func (s *Service) closeChore(ctx context.Context, m choreMember, bill, occ, task string, now time.Time) error {
	if err := s.Tasks.CloseTask(ctx, m.group, m.membership, task); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE bill_chores SET closed_at = ? WHERE bill_id = ? AND occurrence = ?`, now.UTC().Format(time.RFC3339Nano), bill, occ)
	return err
}

// settled closes a due date's chore right after a payment or a note on the bill, so the reminder does not wait
// for the next sweep. It never fails the payment: the daily sweep closes it if this does not.
func (s *Service) settled(ctx context.Context, a records.Actor, billID, occ string) {
	if s.DB == nil || s.Tasks == nil {
		return
	}
	task, have, err := s.choreOf(ctx, billID, occ)
	if err != nil || !have {
		return
	}
	o, err := s.one(ctx, a, billID, occ)
	if err != nil || (o.Status != StPaid && o.Status != StSkipped) {
		return
	}
	var made string
	if err := s.DB.QueryRowContext(ctx, `SELECT made_by FROM bill_chores WHERE bill_id = ? AND occurrence = ?`, billID, occ).Scan(&made); err != nil {
		return
	}
	_ = s.closeChore(ctx, choreMember{group: a.GroupID, membership: made}, billID, occ, task, s.now())
}
