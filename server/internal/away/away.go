// Package away says whether a member is away on a date. Away is read from the chore absences as they are
// stored (no copy and no migration), so there is one place that says who is away and one place to change it.
// Other modules ask here to pause what should not run for someone who is away: a routine's scheduled start,
// a reminder, a streak. It never says why; the reason is seen only by the person and people who set absences.
package away

import (
	"context"
	"database/sql"
	"time"
)

// Service reads absences.
type Service struct{ DB *sql.DB }

// At says whether the member is away on the calendar date of the given time (its own location's date, so the
// caller passes the time in the member's or the routine's zone). A failed read says no: nothing is paused by
// mistake.
func (s *Service) At(ctx context.Context, group, member string, at time.Time) bool {
	if s == nil || s.DB == nil || group == "" || member == "" {
		return false
	}
	var n int
	date := at.Format("2006-01-02")
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM chore_absences WHERE group_id = ? AND member_id = ? AND from_date <= ? AND until_date >= ?`, group, member, date, date).Scan(&n)
	return err == nil && n > 0
}

// Range is a stretch of away dates, inclusive.
type Range struct{ From, Until string }

// Ranges lists a member's absences, for working out which past days were excused.
func (s *Service) Ranges(ctx context.Context, group, member string) []Range {
	if s == nil || s.DB == nil {
		return nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT from_date, until_date FROM chore_absences WHERE group_id = ? AND member_id = ?`, group, member)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Range
	for rows.Next() {
		var r Range
		if rows.Scan(&r.From, &r.Until) == nil {
			out = append(out, r)
		}
	}
	return out
}

// Covers says whether any range holds the date (YYYY-MM-DD).
func Covers(rs []Range, date string) bool {
	for _, r := range rs {
		if r.From <= date && date <= r.Until {
			return true
		}
	}
	return false
}
