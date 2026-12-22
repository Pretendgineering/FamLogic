package chores

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/rewards"
)

// PendingCredit is a completion waiting for an adult: stars held for
// verification, a bonus to pay, or both.
type PendingCredit struct {
	OccurrenceID string   `json:"occurrenceId"`
	ChoreID      string   `json:"choreId"`
	Title        string   `json:"title"`
	CompletionID string   `json:"completionId"`
	Performers   []string `json:"performers"`
	Stars        int      `json:"stars,omitempty"`
	StarsPending bool     `json:"starsPending"`
	Bonus        int      `json:"bonus,omitempty"`
	BonusPending bool     `json:"bonusPending"`
	At           string   `json:"at"`
}

func (s *Service) mayApprove(ctx context.Context, a Actor) error {
	if s.Rewards == nil {
		return fmt.Errorf("%w: rewards are not switched on", ErrBad)
	}
	ok, err := s.Allow(ctx, a.AccountID, a.GroupID, rewards.Area, "approve")
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotAllowed
	}
	return nil
}

// Pending lists completions waiting for an adult to verify them or pay their
// bonus, oldest first. It needs the rewards approve grant.
func (s *Service) Pending(ctx context.Context, a Actor) ([]PendingCredit, error) {
	if _, err := s.membership(ctx, a); err != nil {
		return nil, err
	}
	if err := s.mayApprove(ctx, a); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT o.id, o.chore_id, c.id, c.performers, c.stars, c.stars_state, c.bonus_stars, c.bonus_state, c.completed_at
		FROM chore_completions c JOIN chore_occurrences o ON o.id = c.occurrence_id
		WHERE o.group_id = ? AND c.undone_at IS NULL AND (c.stars_state = 'pending' OR c.bonus_state = 'pending') ORDER BY c.completed_at, c.id LIMIT 200`, a.GroupID)
	if err != nil {
		return nil, err
	}
	type raw struct {
		p      PendingCredit
		pj     string
		ss, bs string
	}
	var list []raw
	for rows.Next() {
		var r raw
		if err := rows.Scan(&r.p.OccurrenceID, &r.p.ChoreID, &r.p.CompletionID, &r.pj, &r.p.Stars, &r.ss, &r.p.Bonus, &r.bs, &r.p.At); err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, r)
	}
	rows.Close()
	out := []PendingCredit{}
	for _, r := range list {
		// A chore the approver cannot see is not theirs to decide on.
		t, err := s.Tasks.Get(ctx, a, r.p.ChoreID)
		if err != nil {
			continue
		}
		r.p.Title = t.Title
		_ = json.Unmarshal([]byte(r.pj), &r.p.Performers)
		r.p.StarsPending, r.p.BonusPending = r.ss == "pending", r.bs == "pending"
		out = append(out, r.p)
	}
	return out, nil
}

type liveCompletion struct {
	id         string
	performers []string
	stars      int
	ss, bs     string
	bonus      int
}

func (s *Service) liveFor(ctx context.Context, q queryer, occID string) (liveCompletion, error) {
	var c liveCompletion
	var pj string
	err := q.QueryRowContext(ctx, `SELECT id, performers, stars, stars_state, bonus_stars, bonus_state FROM chore_completions WHERE occurrence_id = ? AND undone_at IS NULL`, occID).
		Scan(&c.id, &pj, &c.stars, &c.ss, &c.bonus, &c.bs)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNotFound
	}
	_ = json.Unmarshal([]byte(pj), &c.performers)
	return c, err
}

// ApproveCompletion verifies a chore (so its stars are paid) and pays its bonus.
// Each is paid once however often this is called. It needs the approve grant.
func (s *Service) ApproveCompletion(ctx context.Context, a Actor, occID string) (Occurrence, error) {
	if _, err := s.membership(ctx, a); err != nil {
		return Occurrence{}, err
	}
	if err := s.mayApprove(ctx, a); err != nil {
		return Occurrence{}, err
	}
	o, _, err := s.open(ctx, a, occID)
	if err != nil {
		return Occurrence{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Occurrence{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE chore_occurrences SET status_at = status_at WHERE id = ?`, occID); err != nil {
		return Occurrence{}, err
	}
	c, err := s.liveFor(ctx, tx, occID)
	if err != nil {
		return Occurrence{}, err
	}
	if c.ss == "pending" {
		for _, p := range c.performers {
			if err := s.Rewards.Earn(ctx, tx, a.GroupID, p, "completion:"+c.id+":"+p+":earn", c.stars, rewards.KindEarn, o.Title+" done"); err != nil {
				return Occurrence{}, err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE chore_completions SET stars_state = 'paid' WHERE id = ?`, c.id); err != nil {
			return Occurrence{}, err
		}
		if err := s.payTrade(ctx, tx, a.GroupID, occID, c.id, c.performers, o.Title); err != nil {
			return Occurrence{}, err
		}
	}
	if c.bs == "pending" {
		if len(c.performers) > 0 {
			if err := s.Rewards.Earn(ctx, tx, a.GroupID, c.performers[0], "completion:"+c.id+":"+c.performers[0]+":bonus", c.bonus, rewards.KindBonus, o.Title+" bonus"); err != nil {
				return Occurrence{}, err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE chore_completions SET bonus_state = 'paid' WHERE id = ?`, c.id); err != nil {
			return Occurrence{}, err
		}
	}
	return s.commitGet(ctx, a, tx, occID)
}

// DeclineCompletion turns down what is pending on a completion (its stars and its
// bonus) with a reason. The chore stays done; nothing is paid.
func (s *Service) DeclineCompletion(ctx context.Context, a Actor, occID, reason string) (Occurrence, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Occurrence{}, err
	}
	if err := s.mayApprove(ctx, a); err != nil {
		return Occurrence{}, err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > 300 {
		return Occurrence{}, fmt.Errorf("%w: give a reason of up to 300 characters", ErrBad)
	}
	if _, _, err := s.open(ctx, a, occID); err != nil {
		return Occurrence{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Occurrence{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE chore_occurrences SET status_at = status_at WHERE id = ?`, occID); err != nil {
		return Occurrence{}, err
	}
	c, err := s.liveFor(ctx, tx, occID)
	if err != nil {
		return Occurrence{}, err
	}
	if c.ss != "pending" && c.bs != "pending" {
		return s.commitGet(ctx, a, tx, occID) // nothing waiting
	}
	if _, err := tx.ExecContext(ctx, `UPDATE chore_completions SET stars_state = CASE WHEN stars_state = 'pending' THEN 'declined' ELSE stars_state END,
		bonus_state = CASE WHEN bonus_state = 'pending' THEN 'declined' ELSE bonus_state END WHERE id = ?`, c.id); err != nil {
		return Occurrence{}, err
	}
	if err := s.note(ctx, tx, occID, me, "declined", reason); err != nil {
		return Occurrence{}, err
	}
	return s.commitGet(ctx, a, tx, occID)
}
