package chores

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// OpenFor tells the tasks service, when someone arrives at a place a chore is tied to, whether the task is a
// chore and whether it is still to do for that person right now. A chore is still to do for them when it has an
// open occurrence they are assigned to, or one nobody is assigned to yet that they are allowed to do, and the
// occurrence has opened and is not past its time. Nothing here sends anything; it only answers the question.
func (s *Service) OpenFor(ctx context.Context, group, choreID, member string) (isChore, mine bool) {
	var members, zone string
	var opensBefore int
	err := s.DB.QueryRowContext(ctx, `SELECT members, zone, opens_before_min FROM chore_settings WHERE chore_id = ? AND group_id = ? AND retired_at IS NULL`, choreID, group).Scan(&members, &zone, &opensBefore)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false
	}
	if err != nil {
		return true, false
	}
	var allowed []string
	_ = json.Unmarshal([]byte(members), &allowed)
	rows, err := s.DB.QueryContext(ctx, `SELECT assignee, starts_at, due_at FROM chore_occurrences WHERE chore_id = ? AND group_id = ? AND status = 'open'`, choreID, group)
	if err != nil {
		return true, false
	}
	defer rows.Close()
	now := s.now()
	for rows.Next() {
		var assignee, starts, due string
		if rows.Scan(&assignee, &starts, &due) != nil {
			continue
		}
		st, err1 := time.Parse(time.RFC3339, starts)
		du, err2 := time.Parse(time.RFC3339, due)
		if err1 != nil || err2 != nil {
			continue
		}
		if now.Before(st.Add(-time.Duration(opensBefore)*time.Minute)) || !now.Before(du) {
			continue
		}
		if assignee == member {
			return true, true
		}
		if assignee == "" && (len(allowed) == 0 || contains(allowed, member)) {
			return true, true
		}
	}
	return true, false
}
