package safety

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Nudge kinds. "Where are you?" is a grown-up nudge: only between adults.
const (
	NudgeHeart       = "heart"
	NudgeThumbsUp    = "thumbs_up"
	NudgeHereIAm     = "here_i_am"
	NudgeCallMe      = "call_me"
	NudgeWhereAreYou = "where_are_you"
)

var nudgeKinds = map[string]bool{NudgeHeart: true, NudgeThumbsUp: true, NudgeHereIAm: true, NudgeCallMe: true, NudgeWhereAreYou: true}

// Nudge is a one-tap message to one person. It carries no position.
type Nudge struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	From   string `json:"from"`
	FromID string `json:"fromId"`
	To     string `json:"to"`
	ToID   string `json:"toId"`
	At     string `json:"at"`
	Seen   bool   `json:"seen"`
}

// isAdult is whether someone holds the assign action in safety, which the presets give adults.
func (s *Service) isAdult(ctx context.Context, group, member string) (bool, error) {
	acc, _, err := s.account(ctx, group, member)
	if err != nil {
		return false, err
	}
	return s.Allow(ctx, acc, group, Area, "assign")
}

// SendNudge sends a nudge to another member of the group. A "Where are you?" nudge needs an adult on
// both ends; the server checks it, not the screen.
func (s *Service) SendNudge(ctx context.Context, a records.Actor, to, kind string) (Nudge, error) {
	if err := s.can(ctx, a, "interact"); err != nil {
		return Nudge{}, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return Nudge{}, err
	}
	if !nudgeKinds[kind] || to == me || to == "" {
		return Nudge{}, ErrBad
	}
	acc, toName, err := s.account(ctx, a.GroupID, to)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Nudge{}, ErrBad
		}
		return Nudge{}, err
	}
	if kind == NudgeWhereAreYou {
		mine, err := s.isAdult(ctx, a.GroupID, me)
		if err != nil {
			return Nudge{}, err
		}
		theirs, err := s.isAdult(ctx, a.GroupID, to)
		if err != nil {
			return Nudge{}, err
		}
		if !mine || !theirs {
			return Nudge{}, ErrNotAllowed
		}
	}
	// Two of the same kind to the same person within a minute are one: a held-down button does not flood.
	now := s.now()
	var recent int
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM safety_nudges WHERE sender = ? AND recipient = ? AND kind = ? AND created_at > ?`, me, to, kind, stamp(now.Add(-time.Minute))).Scan(&recent)
	n := Nudge{ID: ids.New("sfn", now), Kind: kind, FromID: me, ToID: to, To: toName, At: stamp(now)}
	if recent == 0 {
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO safety_nudges (id, group_id, sender, recipient, kind, created_at) VALUES (?, ?, ?, ?, ?, ?)`, n.ID, a.GroupID, me, to, kind, n.At); err != nil {
			return Nudge{}, err
		}
		if s.Notify != nil {
			_, _, _ = s.Notify.Notify(ctx, notify.Notice{GroupID: a.GroupID, AccountID: acc, Category: "safety", RecordRef: n.ID, Priority: notify.Normal})
		}
	}
	return n, nil
}

// Nudges lists what was sent to me, newest first.
func (s *Service) Nudges(ctx context.Context, a records.Actor) ([]Nudge, error) {
	if err := s.can(ctx, a, "view"); err != nil {
		return nil, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT n.id, n.kind, n.sender, sm.display_name, n.recipient, rm.display_name, n.created_at, n.seen_at <> ''
		FROM safety_nudges n JOIN memberships sm ON sm.id = n.sender JOIN memberships rm ON rm.id = n.recipient
		WHERE n.group_id = ? AND n.recipient = ? ORDER BY n.created_at DESC, n.id DESC LIMIT 50`, a.GroupID, me)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Nudge{}
	for rows.Next() {
		var n Nudge
		if err := rows.Scan(&n.ID, &n.Kind, &n.FromID, &n.From, &n.ToID, &n.To, &n.At, &n.Seen); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// SeeNudge marks a nudge sent to me as seen.
func (s *Service) SeeNudge(ctx context.Context, a records.Actor, id string) error {
	if err := s.can(ctx, a, "interact"); err != nil {
		return err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE safety_nudges SET seen_at = CASE WHEN seen_at = '' THEN ? ELSE seen_at END WHERE id = ? AND recipient = ? AND group_id = ?`, stamp(s.now()), id, me, a.GroupID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
