package rewards

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/ids"
)

// Habit kinds.
const (
	HabitBuild  = "build"  // a habit to build: recording it earns stars
	HabitDeduct = "deduct" // a habit to curb: recording it takes stars off
)

// HabitSettings are a group's two switches. Habits are off until an adult turns
// them on, and deductions are a second switch that is off by default.
type HabitSettings struct {
	Enabled    bool `json:"enabled"`
	Deductions bool `json:"deductions"`
}

// Habit is a named behaviour with a value.
type Habit struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Kind        string `json:"kind"`
	Points      int    `json:"points"`
	Explanation string `json:"explanation,omitempty"`
	Retired     bool   `json:"retired"`
}

// HabitSettings reads the group's habit switches. Anyone in the group with the view
// grant may read them.
func (s *Service) HabitSettings(ctx context.Context, a Actor) (HabitSettings, error) {
	if _, err := s.membership(ctx, a); err != nil {
		return HabitSettings{}, err
	}
	if ok, err := s.may(ctx, a, "view"); err != nil {
		return HabitSettings{}, err
	} else if !ok {
		return HabitSettings{}, ErrNotAllowed
	}
	return s.habitSettings(ctx, a.GroupID)
}

func (s *Service) habitSettings(ctx context.Context, group string) (HabitSettings, error) {
	var e, d int
	err := s.DB.QueryRowContext(ctx, `SELECT enabled, deductions FROM habit_settings WHERE group_id = ?`, group).Scan(&e, &d)
	if errors.Is(err, sql.ErrNoRows) {
		return HabitSettings{}, nil
	}
	return HabitSettings{Enabled: e == 1, Deductions: d == 1}, err
}

