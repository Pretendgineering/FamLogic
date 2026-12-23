package calendar

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/notify"
)

// Reminder limits (proposed): up to five reminders per event, each from the
// moment it starts back to a week before.
const (
	MaxReminders   = 5
	MaxLeadMinutes = 7 * 24 * 60
	// SweepEvery is how often reminders are looked for, so one can arrive up to
	// this much after its time.
	SweepEvery = 5 * time.Minute
	// reminderHorizon is how far ahead the sweep looks; it must exceed MaxLeadMinutes.
	reminderHorizon = 8 * 24 * time.Hour
)

// ReminderJobKind and ReminderSourceKey name the sweep on the job engine.
const (
	ReminderJobKind   = "calendar.reminders"
	ReminderSourceKey = "calendar:reminders"
)

func checkReminders(l []int) error {
	if len(l) > MaxReminders {
		return fmt.Errorf("%w: up to %d reminders per event", ErrBad, MaxReminders)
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

// Register puts the reminder sweep on the job engine's handler list and keeps
// its source in place. Call it before the engine's loop starts.
func (s *Service) Register(e *jobs.Engine) {
	e.Register(ReminderJobKind, func(ctx context.Context, r jobs.Run) error {
		_, err := s.SweepReminders(ctx, s.now())
		return err
	})
	e.Register(SourceJobKind, func(ctx context.Context, r jobs.Run) error {
		_, err := s.SyncDue(ctx, s.now())
		return err
	})
}

// EnsureReminderSource creates or refreshes the recurring sweep. Missed
// sweeps collapse into one when the server was down: the sweep looks at what
// is due now, not at a particular minute.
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

// SweepReminders sends every reminder that has come due for an occurrence that
// has not started, once per person (a stored mark makes repeats and restarts
// harmless). It returns how many people it told. Recipients are the event's
// organiser and its invitees who have not said they are not attending that
// date (proposed; per-person choices come with notification preferences).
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
	sent, err := s.sweepRSVP(ctx, now)
	if err != nil {
		return sent, err
	}
	lb, err := s.sweepLeaveBy(ctx, now)
	sent += lb
	if err != nil {
		return sent, err
	}
	for _, g := range groups {
		recs, err := s.Records.ListUnfiltered(ctx, g, Family)
		if err != nil {
			return sent, err
		}
		for _, r := range recs {
			if str(r.Payload, "kind") != kindEvent {
				continue
			}
			ev := eventOf(r)
			if len(ev.Reminders) == 0 {
				continue
			}
			inst, err := ev.instances(now.Add(-SweepEvery), now.Add(reminderHorizon))
			if err != nil {
				continue
			}
			for _, in := range inst {
				for _, lead := range ev.Reminders {
					// Due once its time has come, until the date starts. An
					// at-start reminder may arrive up to one sweep late.
					if in.Start.Add(-time.Duration(lead) * time.Minute).After(now) {
						continue
					}
					if !in.Start.After(now) && (lead != 0 || now.Sub(in.Start) >= SweepEvery) {
						continue
					}
					n, err := s.remind(ctx, g, ev, in, lead)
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

func (s *Service) remind(ctx context.Context, group string, ev Event, in Instance, lead int) (int, error) {
	who, err := s.reminderRecipients(ctx, ev, in.OccurrenceKey)
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, m := range who {
		held := !ev.followsDay(s.kindFor(ctx, group, m.member, in.Start.Format("2006-01-02")))
		res, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO calendar_reminders_sent (event_id, occurrence, lead_minutes, member_id, sent_at, held) VALUES (?, ?, ?, ?, ?, ?)`,
			ev.ID, in.OccurrenceKey, lead, m.member, s.now().Format(time.RFC3339Nano), b2i(held))
		if err != nil {
			return sent, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			continue // already sent
		}
		if held {
			continue // kept for the person to see, never sent
		}
		if _, _, err := s.Notify.Notify(ctx, notify.Notice{GroupID: group, AccountID: m.account, Category: Family, RecordRef: ev.ID}); err != nil {
			// Forget the mark so the next sweep tries again.
			_, _ = s.DB.ExecContext(ctx, `DELETE FROM calendar_reminders_sent WHERE event_id = ? AND occurrence = ? AND lead_minutes = ? AND member_id = ?`, ev.ID, in.OccurrenceKey, lead, m.member)
			return sent, err
		}
		sent++
	}
	return sent, nil
}

type person struct{ member, account string }

func (s *Service) reminderRecipients(ctx context.Context, ev Event, occurrence string) ([]person, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT member_id, occurrence, response FROM calendar_invites WHERE event_id = ? AND (occurrence = '' OR occurrence = ?)`, ev.ID, occurrence)
	if err != nil {
		return nil, err
	}
	answer := map[string]string{}
	var ids []string
	for rows.Next() {
		var m, occ, resp string
		if err := rows.Scan(&m, &occ, &resp); err != nil {
			rows.Close()
			return nil, err
		}
		if _, ok := answer[m]; !ok {
			ids = append(ids, m)
		}
		if occ != "" || answer[m] == "" {
			answer[m] = resp
		}
	}
	rows.Close()
	want := []string{ev.Owner}
	for _, m := range ids {
		if answer[m] != NotAttending {
			want = append(want, m)
		}
	}
	sort.Strings(want[1:])
	var out []person
	for _, m := range want {
		var acc string
		err := s.DB.QueryRowContext(ctx, `SELECT account_id FROM memberships WHERE id = ? AND removed_at IS NULL`, m).Scan(&acc)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, person{m, acc})
	}
	return out, nil
}

// followsDay says whether a reminder may go to someone whose kind of day is kind ("" when unknown: it is sent).
func (e Event) followsDay(kind string) bool {
	if kind == "" {
		return true
	}
	for _, k := range e.ExceptKinds {
		if k == kind {
			return false
		}
	}
	if len(e.OnlyKinds) == 0 {
		return true
	}
	for _, k := range e.OnlyKinds {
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

// HeldReminders lists the days (newest first, up to 30) on which the person's own reminders for an event were held back for their kind of day.
func (s *Service) HeldReminders(ctx context.Context, a Actor, eventID string) ([]string, error) {
	var member string
	if err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, a.GroupID, a.AccountID).Scan(&member); err != nil {
		return []string{}, nil
	}
	if _, err := s.GetEvent(ctx, a, eventID); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT substr(occurrence, 1, 10) AS d FROM calendar_reminders_sent WHERE event_id = ? AND member_id = ? AND held = 1 ORDER BY d DESC LIMIT 30`, eventID, member)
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
