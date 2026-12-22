package launcher

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/routines"
	"github.com/pretendgineering/famlogic/server/internal/timelines"
	"github.com/pretendgineering/famlogic/server/internal/wakeclock"
)

// Live reads the facts from the real Timelines, Wake Up Clock and Routines.
// Each is asked as the person themselves, so a child's facts are their own and a
// sibling's routine can never satisfy their rule. Tasks, chores and checklists
// join the responsibilities list when their slices expose a per-person read.
type Live struct {
	DB        *sql.DB
	Timelines *timelines.Service
	WakeClock *wakeclock.Service
	Routines  *routines.Service
}

func (l *Live) actor(ctx context.Context, group, subject string) (records.Actor, error) {
	var acc string
	err := l.DB.QueryRowContext(ctx, `SELECT account_id FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, subject, group).Scan(&acc)
	if err != nil {
		return records.Actor{}, err
	}
	return records.Actor{AccountID: acc, GroupID: group}, nil
}

// Block implements Sources.
func (l *Live) Block(ctx context.Context, group, subject string, at time.Time) (string, bool, bool, error) {
	if l.Timelines == nil {
		return "", false, false, nil
	}
	a, err := l.actor(ctx, group, subject)
	if err != nil {
		return "", false, false, err
	}
	v, err := l.Timelines.Now(ctx, a, subject, at)
	if err != nil {
		return "", false, false, nil // switched off or not allowed: the condition fails closed
	}
	if v.TimelineID == "" {
		return "", false, false, nil
	}
	if v.Current == nil {
		return "", false, true, nil
	}
	return v.Current.Label, true, true, nil
}

// Wake implements Sources.
func (l *Live) Wake(ctx context.Context, group, subject string, at time.Time) (string, error) {
	if l.WakeClock == nil {
		return "", nil
	}
	a, err := l.actor(ctx, group, subject)
	if err != nil {
		return "", err
	}
	list, err := l.WakeClock.List(ctx, a)
	if err != nil {
		return "", nil
	}
	for _, s := range list {
		if s.SubjectID != subject {
			continue
		}
		st, err := wakeclock.Compute(s, at)
		if errors.Is(err, wakeclock.ErrNotFound) || err != nil {
			return "", nil
		}
		return st.State, nil
	}
	return "", nil
}

// Responsibilities implements Sources with the person's routines of the local day.
func (l *Live) Responsibilities(ctx context.Context, group, subject string, at time.Time, loc *time.Location) ([]Resp, bool, error) {
	if l.Routines == nil {
		return nil, false, nil
	}
	a, err := l.actor(ctx, group, subject)
	if err != nil {
		return nil, false, err
	}
	runs, err := l.Routines.Runs(ctx, a, false, false)
	if err != nil {
		return nil, false, nil
	}
	today := at.In(loc).Format("2006-01-02")
	seen := map[string]bool{}
	out := []Resp{}
	for _, r := range runs { // newest first, so the latest run of a routine speaks for it
		t, err := time.Parse(time.RFC3339, r.StartedAt)
		if err != nil || t.In(loc).Format("2006-01-02") != today || seen[r.RoutineID] {
			continue
		}
		seen[r.RoutineID] = true
		out = append(out, Resp{Kind: "routine", ID: r.RoutineID, Title: r.Title, Done: r.Complete})
	}
	return out, true, nil
}
