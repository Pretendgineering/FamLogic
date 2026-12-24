package health

import (
	"context"
	"database/sql"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/settings"
)

// Refill reminders (spec 06AS). A person who gave a medicine a refill day hears about it a week
// before and when it is overdue, once each per refill day, unless they turned it off. Only the
// person who keeps the medicine is ever told. The notice carries the area and an opaque
// reference, never the medicine's name, so nothing about it shows on a lock screen.
const (
	RefillJobKind   = "health.refill_reminders"
	RefillSourceKey = "health.refill_reminders"
	RefillSetting   = "health.refill_reminders"
	// RefillLead is how many days before the refill day the first reminder comes (Proposed).
	RefillLead = 7
)

// Notifier tells one person something (the notifications outbox).
type Notifier interface {
	Notify(ctx context.Context, n notify.Notice) (notify.Outcome, int, error)
}

// SettingsReader reads one membership's setting.
type SettingsReader interface {
	Get(ctx context.Context, key, groupID, membershipID string) (settings.Resolved, error)
}

// Register adds the daily sweep to the job engine; call it before the loop starts.
func (s *Service) Register(e *jobs.Engine) {
	e.Register(RefillJobKind, func(ctx context.Context, r jobs.Run) error {
		_, err := s.SweepRefills(ctx, s.now())
		return err
	})
}

// EnsureRefillSource creates or refreshes the daily check (07:30 UTC).
func (s *Service) EnsureRefillSource(ctx context.Context, e *jobs.Engine) error {
	return e.Put(ctx, jobs.Source{Key: RefillSourceKey, Kind: RefillJobKind, Start: "2026-01-05T07:30:00", Zone: "UTC",
		Rule: "FREQ=DAILY;BYHOUR=7;BYMINUTE=30", CatchUp: jobs.RunOnce, Grace: 24 * time.Hour})
}

// SweepRefills sends the reminders that are due and returns how many people it told.
func (s *Service) SweepRefills(ctx context.Context, now time.Time) (int, error) {
	if s.Notify == nil || s.DB == nil {
		return 0, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM groups WHERE archived_at IS NULL ORDER BY id`)
	if err != nil {
		return 0, err
	}
	var groups []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		groups = append(groups, id)
	}
	rows.Close()
	told := 0
	for _, g := range groups {
		n, err := s.sweepGroupRefills(ctx, g, now)
		if err != nil {
			return told, err
		}
		told += n
	}
	return told, nil
}

func (s *Service) sweepGroupRefills(ctx context.Context, group string, now time.Time) (int, error) {
	recs, err := s.Records.ListUnfiltered(ctx, group, Family)
	if err != nil {
		return 0, err
	}
	today := now.UTC().Format("2006-01-02")
	soon := now.UTC().AddDate(0, 0, RefillLead).Format("2006-01-02")
	told := 0
	for _, r := range recs {
		if str(r.Payload, "type") != typeMedicine {
			continue
		}
		m := medicineOf(r)
		if m.RefillOn == "" || (m.StoppedOn != "" && m.StoppedOn <= today) {
			continue
		}
		stage := ""
		switch {
		case m.RefillOn < today:
			stage = "overdue"
		case m.RefillOn <= soon:
			stage = "soon"
		default:
			continue
		}
		var account string
		var gone int
		err := s.DB.QueryRowContext(ctx, `SELECT account_id, removed_at IS NOT NULL OR (suspended_at IS NOT NULL AND (suspended_until IS NULL OR suspended_until > ?))
			FROM memberships WHERE id = ? AND group_id = ?`, now.UTC().Format(time.RFC3339Nano), r.OwnerID, group).Scan(&account, &gone)
		if err == sql.ErrNoRows || (err == nil && gone != 0) {
			continue
		} else if err != nil {
			return told, err
		}
		if s.Settings != nil {
			if rs, err := s.Settings.Get(ctx, RefillSetting, group, r.OwnerID); err != nil {
				return told, err
			} else if on, _ := rs.Value.(bool); !on {
				continue
			}
		}
		var one int
		err = s.DB.QueryRowContext(ctx, `SELECT 1 FROM health_refill_reminders WHERE medicine_id = ? AND account_id = ? AND refill_on = ? AND stage = ?`,
			m.ID, account, m.RefillOn, stage).Scan(&one)
		if err == nil {
			continue
		} else if err != sql.ErrNoRows {
			return told, err
		}
		if _, _, err := s.Notify.Notify(ctx, notify.Notice{GroupID: group, AccountID: account, Category: Family, RecordRef: m.ID, Priority: notify.Normal}); err != nil {
			return told, err
		}
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO health_refill_reminders (medicine_id, account_id, refill_on, stage, group_id, sent_at) VALUES (?, ?, ?, ?, ?, ?)`,
			m.ID, account, m.RefillOn, stage, group, now.UTC().Format(time.RFC3339Nano)); err != nil {
			return told, err
		}
		told++
	}
	return told, nil
}
