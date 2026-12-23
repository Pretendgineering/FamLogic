// Package snooze puts a person's own reminder off to a better moment (spec XC-SNOOZE, IDEA-005). It changes only the snoozing person's
// reminder: shared due dates, other people's reminders and everything in Safety are untouched, and only a task or an event can be snoozed.
package snooze

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

var (
	ErrBad      = errors.New("snooze: bad input")
	ErrNotFound = errors.New("snooze: not found")
)

const (
	// MaxAhead is how far off a reminder can be put (Proposed).
	MaxAhead = 30 * 24 * time.Hour
	// MaxPending is how many snoozes one person may have waiting in a group (Proposed).
	MaxPending = 50
	// SweepEvery is how often due snoozes are looked for, so one can return up to this much late.
	SweepEvery = time.Minute

	JobKind   = "snooze.sweep"
	SourceKey = "snooze:sweep"
)

// Notifier is the notification outbox.
type Notifier interface {
	Notify(ctx context.Context, n notify.Notice) (notify.Outcome, int, error)
}

// Service stores and returns snoozes.
type Service struct {
	DB     *sql.DB
	Notify Notifier
	// Place checks that the person may see a saved place and gives its name; nil refuses place snoozes.
	Place func(ctx context.Context, a records.Actor, placeID string) error
	// Resolve checks that the person may read the record a reference names and gives the notice category it belongs to. It must refuse
	// anything that is not a task or an event.
	Resolve func(ctx context.Context, a records.Actor, ref string) (category string, err error)
	Now     func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Snooze is one waiting reminder.
type Snooze struct {
	ID, RecordRef string
	WakeAt        time.Time
	// PlaceID is set when the reminder comes back on arrival at that place; WakeAt is then the latest it waits.
	PlaceID string
}

// Add puts the person's reminder for a record off until the given time.
func (s *Service) Add(ctx context.Context, a records.Actor, ref string, until time.Time) (Snooze, error) {
	return s.add(ctx, a, ref, "", until)
}

// AddAtPlace puts the reminder off until the person arrives at a saved place, or until the given latest time, whichever comes first.
func (s *Service) AddAtPlace(ctx context.Context, a records.Actor, ref, placeID string, latest time.Time) (Snooze, error) {
	if s.Place == nil {
		return Snooze{}, fmt.Errorf("%w: places are not available here", ErrBad)
	}
	if err := s.Place(ctx, a, placeID); err != nil {
		return Snooze{}, fmt.Errorf("%w: choose one of your saved places", ErrBad)
	}
	return s.add(ctx, a, ref, placeID, latest)
}

func (s *Service) add(ctx context.Context, a records.Actor, ref, placeID string, until time.Time) (Snooze, error) {
	now := s.now()
	if !until.After(now) || until.After(now.Add(MaxAhead)) {
		return Snooze{}, fmt.Errorf("%w: choose a time from now up to 30 days ahead", ErrBad)
	}
	if s.Resolve == nil {
		return Snooze{}, fmt.Errorf("%w: nothing can be snoozed here", ErrBad)
	}
	category, err := s.Resolve(ctx, a, ref)
	if err != nil {
		return Snooze{}, err
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM reminder_snoozes WHERE group_id = ? AND account_id = ? AND sent_at = ''`, a.GroupID, a.AccountID).Scan(&n); err != nil {
		return Snooze{}, err
	}
	if n >= MaxPending {
		return Snooze{}, fmt.Errorf("%w: up to %d snoozed reminders at a time", ErrBad, MaxPending)
	}
	id := ids.New("snz", now)
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO reminder_snoozes (id, group_id, account_id, record_ref, category, wake_at, created_at, place_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, a.GroupID, a.AccountID, ref, category, until.UTC().Format(time.RFC3339), now.UTC().Format(time.RFC3339Nano), placeID); err != nil {
		return Snooze{}, err
	}
	return Snooze{ID: id, RecordRef: ref, WakeAt: until.UTC(), PlaceID: placeID}, nil
}

// List gives the person's own waiting snoozes in a group, soonest first.
func (s *Service) List(ctx context.Context, a records.Actor) ([]Snooze, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, record_ref, wake_at, place_id FROM reminder_snoozes WHERE group_id = ? AND account_id = ? AND sent_at = '' ORDER BY wake_at, id`, a.GroupID, a.AccountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Snooze{}
	for rows.Next() {
		var x Snooze
		var w string
		if err := rows.Scan(&x.ID, &x.RecordRef, &w, &x.PlaceID); err != nil {
			return nil, err
		}
		x.WakeAt, _ = time.Parse(time.RFC3339, w)
		out = append(out, x)
	}
	return out, rows.Err()
}

// Cancel removes one of the person's own waiting snoozes.
func (s *Service) Cancel(ctx context.Context, a records.Actor, id string) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM reminder_snoozes WHERE id = ? AND group_id = ? AND account_id = ? AND sent_at = ''`, id, a.GroupID, a.AccountID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Arrived brings back the person's snoozes that wait for this place. It is called when a settled arrival is seen, so nothing is sent
// on a single noisy reading, and it returns how many it sent.
func (s *Service) Arrived(ctx context.Context, group, account, placeID string) (int, error) {
	now := s.now().UTC()
	if _, err := s.DB.ExecContext(ctx, `UPDATE reminder_snoozes SET wake_at = ? WHERE group_id = ? AND account_id = ? AND place_id = ? AND sent_at = '' AND wake_at > ?`,
		now.Format(time.RFC3339), group, account, placeID, now.Format(time.RFC3339)); err != nil {
		return 0, err
	}
	return s.Sweep(ctx, now)
}

// Sweep sends every snooze that has come due, once. It returns how many it sent.
func (s *Service) Sweep(ctx context.Context, now time.Time) (int, error) {
	if s.Notify == nil {
		return 0, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, group_id, account_id, record_ref, category FROM reminder_snoozes WHERE sent_at = '' AND wake_at <= ? ORDER BY wake_at, id LIMIT 500`, now.UTC().Format(time.RFC3339))
	if err != nil {
		return 0, err
	}
	type due struct{ id, group, account, ref, category string }
	var list []due
	for rows.Next() {
		var d due
		if err := rows.Scan(&d.id, &d.group, &d.account, &d.ref, &d.category); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, d)
	}
	rows.Close()
	sent := 0
	for _, d := range list {
		res, err := s.DB.ExecContext(ctx, `UPDATE reminder_snoozes SET sent_at = ? WHERE id = ? AND sent_at = ''`, now.UTC().Format(time.RFC3339Nano), d.id)
		if err != nil {
			return sent, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			continue
		}
		if _, _, err := s.Notify.Notify(ctx, notify.Notice{GroupID: d.group, AccountID: d.account, Category: d.category, RecordRef: d.ref}); err != nil {
			_, _ = s.DB.ExecContext(ctx, `UPDATE reminder_snoozes SET sent_at = '' WHERE id = ?`, d.id)
			return sent, err
		}
		sent++
	}
	return sent, nil
}

// Register puts the sweep on the job engine's handler list. Call it before the engine's loop starts.
func (s *Service) Register(e *jobs.Engine) {
	e.Register(JobKind, func(ctx context.Context, r jobs.Run) error {
		_, err := s.Sweep(ctx, s.now())
		return err
	})
}

// EnsureSource creates or refreshes the recurring sweep.
func (s *Service) EnsureSource(ctx context.Context, e *jobs.Engine) error {
	var minutes, hours string
	for m := 0; m < 60; m++ {
		if minutes != "" {
			minutes += ","
		}
		minutes += fmt.Sprint(m)
	}
	for h := 0; h < 24; h++ {
		if hours != "" {
			hours += ","
		}
		hours += fmt.Sprint(h)
	}
	return e.Put(ctx, jobs.Source{Key: SourceKey, Kind: JobKind, Start: "2026-01-01T00:00:00", Zone: "UTC",
		Rule: "FREQ=DAILY;BYHOUR=" + hours + ";BYMINUTE=" + minutes, CatchUp: jobs.RunOnce, Grace: SweepEvery})
}
