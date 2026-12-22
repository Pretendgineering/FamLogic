package chores

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Effort measures for the fairness view.
const (
	MeasureCount   = "count"
	MeasureMinutes = "minutes"
	MeasureWeight  = "weight"
	MeasureStars   = "stars"
)

// Share is one person's week.
type Share struct {
	MemberID      string `json:"memberId"`
	Assigned      int    `json:"assigned"`      // occurrences named to them that week, skipped ones left out
	Completed     int    `json:"completed"`     // chores they did, alone or with others
	Missed        int    `json:"missed"`        // theirs that ran out
	Value         int    `json:"value"`         // what they did, in the chosen measure
	ExcusedDays   int    `json:"excusedDays"`   // days away, not counted against them
	AvailableDays int    `json:"availableDays"` // 7 less the days away
}

// Fairness is the weekly view for authorised adults. Members come in the order
// they joined, never ranked by value, and there is no total or leaderboard.
type Fairness struct {
	From    string  `json:"from"` // Monday, inclusive
	To      string  `json:"to"`   // the next Monday, exclusive
	Measure string  `json:"measure"`
	Members []Share `json:"members"`
}

func validMeasure(m string) bool {
	return m == MeasureCount || m == MeasureMinutes || m == MeasureWeight || m == MeasureStars
}

// FairnessMeasure is the group's chosen measure; count until one is chosen.
func (s *Service) FairnessMeasure(ctx context.Context, a Actor) (string, error) {
	if _, err := s.membership(ctx, a); err != nil {
		return "", err
	}
	return s.measure(ctx, a.GroupID)
}

func (s *Service) measure(ctx context.Context, group string) (string, error) {
	var m string
	err := s.DB.QueryRowContext(ctx, `SELECT measure FROM chore_fairness WHERE group_id = ?`, group).Scan(&m)
	if errors.Is(err, sql.ErrNoRows) {
		return MeasureCount, nil
	}
	return m, err
}

// SetFairnessMeasure chooses how the group weighs effort. It needs the assign grant.
func (s *Service) SetFairnessMeasure(ctx context.Context, a Actor, measure string) (string, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return "", err
	}
	if ok, err := s.may(ctx, a, "assign"); err != nil {
		return "", err
	} else if !ok {
		return "", ErrNotAllowed
	}
	if !validMeasure(measure) {
		return "", fmt.Errorf("%w: measure by count, minutes, weight or stars", ErrBad)
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO chore_fairness (group_id, measure, updated_by, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (group_id) DO UPDATE SET measure = excluded.measure, updated_by = excluded.updated_by, updated_at = excluded.updated_at`, a.GroupID, measure, me, ts(s.now()))
	return measure, err
}

// Fairness shows how a week's household work was shared. weekOf is any date in
// the week as YYYY-MM-DD in UTC (empty for this week); weeks start on Monday.
// measure is empty for the group's choice. It needs the assign grant, so it is
// private to authorised adults. Adult chores count like any other. Days a person
// was away are shown and taken off the days they could have done work.
func (s *Service) Fairness(ctx context.Context, a Actor, weekOf, measure string) (Fairness, error) {
	if _, err := s.membership(ctx, a); err != nil {
		return Fairness{}, err
	}
	if ok, err := s.may(ctx, a, "assign"); err != nil {
		return Fairness{}, err
	} else if !ok {
		return Fairness{}, ErrNotAllowed
	}
	day := s.now().UTC()
	if weekOf != "" {
		d, err := time.Parse("2006-01-02", weekOf)
		if err != nil {
			return Fairness{}, fmt.Errorf("%w: give the week as a date such as 2026-12-21", ErrBad)
		}
		day = d
	}
	if measure == "" {
		m, err := s.measure(ctx, a.GroupID)
		if err != nil {
			return Fairness{}, err
		}
		measure = m
	} else if !validMeasure(measure) {
		return Fairness{}, fmt.Errorf("%w: measure by count, minutes, weight or stars", ErrBad)
	}
	if err := s.Sweep(ctx); err != nil {
		return Fairness{}, err
	}
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	start = start.AddDate(0, 0, -((int(start.Weekday()) + 6) % 7))
	end := start.AddDate(0, 0, 7)
	out := Fairness{From: start.Format("2006-01-02"), To: end.Format("2006-01-02"), Measure: measure, Members: []Share{}}
	idx := map[string]int{}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND removed_at IS NULL ORDER BY created_at, id`, a.GroupID)
	if err != nil {
		return Fairness{}, err
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return Fairness{}, err
		}
		idx[id] = len(out.Members)
		out.Members = append(out.Members, Share{MemberID: id, AvailableDays: 7})
	}
	rows.Close()
	from, to := ts(start), ts(end)
	// Who the week's work was named to, and what became of it.
	rows, err = s.DB.QueryContext(ctx, `SELECT assignee, status FROM chore_occurrences WHERE group_id = ? AND starts_at >= ? AND starts_at < ? AND assignee <> '' AND status <> 'skipped'`, a.GroupID, from, to)
	if err != nil {
		return Fairness{}, err
	}
	for rows.Next() {
		var who, st string
		if err := rows.Scan(&who, &st); err != nil {
			rows.Close()
			return Fairness{}, err
		}
		if i, ok := idx[who]; ok {
			out.Members[i].Assigned++
			if st == StatusMissed {
				out.Members[i].Missed++
			}
		}
	}
	rows.Close()
	// What was done, by everyone who did it.
	rows, err = s.DB.QueryContext(ctx, `SELECT c.performers, e.effort_min, e.effort_weight, e.stars FROM chore_completions c
		JOIN chore_occurrences o ON o.id = c.occurrence_id JOIN chore_settings e ON e.chore_id = o.chore_id
		WHERE o.group_id = ? AND o.starts_at >= ? AND o.starts_at < ? AND c.undone_at IS NULL AND c.stars_state <> 'declined'`, a.GroupID, from, to)
	if err != nil {
		return Fairness{}, err
	}
	for rows.Next() {
		var pj string
		var mins, wt, stars int
		if err := rows.Scan(&pj, &mins, &wt, &stars); err != nil {
			rows.Close()
			return Fairness{}, err
		}
		v := 1
		switch measure {
		case MeasureMinutes:
			v = mins
		case MeasureWeight:
			v = wt
		case MeasureStars:
			v = stars
		}
		var who []string
		_ = json.Unmarshal([]byte(pj), &who)
		for _, p := range who {
			if i, ok := idx[p]; ok {
				out.Members[i].Completed++
				out.Members[i].Value += v
			}
		}
	}
	rows.Close()
	// Days away that fall in the week.
	abs, err := s.absences(ctx, s.DB, a.GroupID)
	if err != nil {
		return Fairness{}, err
	}
	for m, ranges := range abs {
		i, ok := idx[m]
		if !ok {
			continue
		}
		for d := start; d.Before(end); d = d.AddDate(0, 0, 1) {
			ds := d.Format("2006-01-02")
			if away(abs, m, ds) {
				out.Members[i].ExcusedDays++
			}
		}
		_ = ranges
		out.Members[i].AvailableDays = 7 - out.Members[i].ExcusedDays
	}
	return out, nil
}
