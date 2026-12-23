package tasks

import (
	"context"
	"fmt"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/notify"
)

// Reminder limits (Proposed, the same as calendar events): up to five per task, each from the due time back to a week before.
const (
	MaxReminders    = 5
	MaxLeadMinutes  = 7 * 24 * 60
	SweepEvery      = 5 * time.Minute
	reminderHorizon = 8 * 24 * time.Hour
)

// ReminderJobKind and ReminderSourceKey name the sweep on the job engine.
const (
	ReminderJobKind   = "tasks.reminders"
	ReminderSourceKey = "tasks:reminders"
)

func checkReminders(l []int) error {
	if len(l) > MaxReminders {
		return fmt.Errorf("%w: up to %d reminders per task", ErrBad, MaxReminders)
	}
	seen := map[int]bool{}
	for _, m := range l {
		if m < 0 || m > MaxLeadMinutes || seen[m] {
			return fmt.Errorf("%w: each reminder is a different number of minutes before, up to a week", ErrBad)
		}
		seen[m] = true
	}
	return nil
}

// Notifier is what reminders are sent through (the notification outbox).
type Notifier interface {
	Notify(ctx context.Context, n notify.Notice) (notify.Outcome, int, error)
}

// Register puts the sweep on the job engine's handler list. Call it before the engine's loop starts.
func (s *Service) Register(e *jobs.Engine) {
	e.Register(ReminderJobKind, func(ctx context.Context, r jobs.Run) error {
		_, err := s.SweepReminders(ctx, s.now())
		return err
	})
}

// EnsureReminderSource creates or refreshes the recurring sweep.
func (s *Service) EnsureReminderSource(ctx context.Context, e *jobs.Engine) error {
	var minutes, hours string
	for m := 0; m < 60; m += int(SweepEvery / time.Minute) {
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
	return e.Put(ctx, jobs.Source{Key: ReminderSourceKey, Kind: ReminderJobKind, Start: "2026-01-01T00:00:00", Zone: "UTC",
		Rule: "FREQ=DAILY;BYHOUR=" + hours + ";BYMINUTE=" + minutes, CatchUp: jobs.RunOnce, Grace: SweepEvery})
}

// followsDay says whether a reminder may go to someone whose kind of day is kind ("" when unknown: it is sent).
func (t Task) followsDay(kind string) bool {
	if kind == "" {
		return true
	}
	for _, k := range t.ExceptKinds {
		if k == kind {
			return false
		}
	}
	if len(t.OnlyKinds) == 0 {
		return true
	}
	for _, k := range t.OnlyKinds {
		if k == kind {
			return true
		}
	}
	return false
}

func (s *Service) kindFor(ctx context.Context, group, member, day string) string {
	if s.Kind == nil {
		return ""
	}
	k, _, err := s.Kind(ctx, group, member, day)
	if err != nil {
		return ""
	}
	return k
}

// SweepReminders sends every reminder that has come due for an open task that is not yet due, once per person. A reminder goes to the people the
// task is assigned to, or to its owner when nobody is. It returns how many people it told.
func (s *Service) SweepReminders(ctx context.Context, now time.Time) (int, error) {
	if s.Notify == nil {
		return 0, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM groups`)
	if err != nil {
		return 0, err
	}
	var groups []string
	for rows.Next() {
		var g string
		if err := rows.Scan(&g); err != nil {
			rows.Close()
			return 0, err
		}
		groups = append(groups, g)
	}
	rows.Close()
	sent := 0
	for _, g := range groups {
		recs, err := s.Records.ListUnfiltered(ctx, g, Family)
		if err != nil {
			return sent, err
		}
		for _, r := range recs {
			t := fromRecord(r)
			if t.Status != StatusOpen || len(t.Reminders) == 0 || t.Due == "" {
				continue
			}
			due, err := time.Parse(time.RFC3339, t.Due)
			if err != nil || !due.After(now) || due.After(now.Add(reminderHorizon)) {
				continue
			}
			who := t.Assignees
			if len(who) == 0 {
				who = []string{t.Owner}
			}
			for _, lead := range t.Reminders {
				if due.Add(-time.Duration(lead) * time.Minute).After(now) {
					continue
				}
				for _, m := range who {
					n, err := s.remind(ctx, g, t, due, lead, m)
					sent += n
					if err != nil {
						return sent, err
					}
				}
			}
		}
	}
	return sent, nil
}

func (s *Service) remind(ctx context.Context, group string, t Task, due time.Time, lead int, member string) (int, error) {
	var account string
	if err := s.DB.QueryRowContext(ctx, `SELECT account_id FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, member, group).Scan(&account); err != nil {
		return 0, nil // someone who has left is not reminded
	}
	held := !t.followsDay(s.kindFor(ctx, group, member, due.In(s.zoneOf(ctx, group, member)).Format("2006-01-02")))
	h := 0
	if held {
		h = 1
	}
	res, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO task_reminders_sent (task_id, due, lead_minutes, member_id, sent_at, held) VALUES (?, ?, ?, ?, ?, ?)`,
		t.ID, t.Due, lead, member, s.now().Format(time.RFC3339Nano), h)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 || held {
		return 0, nil // already handled, or held for the person's kind of day and kept for them to see
	}
	if _, _, err := s.Notify.Notify(ctx, notify.Notice{GroupID: group, AccountID: account, Category: Family, RecordRef: t.ID}); err != nil {
		_, _ = s.DB.ExecContext(ctx, `DELETE FROM task_reminders_sent WHERE task_id = ? AND due = ? AND lead_minutes = ? AND member_id = ?`, t.ID, t.Due, lead, member)
		return 0, err
	}
	return 1, nil
}

// HeldReminders lists the due times (newest first, up to 30) whose reminders were held back for the signed-in person's kind of day.
func (s *Service) HeldReminders(ctx context.Context, a Actor, taskID string) ([]string, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return []string{}, nil
	}
	if _, err := s.Get(ctx, a, taskID); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT due FROM task_reminders_sent WHERE task_id = ? AND member_id = ? AND held = 1 ORDER BY due DESC LIMIT 30`, taskID, me)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// zoneOf is the person's home time zone, UTC when unknown.
func (s *Service) zoneOf(ctx context.Context, group, member string) *time.Location {
	if s.Zone != nil {
		if z := s.Zone(ctx, group, member); z != "" {
			if l, err := time.LoadLocation(z); err == nil {
				return l
			}
		}
	}
	return time.UTC
}
