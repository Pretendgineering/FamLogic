package trips

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Pre-trip reminders (S32, spec 06S "Preparation"). A daily sweep tells each person on a trip when it is
// a week away and again the day before. Only the maker and the named travelers are told, never the rest
// of the group, and the notice carries the trip's name and the number of days only: no destination,
// dates, bookings or documents. Anyone can mute the group or set quiet hours in My notifications.
const (
	SweepKind      = "trips.remind_sweep"
	SweepSourceKey = "trips.remind_sweep"
	// RemindDays are the days before the start when each reminder goes out.
	weekAhead = 7
	dayBefore = 1
)

// Notifier tells one person something (the notifications outbox).
type Notifier interface {
	Notify(ctx context.Context, n notify.Notice) (notify.Outcome, int, error)
}

// Register adds the sweep to the job engine; call it before the loop starts.
func (s *Service) Register(e *jobs.Engine) {
	e.Register(SweepKind, func(ctx context.Context, r jobs.Run) error {
		_, err := s.Sweep(ctx, time.Now())
		return err
	})
}

// EnsureSource creates or refreshes the daily sweep (07:00 UTC). A sweep missed while the server was
// down runs once when it comes back.
func EnsureSource(ctx context.Context, e *jobs.Engine) error {
	return e.Put(ctx, jobs.Source{Key: SweepSourceKey, Kind: SweepKind, Start: "2026-01-05T07:00:00", Zone: "UTC",
		Rule: "FREQ=DAILY;BYHOUR=7;BYMINUTE=0", CatchUp: jobs.RunOnce, Grace: 12 * time.Hour})
}

// Sweep sends the reminders that are due and returns how many people it told. A trip's start is a day
// without a zone; "today" is the server's UTC date, so a reminder can be a few hours early or late for
// a family far from UTC.
func (s *Service) Sweep(ctx context.Context, now time.Time) (int, error) {
	if s.DB == nil || s.Notify == nil {
		return 0, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM groups WHERE archived_at IS NULL ORDER BY id`)
	if err != nil {
		return 0, err
	}
	var gs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		gs = append(gs, id)
	}
	rows.Close()
	told := 0
	for _, g := range gs {
		n, err := s.sweepGroup(ctx, g, now)
		told += n
		if err != nil {
			return told, err
		}
	}
	return told, nil
}

func (s *Service) sweepGroup(ctx context.Context, group string, now time.Time) (int, error) {
	recs, err := s.Records.ListUnfiltered(ctx, group, Family)
	if err != nil {
		return 0, err
	}
	today := now.UTC().Format("2006-01-02")
	told := 0
	for _, r := range recs {
		if str(r.Payload, "type") != typeTrip || r.Payload["archived"] == true {
			continue
		}
		t := tripOf(r)
		if t.Start == "" || t.Start < today {
			continue
		}
		if err := s.sweepDocuments(ctx, group, t, recs, today, &told); err != nil {
			return told, err
		}
		kind, days := "", 0
		switch t.Start {
		case addDays(today, dayBefore):
			kind, days = "day", dayBefore
		case addDays(today, weekAhead):
			kind, days = "week", weekAhead
		default:
			continue
		}
		for _, m := range append([]string{t.Owner}, t.Travelers...) {
			acc, ok := s.accountOf(ctx, group, m)
			if !ok {
				continue
			}
			done, err := s.nudged(ctx, t.ID, acc, kind)
			if err != nil {
				return told, err
			}
			if done {
				continue
			}
			preview := fmt.Sprintf("%s starts in %d days", t.Name, days)
			if days == 1 {
				preview = fmt.Sprintf("%s starts tomorrow", t.Name)
			}
			if _, _, err := s.Notify.Notify(ctx, notify.Notice{GroupID: group, AccountID: acc, Category: Family, RecordRef: t.ID, Priority: notify.Normal, Preview: preview}); err != nil {
				return told, err
			}
			if _, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO trip_nudges (trip_id, account_id, kind, group_id, sent_at) VALUES (?, ?, ?, ?, ?)`,
				t.ID, acc, kind, group, now.UTC().Format(time.RFC3339Nano)); err != nil {
				return told, err
			}
			told++
		}
	}
	return told, nil
}

// accountOf is the account of an active member of the group.
func (s *Service) accountOf(ctx context.Context, group, member string) (string, bool) {
	var acc string
	err := s.DB.QueryRowContext(ctx, `SELECT account_id FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL
		AND NOT (suspended_at IS NOT NULL AND (suspended_until IS NULL OR suspended_until > ?))`, member, group, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&acc)
	return acc, err == nil
}

func (s *Service) nudged(ctx context.Context, trip, account, kind string) (bool, error) {
	var x int
	err := s.DB.QueryRowContext(ctx, `SELECT 1 FROM trip_nudges WHERE trip_id = ? AND account_id = ? AND kind = ?`, trip, account, kind).Scan(&x)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

func addDays(day string, n int) string {
	t, err := time.Parse("2006-01-02", day)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 0, n).Format("2006-01-02")
}

// Travel document reminders (S32 task 6, Proposed). A booking may carry the day a document runs out. When
// the trip is within sixty days, the people who may read that booking are told once if the document runs
// out within 180 days of the trip's last day, a rule of thumb that not every country uses. The notice
// names the trip only: never the booking, the number or the date. Each person is told once for each
// booking and date, so a changed date is told again.
const (
	documentWindow = 180
	documentLead   = 60
)

func (s *Service) sweepDocuments(ctx context.Context, group string, t Trip, recs []records.Record, today string, told *int) error {
	if t.Start > addDays(today, documentLead) {
		return nil
	}
	last := t.End
	if last == "" {
		last = t.Start
	}
	for _, r := range recs {
		if str(r.Payload, "type") != typeBooking || str(r.Payload, "trip") != t.ID {
			continue
		}
		exp := str(r.Payload, "expires")
		if exp == "" || exp > addDays(last, documentWindow) {
			continue
		}
		preview := fmt.Sprintf("%s: a travel document expires soon, check if it needs renewing", t.Name)
		if exp < last {
			preview = fmt.Sprintf("%s: a travel document will have expired by the end of the trip", t.Name)
		}
		kind := "doc:" + r.ID + ":" + exp
		for _, m := range r.Audience.IDs {
			acc, ok := s.accountOf(ctx, group, m)
			if !ok {
				continue
			}
			done, err := s.nudged(ctx, t.ID, acc, kind)
			if err != nil {
				return err
			}
			if done {
				continue
			}
			if _, _, err := s.Notify.Notify(ctx, notify.Notice{GroupID: group, AccountID: acc, Category: Family, RecordRef: t.ID, Priority: notify.Normal, Preview: preview}); err != nil {
				return err
			}
			if _, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO trip_nudges (trip_id, account_id, kind, group_id, sent_at) VALUES (?, ?, ?, ?, ?)`,
				t.ID, acc, kind, group, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
				return err
			}
			*told++
		}
	}
	return nil
}
