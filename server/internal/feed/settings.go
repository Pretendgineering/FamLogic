package feed

import (
	"context"
	"database/sql"
	"encoding/json"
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
	// KindDays gives some kinds of Activity (event, notice, task) a window of their own; a kind not listed uses ActivityDays.
	KindDays map[string]int
	// CanChange says whether this member may change them.
	CanChange bool
}

// windows is how far back each kind of Activity reaches, and the longest of them, which is how far the journal is read.
type windows struct {
	base time.Duration
	kind map[string]time.Duration
	max  time.Duration
}

func (w windows) of(kind string) time.Duration {
	if d, ok := w.kind[kind]; ok {
		return d
	}
	return w.base
}

func (s *Service) activityWindows(ctx context.Context, group string) (windows, error) {
	st, err := s.stored(ctx, group)
	if err != nil {
		return windows{}, err
	}
	w := windows{base: time.Duration(st.ActivityDays) * 24 * time.Hour, kind: map[string]time.Duration{}}
	w.max = w.base
	for k, d := range st.KindDays {
		w.kind[k] = time.Duration(d) * 24 * time.Hour
		if w.kind[k] > w.max {
			w.max = w.kind[k]
		}
	}
	return w, nil
}

// stored reads a group's settings row; a group that never chose gets the default window and no per-kind windows.
func (s *Service) stored(ctx context.Context, group string) (Settings, error) {
	out := Settings{ActivityDays: DefaultActivityDays, KindDays: map[string]int{}}
	if s.DB == nil {
		return out, nil
	}
	var raw string
	err := s.DB.QueryRowContext(ctx, `SELECT activity_days, kind_days FROM feed_settings WHERE group_id = ?`, group).Scan(&out.ActivityDays, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return Settings{}, err
	}
	var kd map[string]int
	if json.Unmarshal([]byte(raw), &kd) == nil {
		for k, d := range kd {
			if validKind(k) && validWindow(d) {
				out.KindDays[k] = d
			}
		}
	}
	return out, nil
}

func validKind(k string) bool { return k == ActivityEvent || k == ActivityNotice || k == ActivityTask }

func validWindow(d int) bool {
	for _, w := range ActivityWindows {
		if w == d {
			return true
		}
	}
	return false
}

// Settings returns the group's Feed settings to anyone who may view the Feed.
func (s *Service) Settings(ctx context.Context, a Actor) (Settings, error) {
	if ok, err := s.Records.Allowed(ctx, a, Family, "view"); err != nil {
		return Settings{}, err
	} else if !ok {
		return Settings{}, ErrNotAllowed
	}
	st, err := s.stored(ctx, a.GroupID)
	if err != nil {
		return Settings{}, err
	}
	st.CanChange, err = s.Records.Allowed(ctx, a, Family, "manage_area")
	return st, err
}

// SetActivityDays changes how far back Activity reaches. It needs the right to manage the Feed
// area, which presets never grant, so in practice a Group Admin.
func (s *Service) SetActivityDays(ctx context.Context, a Actor, days int) (Settings, error) {
	if !validWindow(days) {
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
	st, err := s.stored(ctx, a.GroupID)
	st.CanChange = true
	return st, err
}

// SetKindDays replaces the windows of individual kinds of Activity. A kind left out, or given 0, follows the group's
// window. Like SetActivityDays it needs the right to manage the Feed area and never touches a record.
func (s *Service) SetKindDays(ctx context.Context, a Actor, kinds map[string]int) (Settings, error) {
	clean := map[string]int{}
	for k, d := range kinds {
		if !validKind(k) {
			return Settings{}, fmt.Errorf("%w: unknown kind of activity", ErrBad)
		}
		if d == 0 {
			continue
		}
		if !validWindow(d) {
			return Settings{}, fmt.Errorf("%w: choose 7, 30, 90, 180 or 365 days", ErrBad)
		}
		clean[k] = d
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
	raw, _ := json.Marshal(clean)
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO feed_settings (group_id, activity_days, kind_days, updated_by, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (group_id) DO UPDATE SET kind_days = excluded.kind_days, updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
		a.GroupID, DefaultActivityDays, string(raw), me, s.now().Format(time.RFC3339Nano)); err != nil {
		return Settings{}, err
	}
	st, err := s.stored(ctx, a.GroupID)
	st.CanChange = true
	return st, err
}