// SetHabitSettings turns habits and deductions on or off. It needs the
// manage_catalog grant. Deductions need habits, and turning habits off turns
// deductions off too. Existing history stays.
func (s *Service) SetHabitSettings(ctx context.Context, a Actor, in HabitSettings) (HabitSettings, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return HabitSettings{}, err
	}
	if ok, err := s.may(ctx, a, "manage_catalog"); err != nil {
		return HabitSettings{}, err
	} else if !ok {
		return HabitSettings{}, ErrNotAllowed
	}
	if !in.Enabled {
		in.Deductions = false
	}
	if in.Deductions && !in.Enabled {
		return HabitSettings{}, fmt.Errorf("%w: deductions need habits to be on", ErrBad)
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO habit_settings (group_id, enabled, deductions, updated_by, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (group_id) DO UPDATE SET enabled = excluded.enabled, deductions = excluded.deductions, updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
		a.GroupID, b2i(in.Enabled), b2i(in.Deductions), me, ts(s.now()))
	return in, err
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Habits lists the group's habits. Everyone with the view grant sees the habits
// to build; the deduction list is for those who may record deductions.
func (s *Service) Habits(ctx context.Context, a Actor) ([]Habit, error) {
	if _, err := s.membership(ctx, a); err != nil {
		return nil, err
	}
	if ok, err := s.may(ctx, a, "view"); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrNotAllowed
	}
	set, err := s.habitSettings(ctx, a.GroupID)
	if err != nil {
		return nil, err
	}
	out := []Habit{}
	if !set.Enabled {
		return out, nil
	}
	reviewer, err := s.may(ctx, a, "adjust")
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, title, kind, points, explanation FROM habits WHERE group_id = ? AND retired_at IS NULL ORDER BY created_at, id`, a.GroupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var h Habit
		if err := rows.Scan(&h.ID, &h.Title, &h.Kind, &h.Points, &h.Explanation); err != nil {
			return nil, err
		}
		if h.Kind == HabitDeduct && (!reviewer || !set.Deductions) {
			continue
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// AddHabit defines a habit. It needs the manage_catalog grant, habits switched
// on, and for a deduction, deductions switched on.
func (s *Service) AddHabit(ctx context.Context, a Actor, title, kind string, points int, explanation string) (Habit, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Habit{}, err
	}
	if ok, err := s.may(ctx, a, "manage_catalog"); err != nil {
		return Habit{}, err
	} else if !ok {
		return Habit{}, ErrNotAllowed
	}
	title, explanation = strings.TrimSpace(title), strings.TrimSpace(explanation)
	if title == "" || utf8.RuneCountInString(title) > 100 || points < 1 || points > 1000 || (kind != HabitBuild && kind != HabitDeduct) || validReason(explanation, false) != nil {
		return Habit{}, fmt.Errorf("%w: give a title of up to 100 characters, a kind and 1 to 1000 stars", ErrBad)
	}
	set, err := s.habitSettings(ctx, a.GroupID)
	if err != nil {
		return Habit{}, err
	}
	if !set.Enabled || (kind == HabitDeduct && !set.Deductions) {
		return Habit{}, fmt.Errorf("%w: that is switched off for this group", ErrBad)
	}
	h := Habit{ID: ids.New("hb", s.now()), Title: title, Kind: kind, Points: points, Explanation: explanation}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO habits (id, group_id, title, kind, points, explanation, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		h.ID, a.GroupID, h.Title, h.Kind, h.Points, h.Explanation, me, ts(s.now()))
	return h, err
}

// RetireHabit takes a habit off the list. Entries it made stay in the ledger.
func (s *Service) RetireHabit(ctx context.Context, a Actor, id string) error {
	if _, err := s.membership(ctx, a); err != nil {
		return err
	}
	if ok, err := s.may(ctx, a, "manage_catalog"); err != nil {
		return err
	} else if !ok {
		return ErrNotAllowed
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE habits SET retired_at = COALESCE(retired_at, ?) WHERE id = ? AND group_id = ?`, ts(s.now()), id, a.GroupID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// RecordHabit applies a habit to a member. It needs the adjust grant and a
// change id (a retry is the same entry). A build habit earns its stars. A
// deduction needs deductions switched on and a reason, takes off the habit's
// value or what the member has if that is less, never goes below zero, and the
// entry stores the amount actually taken. The reason is part of the ledger
// entry, so only the member and those who may view everyone's ledger see it.
func (s *Service) RecordHabit(ctx context.Context, a Actor, habitID, member, reason, changeID string) (Entry, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Entry{}, err
	}
	if ok, err := s.may(ctx, a, "adjust"); err != nil {
		return Entry{}, err
	} else if !ok {
		return Entry{}, ErrNotAllowed
	}
	if changeID == "" {
		return Entry{}, fmt.Errorf("%w: give a change id", ErrBad)
	}
	if err := validReason(reason, false); err != nil {
		return Entry{}, err
	}
	if err := s.inGroup(ctx, a.GroupID, member); err != nil {
		return Entry{}, err
	}
	var h Habit
	var retired sql.NullString
	err = s.DB.QueryRowContext(ctx, `SELECT id, title, kind, points, explanation, retired_at FROM habits WHERE id = ? AND group_id = ?`, habitID, a.GroupID).
		Scan(&h.ID, &h.Title, &h.Kind, &h.Points, &h.Explanation, &retired)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && retired.Valid) {
		return Entry{}, ErrNotFound
	}
	if err != nil {
		return Entry{}, err
	}
	set, err := s.habitSettings(ctx, a.GroupID)
	if err != nil {
		return Entry{}, err
	}
	if !set.Enabled || (h.Kind == HabitDeduct && !set.Deductions) {
		return Entry{}, fmt.Errorf("%w: that is switched off for this group", ErrBad)
	}
	reason = strings.TrimSpace(reason)
	if h.Kind == HabitDeduct && reason == "" {
		return Entry{}, fmt.Errorf("%w: a deduction needs a reason the member can read", ErrBad)
	}
	if reason == "" {
		reason = h.Title
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Entry{}, err
	}
	defer tx.Rollback()
	// Lock the account, then read what is there, so the amount taken is what the
	// balance really allowed at the moment it was taken.
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO star_accounts (member_id, group_id, balance) VALUES (?, ?, 0)`, member, a.GroupID); err != nil {
		return Entry{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE star_accounts SET balance = balance WHERE member_id = ?`, member); err != nil {
		return Entry{}, err
	}
	var bal int
	if err := tx.QueryRowContext(ctx, `SELECT balance FROM star_accounts WHERE member_id = ?`, member).Scan(&bal); err != nil {
		return Entry{}, err
	}
	amount, kind := h.Points, KindEarn
	if h.Kind == HabitDeduct {
		kind, amount = KindAdjust, -h.Points
		if bal < h.Points {
			amount = -bal
		}
		if amount == 0 {
			// Nothing to take: say so rather than writing an empty entry, unless
			// this is a retry of one that was written.
			var prior string
			err := tx.QueryRowContext(ctx, `SELECT id FROM star_ledger WHERE group_id = ? AND event_key = ?`, a.GroupID, "habit:"+me+":"+changeID).Scan(&prior)
			if err != nil {
				return Entry{}, fmt.Errorf("%w: there are no stars left to take", ErrInsufficient)
			}
			return s.entry(ctx, prior)
		}
	}
	id, _, err := post(ctx, tx, posting{Group: a.GroupID, Member: member, Amount: amount, Kind: kind, Reason: reason, Actor: me,
		EventKey: "habit:" + me + ":" + changeID, Habit: h.ID, Floor: true, At: s.now()})
	if err != nil {
		return Entry{}, err
	}
	if err := tx.Commit(); err != nil {
		return Entry{}, err
	}
	return s.entry(ctx, id)
}
