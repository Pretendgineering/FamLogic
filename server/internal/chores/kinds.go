package chores

import (
	"context"
	"database/sql"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
)

// dayFits says whether the person's own day allows a chore to fall to them on a date (YYYY-MM-DD). A chore with
// no kinds of day, or an essential one, fits every day; otherwise the person's kind of day must be one of
// OnlyKinds (when any are listed) and none of ExceptKinds. A day with no kind set fits only when OnlyKinds is
// empty. For a chore nobody owns, subject is "" and the group's own days decide.
func (s *Service) dayFits(ctx context.Context, group string, set Settings, subject, date string) bool {
	if set.Essential || (len(set.OnlyKinds) == 0 && len(set.ExceptKinds) == 0) {
		return true
	}
	kind := ""
	if s.Kind != nil {
		if k, _, err := s.Kind(ctx, group, subject, date); err == nil {
			kind = k
		}
	}
	for _, k := range set.ExceptKinds {
		if k == kind {
			return false
		}
	}
	if len(set.OnlyKinds) == 0 {
		return true
	}
	for _, k := range set.OnlyKinds {
		if k == kind {
			return true
		}
	}
	return false
}

func dateOf(key string) string {
	if len(key) > 10 {
		return key[:10]
	}
	return key
}

// SkippedForDay is the history note on an occurrence that was made as skipped because nobody's kind of day fit.
const SkippedForDay = "skipped: nobody's kind of day fits this chore today"

// makeSkipped records an occurrence nobody's day fits: skipped, not open and not missed, so it adds no overdue
// mark and no lost streak, and it shows with its reason to people who look at the chore's history.
func (s *Service) makeSkipped(ctx context.Context, x interface {
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
}, set Settings, group, key, assignee string, start, due time.Time, rotBefore, rotAfter int) error {
	id := ids.New("co", s.now())
	res, err := x.ExecContext(ctx, `INSERT OR IGNORE INTO chore_occurrences (id, chore_id, group_id, occurrence_key, assignee, starts_at, due_at, status, status_at, rot_member, rot_before, rot_after)
		VALUES (?, ?, ?, ?, ?, ?, ?, 'skipped', ?, '', ?, ?)`, id, set.ChoreID, group, key, assignee, ts(start), ts(due), ts(s.now()), rotBefore, rotAfter)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 1 {
		return s.note(ctx, x, id, "system", "skipped", SkippedForDay)
	}
	return nil
}
