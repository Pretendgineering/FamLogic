package feed

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ActivityWindows are the lengths, in days, a group may choose for how far back the Feed's Activity
// list reaches (spec 06N). Choosing one never deletes anything: the Activity list is worked out
// from the change journal when asked, so a shorter window only stops older entries showing, and a
// longer one shows them again. The records themselves are never touched.
var ActivityWindows = []int{7, 30, 90, 180, 365}

// DefaultActivityDays is what a group that never chose gets.
const DefaultActivityDays = 90

// Settings is a group's Feed settings as a reader sees them.
type Settings struct {
	ActivityDays int
	// CanChange says whether this member may change them.
	CanChange bool
}

func (s *Service) activityWindow(ctx context.Context, group string) (time.Duration, error) {
	d, err := s.activityDays(ctx, group)
	return time.Duration(d) * 24 * time.Hour, err
}

func (s *Service) activityDays(ctx context.Context, group string) (int, error) {
	if s.DB == nil {
		return DefaultActivityDays, nil
	}
	var d int
	err := s.DB.QueryRowContext(ctx, `SELECT activity_days FROM feed_settings WHERE group_id = ?`, group).Scan(&d)
	if errors.Is(err, sql.ErrNoRows) {
		return DefaultActivityDays, nil
	}
	return d, err
}

// Settings returns the group's Feed settings to anyone who may view the Feed.
func (s *Service) Settings(ctx context.Context, a Actor) (Settings, error) {
	if ok, err := s.Records.Allowed(ctx, a, Family, "view"); err != nil {
		return Settings{}, err
	} else if !ok {
		return Settings{}, ErrNotAllowed
	}
	d, err := s.activityDays(ctx, a.GroupID)
	if err != nil {
		return Settings{}, err
	}
	can, err := s.Records.Allowed(ctx, a, Family, "manage_area")
	return Settings{ActivityDays: d, CanChange: can}, err
}

// SetActivityDays changes how far back Activity reaches. It needs the right to manage the Feed
// area, which presets never grant, so in practice a Group Admin.
func (s *Service) SetActivityDays(ctx context.Context, a Actor, days int) (Settings, error) {
	ok := false
	for _, w := range ActivityWindows {
		ok = ok || w == days
	}
	if !ok {
		return Settings{}, fmt.Errorf("%w: choose 7, 30, 90, 180 or 365 days", ErrBad)
	}
	if s.DB == nil {
		return Settings{}, ErrBad
	}
	if can, err := s.Records.Allowed(ctx, a, Family, "manage_area"); err != nil {
		return Settings{}, err
	} else if !can {
		return Settings{}, ErrNotAllowed
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return Settings{}, err
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO feed_settings (group_id, activity_days, updated_by, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (group_id) DO UPDATE SET activity_days = excluded.activity_days, updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
		a.GroupID, days, me, s.now().Format(time.RFC3339Nano)); err != nil {
		return Settings{}, err
	}
	return Settings{ActivityDays: days, CanChange: true}, nil
}
