package dayprofiles

import (
	"context"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// HandoverJobKind and HandoverSourceKey name the daily handover check.
const (
	HandoverJobKind   = "dayprofiles.handover"
	HandoverSourceKey = "dayprofiles.handover"
)

// HandoverNotifier is what a handover reminder needs from the notice outbox.
type HandoverNotifier interface {
	Notify(ctx context.Context, n notify.Notice) (notify.Outcome, int, error)
}

// Register adds the daily handover check to the job engine.
func (s *Service) Register(e *jobs.Engine) {
	e.Register(HandoverJobKind, func(ctx context.Context, r jobs.Run) error {
		_, err := s.SweepHandovers(ctx, s.now())
		return err
	})
}

// EnsureHandoverSource creates or refreshes the daily check (16:00 UTC). A check missed while the server was
// down runs once when it comes back.
func (s *Service) EnsureHandoverSource(ctx context.Context, e *jobs.Engine) error {
	return e.Put(ctx, jobs.Source{Key: HandoverSourceKey, Kind: HandoverJobKind, Start: "2026-01-05T16:00:00", Zone: "UTC",
		Rule: "FREQ=DAILY;BYHOUR=16;BYMINUTE=0", CatchUp: jobs.RunOnce, Grace: 12 * time.Hour})
}

// SweepHandovers reminds, the day before, that a person's kind of day changes into or out of a handover kind
// (a change of home). The notice carries no words about the day, only the person it is about, so nothing
// leaks into a notification preview. It goes to the person and to people who may set days for them, which is
// exactly who can read that person's days, and to nobody else. It returns how many people were told.
func (s *Service) SweepHandovers(ctx context.Context, now time.Time) (int, error) {
	if s.Notify == nil {
		return 0, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT group_id FROM day_profiles WHERE handover = 1 AND retired_at IS NULL ORDER BY group_id`)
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
	told := 0
	for _, g := range groups {
		n, err := s.sweepGroupHandovers(ctx, g, now)
		told += n
		if err != nil {
			return told, err
		}
	}
	return told, nil
}

func (s *Service) sweepGroupHandovers(ctx context.Context, group string, now time.Time) (int, error) {
	hand := map[string]bool{}
	hr, err := s.DB.QueryContext(ctx, `SELECT id FROM day_profiles WHERE group_id = ? AND handover = 1 AND retired_at IS NULL`, group)
	if err != nil {
		return 0, err
	}
	for hr.Next() {
		var id string
		if err := hr.Scan(&id); err != nil {
			hr.Close()
			return 0, err
		}
		hand[id] = true
	}
	hr.Close()
	type member struct{ id, account string }
	mr, err := s.DB.QueryContext(ctx, `SELECT id, account_id FROM memberships WHERE group_id = ? AND removed_at IS NULL
		AND NOT (suspended_at IS NOT NULL AND (suspended_until IS NULL OR suspended_until > ?)) ORDER BY id`, group, now.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return 0, err
	}
	var members []member
	for mr.Next() {
		var m member
		if err := mr.Scan(&m.id, &m.account); err != nil {
			mr.Close()
			return 0, err
		}
		members = append(members, m)
	}
	mr.Close()
	today := now.UTC().Format(day)
	tomorrow := now.UTC().AddDate(0, 0, 1).Format(day)
	told := 0
	for _, subject := range members {
		kinds, err := s.KindsFor(ctx, group, subject.id, today, 2)
		if err != nil {
			return told, err
		}
		from, to := kinds[today], kinds[tomorrow]
		if from == to || !(hand[from] || hand[to]) {
			continue
		}
		for _, who := range members {
			a := records.Actor{AccountID: who.account, GroupID: group}
			if who.id != subject.id && !s.may(ctx, a, "assign") {
				continue // only people who can read the day hear about it
			}
			if !s.may(ctx, a, "view") {
				continue
			}
			res, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO day_handover_notices (subject_id, day, account_id, group_id, sent_at) VALUES (?, ?, ?, ?, ?)`,
				subject.id, tomorrow, who.account, group, now.UTC().Format(time.RFC3339Nano))
			if err != nil {
				return told, err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				continue
			}
			if _, _, err := s.Notify.Notify(ctx, notify.Notice{GroupID: group, AccountID: who.account, Category: Area, RecordRef: subject.id, Priority: notify.Normal}); err != nil {
				return told, err
			}
			told++
		}
	}
	return told, nil
}
