package pantry

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Notifier sends one notice to one person.
type Notifier interface {
	Notify(ctx context.Context, n notify.Notice) (notify.Outcome, int, error)
}

// ReminderJob and ReminderSource name the daily sweep on the job engine.
const (
	ReminderJob    = "pantry.remind"
	ReminderSource = "pantry.remind"
)

// Reminder says how many days ahead the actor wants a use-by notice, or 0 for none (the default).
func (s *Service) Reminder(ctx context.Context, a records.Actor) (int, error) {
	me, err := s.me(ctx, a)
	if err != nil {
		return 0, err
	}
	var d int
	err = s.DB.QueryRowContext(ctx, `SELECT days FROM pantry_reminders WHERE group_id = ? AND member_id = ?`, a.GroupID, me).Scan(&d)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return d, err
}

// SetReminder sets the actor's own reminder, 0 to 30 days ahead; 0 switches it off. It needs only the
// right to view the pantry, because it changes nothing but what that person is told.
func (s *Service) SetReminder(ctx context.Context, a records.Actor, days int) (int, error) {
	me, err := s.me(ctx, a)
	if err != nil {
		return 0, err
	}
	if !s.may(ctx, a, "view") {
		return 0, ErrNotAllowed
	}
	if days < 0 || days > 30 {
		return 0, fmt.Errorf("%w: 0 to 30 days", ErrBad)
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO pantry_reminders (group_id, member_id, days) VALUES (?, ?, ?) ON CONFLICT(group_id, member_id) DO UPDATE SET days = excluded.days`, a.GroupID, me, days); err != nil {
		return 0, err
	}
	return days, nil
}

// Remind sends each person who asked for it one notice for the day when a batch is due within their
// chosen days or already past its date. The notice only says that some food is due soon, so nothing
// about what is in the pantry shows on a lock screen. A person who may no longer view the pantry, or
// who has left, is skipped. Returns how many notices went out.
func (s *Service) Remind(ctx context.Context, n Notifier) (int, error) {
	if n == nil {
		return 0, nil
	}
	day := s.now().UTC().Format("2006-01-02")
	rows, err := s.DB.QueryContext(ctx, `SELECT r.group_id, r.member_id, m.account_id, r.days FROM pantry_reminders r
		JOIN memberships m ON m.id = r.member_id AND m.group_id = r.group_id AND m.removed_at IS NULL WHERE r.days > 0`)
	if err != nil {
		return 0, err
	}
	type want struct {
		group, member, account string
		days                   int
	}
	var all []want
	for rows.Next() {
		var w want
		if err := rows.Scan(&w.group, &w.member, &w.account, &w.days); err != nil {
			rows.Close()
			return 0, err
		}
		all = append(all, w)
	}
	rows.Close()
	sent := 0
	for _, w := range all {
		var done int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM pantry_reminders_sent WHERE group_id = ? AND member_id = ? AND day = ?`, w.group, w.member, day).Scan(&done); err != nil || done > 0 {
			continue
		}
		lots, err := s.Lots(ctx, records.Actor{AccountID: w.account, GroupID: w.group}, w.days)
		if err != nil || len(lots) == 0 {
			continue
		}
		if _, _, err := n.Notify(ctx, notify.Notice{GroupID: w.group, AccountID: w.account, Category: Area, RecordRef: "use-by:" + day, Priority: notify.Normal, Preview: "Some food in the pantry is due soon."}); err != nil {
			continue
		}
		if _, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO pantry_reminders_sent (group_id, member_id, day) VALUES (?, ?, ?)`, w.group, w.member, day); err != nil {
			return sent, err
		}
		sent++
	}
	// Forget old days so the table does not grow without end.
	_, _ = s.DB.ExecContext(ctx, `DELETE FROM pantry_reminders_sent WHERE day < ?`, s.now().UTC().AddDate(0, 0, -7).Format("2006-01-02"))
	return sent, nil
}

// Register adds the daily job to the engine.
func (s *Service) Register(e *jobs.Engine, n Notifier) {
	e.Register(ReminderJob, func(ctx context.Context, r jobs.Run) error {
		_, err := s.Remind(ctx, n)
		return err
	})
}

// EnsureReminderSource creates or refreshes the daily sweep (07:00 UTC). One missed while the server
// was down runs once when it comes back.
func EnsureReminderSource(ctx context.Context, e *jobs.Engine) error {
	return e.Put(ctx, jobs.Source{Key: ReminderSource, Kind: ReminderJob, Start: "2026-01-01T07:00:00", Zone: "UTC",
		Rule: "FREQ=DAILY;BYHOUR=7;BYMINUTE=0", CatchUp: jobs.RunOnce, Grace: 24 * time.Hour})
}
