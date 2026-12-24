package ledger

import (
	"context"
	"database/sql"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Subscription reminders (S28, spec 06AV). A daily sweep tells a person when a trial ends, a renewal comes
// round, a cancel-by day is close and a review is due. It reads each person's subscriptions as that person,
// through the same calls the screen uses, so it sees exactly what they may see: their own ledger and the
// family's subscriptions if the Family bills area reaches them. Nobody is told about anything they cannot
// open. The notice says only what kind of thing it is: never the name, the provider or the price, because
// a lock screen is not private. Each person is told once for each date, so a changed date is told again.
// Anyone can mute Budget or set quiet hours in My notifications. Nothing is ever cancelled by a reminder.
const (
	SweepKind      = "ledger.subscription_sweep"
	SweepSourceKey = "ledger.subscription_sweep"
	// Proposed lead times, in days before the date.
	trialLead  = 3
	cancelLead = 3
	renewLead  = 3
)

// Notifier tells one person something (the notifications outbox).
type Notifier interface {
	Notify(ctx context.Context, n notify.Notice) (notify.Outcome, int, error)
}

// Register adds the sweep to the job engine; call it before the loop starts. Each service (the personal
// ledger and the family's bills) registers its own kind.
func (s *Service) Register(e *jobs.Engine) {
	e.Register(s.sweepKind(), func(ctx context.Context, r jobs.Run) error {
		now := time.Now()
		if _, err := s.SweepReminders(ctx, now); err != nil {
			return err
		}
		_, err := s.SweepChores(ctx, now)
		return err
	})
}

func (s *Service) sweepKind() string {
	if s.Household {
		return SweepKind + ".family"
	}
	return SweepKind
}

// EnsureSource creates or refreshes the daily sweep (07:00 UTC). A sweep missed while the server was down
// runs once when it comes back.
func (s *Service) EnsureSource(ctx context.Context, e *jobs.Engine) error {
	return e.Put(ctx, jobs.Source{Key: s.sweepKind(), Kind: s.sweepKind(), Start: "2026-01-05T07:00:00", Zone: "UTC",
		Rule: "FREQ=DAILY;BYHOUR=7;BYMINUTE=0", CatchUp: jobs.RunOnce, Grace: 12 * time.Hour})
}

type reminder struct{ sub, kind, key, preview string }

// remindersFor lists what a person should be told about today, from subscriptions they can read.
func remindersFor(views []SubscriptionView, today time.Time) []reminder {
	var out []reminder
	for _, v := range views {
		if v.State == SubCancelled {
			continue
		}
		if d, ok := day(v.TrialEnds); ok && !d.Before(today) && !d.After(today.AddDate(0, 0, trialLead)) {
			out = append(out, reminder{v.ID, "trial", v.TrialEnds, "A trial is ending soon"})
		}
		if d, ok := day(v.CancelBy); ok && !d.Before(today) && !d.After(today.AddDate(0, 0, cancelLead)) {
			out = append(out, reminder{v.ID, "cancel", v.CancelBy, "A cancel-by date is close"})
		}
		// A weekly renewal comes round too often to be worth a notice.
		if d, ok := day(v.NextRenewal); ok && v.Cycle != "weekly" && !d.Before(today) && !d.After(today.AddDate(0, 0, renewLead)) {
			out = append(out, reminder{v.ID, "renew", v.NextRenewal, "A subscription renews soon"})
		}
		for _, f := range v.Flags {
			if f == "review_due" {
				out = append(out, reminder{v.ID, "review", v.LastReviewed + "|" + v.Review, "A subscription is due for a look"})
			}
		}
	}
	return out
}

// SweepReminders sends the reminders that are due and returns how many notices it sent. "Today" is the server's
// UTC date, so a reminder can be a few hours early or late for a family far from UTC.
func (s *Service) SweepReminders(ctx context.Context, now time.Time) (int, error) {
	if s.DB == nil || s.Notify == nil {
		return 0, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT g.id, m.account_id FROM groups g JOIN memberships m ON m.group_id = g.id
		WHERE g.archived_at IS NULL AND m.removed_at IS NULL
		AND NOT (m.suspended_at IS NOT NULL AND (m.suspended_until IS NULL OR m.suspended_until > ?))
		ORDER BY g.id, m.account_id`, now.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return 0, err
	}
	type pair struct{ group, account string }
	var all []pair
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.group, &p.account); err != nil {
			rows.Close()
			return 0, err
		}
		all = append(all, p)
	}
	rows.Close()
	told := 0
	today := time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day(), 0, 0, 0, 0, time.UTC)
	for _, p := range all {
		if s.Enabled != nil {
			if on, err := s.Enabled(ctx, p.group, Tool); err != nil || !on {
				continue
			}
		}
		a := records.Actor{AccountID: p.account, GroupID: p.group}
		// A person with no view of the family's bills simply gets an empty list.
		subs, _, err := s.loadSubs(ctx, a)
		if err != nil {
			continue
		}
		views, _ := s.subViewsAt(subs, today)
		for _, r := range remindersFor(views, today) {
			done, err := s.nudged(ctx, r, p.account)
			if err != nil {
				return told, err
			}
			if done {
				continue
			}
			if _, _, err := s.Notify.Notify(ctx, notify.Notice{GroupID: p.group, AccountID: p.account, Category: s.family(), RecordRef: r.sub, Priority: notify.Normal, Preview: r.preview}); err != nil {
				return told, err
			}
			if _, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO subscription_nudges (subscription_id, account_id, kind, key, group_id, sent_at) VALUES (?, ?, ?, ?, ?, ?)`,
				r.sub, p.account, r.kind, r.key, p.group, now.UTC().Format(time.RFC3339Nano)); err != nil {
				return told, err
			}
			told++
		}
	}
	return told, nil
}

func (s *Service) nudged(ctx context.Context, r reminder, account string) (bool, error) {
	var x int
	err := s.DB.QueryRowContext(ctx, `SELECT 1 FROM subscription_nudges WHERE subscription_id = ? AND account_id = ? AND kind = ? AND key = ?`, r.sub, account, r.kind, r.key).Scan(&x)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}
