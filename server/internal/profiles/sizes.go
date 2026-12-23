package profiles

import (
	"context"
	"database/sql"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/settings"
)

// Size reminders (spec 06AP, IDEA-142). Clothing and shoe sizes record when
// each was last changed. When one is old, the people who look after the card
// get a gentle reminder, unless they turned reminders off. Proposed: a size is
// out of date after six months, and each person hears about a card at most once
// every three months.
const (
	SizeJobKind   = "profiles.size_reminders"
	SizeSourceKey = "profiles.size_reminders"
	// SizeStaleAfter is how old a size must be before it is called out of date.
	SizeStaleAfter = 183 * 24 * time.Hour
	// SizeRepeat is the least time between two reminders to one person about one card.
	SizeRepeat = 90 * 24 * time.Hour
	// SizeSetting is the membership setting that turns the reminders off.
	SizeSetting = "profiles.size_reminders"
)

// Notifier tells one person something (the notifications outbox).
type Notifier interface {
	Notify(ctx context.Context, n notify.Notice) (notify.Outcome, int, error)
}

// SettingsReader reads one membership's setting.
type SettingsReader interface {
	Get(ctx context.Context, key, groupID, membershipID string) (settings.Resolved, error)
}

// Register adds the weekly sweep to the job engine; call it before the loop starts.
func (s *Service) Register(e *jobs.Engine) {
	e.Register(SizeJobKind, func(ctx context.Context, r jobs.Run) error {
		_, err := s.SweepSizes(ctx, s.nowTime())
		return err
	})
	e.Register(VaccineJobKind, func(ctx context.Context, r jobs.Run) error {
		_, err := s.SweepVaccines(ctx, s.nowTime())
		return err
	})
}

// EnsureSizeSource creates or refreshes the weekly sweep (Monday, 09:00 UTC). A
// sweep missed while the server was down runs once when it comes back.
func (s *Service) EnsureSizeSource(ctx context.Context, e *jobs.Engine) error {
	return e.Put(ctx, jobs.Source{Key: SizeSourceKey, Kind: SizeJobKind, Start: "2026-01-05T09:00:00", Zone: "UTC",
		Rule: "FREQ=WEEKLY;BYDAY=MO;BYHOUR=9;BYMINUTE=0", CatchUp: jobs.RunOnce, Grace: 24 * time.Hour})
}

// EnsureVaccineSource creates or refreshes the daily vaccine check (07:00 UTC).
func (s *Service) EnsureVaccineSource(ctx context.Context, e *jobs.Engine) error {
	return e.Put(ctx, jobs.Source{Key: VaccineSourceKey, Kind: VaccineJobKind, Start: "2026-01-05T07:00:00", Zone: "UTC",
		Rule: "FREQ=DAILY;BYHOUR=7;BYMINUTE=0", CatchUp: jobs.RunOnce, Grace: 24 * time.Hour})
}

func (s *Service) nowTime() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

type memberRow struct{ id, account string }

func (s *Service) activeMembers(ctx context.Context, group string, now time.Time) ([]memberRow, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, account_id FROM memberships WHERE group_id = ? AND removed_at IS NULL
		AND NOT (suspended_at IS NOT NULL AND (suspended_until IS NULL OR suspended_until > ?)) ORDER BY id`, group, now.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []memberRow
	for rows.Next() {
		var m memberRow
		if err := rows.Scan(&m.id, &m.account); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SweepSizes sends the reminders that are due and returns how many people it
// told. Recipients are the person the card belongs to (if they have an account)
// and everyone who may change any card; each must be able to read the sizes
// section and not have turned reminders off. The notice names the card, never
// the sizes.
func (s *Service) SweepSizes(ctx context.Context, now time.Time) (int, error) {
	if s.Notify == nil {
		return 0, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM groups WHERE archived_at IS NULL ORDER BY id`)
	if err != nil {
		return 0, err
	}
	var groupIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		groupIDs = append(groupIDs, id)
	}
	rows.Close()
	told := 0
	for _, g := range groupIDs {
		n, err := s.sweepGroupSizes(ctx, g, now)
		if err != nil {
			return told, err
		}
		told += n
	}
	return told, nil
}

func (s *Service) sweepGroupSizes(ctx context.Context, group string, now time.Time) (int, error) {
	recs, err := s.Records.ListUnfiltered(ctx, group, Family)
	if err != nil {
		return 0, err
	}
	people := map[string]records.Record{}
	stale := map[string]records.Record{} // person id -> a sizes section with an out-of-date size
	for _, r := range recs {
		switch str(r.Payload, "type") {
		case typePerson:
			if str(r.Payload, "species") == "" {
				people[r.ID] = r
			}
		case typeSection:
			if str(r.Payload, "kind") != KindSizes {
				continue
			}
			for _, f := range sectionOf(r).Fields {
				t, err := time.Parse(time.RFC3339Nano, f.UpdatedAt)
				if f.Value != "" && err == nil && now.Sub(t) >= SizeStaleAfter {
					stale[str(r.Payload, "person")] = r
					break
				}
			}
		}
	}
	if len(stale) == 0 {
		return 0, nil
	}
	members, err := s.activeMembers(ctx, group, now)
	if err != nil {
		return 0, err
	}
	told := 0
	for pid, sec := range stale {
		p, ok := people[pid]
		if !ok {
			continue
		}
		subject := str(p.Payload, "member")
		for _, m := range members {
			if m.id != subject {
				if ok, err := s.Allow(ctx, m.account, group, Family, "edit_shared"); err != nil || !ok {
					continue
				}
			}
			if s.Settings != nil {
				if r, err := s.Settings.Get(ctx, SizeSetting, group, m.id); err != nil {
					return told, err
				} else if on, _ := r.Value.(bool); !on {
					continue
				}
			}
			// The person must be able to see the sizes themselves.
			if _, err := s.Records.Get(ctx, records.Actor{AccountID: m.account, GroupID: group}, sec.ID); err != nil {
				continue
			}
			var sent string
			err := s.DB.QueryRowContext(ctx, `SELECT sent_at FROM profile_size_reminders WHERE profile_id = ? AND account_id = ?`, pid, m.account).Scan(&sent)
			if err == nil {
				if t, perr := time.Parse(time.RFC3339Nano, sent); perr == nil && now.Sub(t) < SizeRepeat {
					continue
				}
			} else if err != sql.ErrNoRows {
				return told, err
			}
			if _, _, err := s.Notify.Notify(ctx, notify.Notice{GroupID: group, AccountID: m.account, Category: Family, RecordRef: pid, Priority: notify.Normal}); err != nil {
				return told, err
			}
			if _, err := s.DB.ExecContext(ctx, `INSERT INTO profile_size_reminders (profile_id, account_id, group_id, sent_at) VALUES (?, ?, ?, ?)
				ON CONFLICT (profile_id, account_id) DO UPDATE SET sent_at = excluded.sent_at`, pid, m.account, group, now.UTC().Format(time.RFC3339Nano)); err != nil {
				return told, err
			}
			told++
		}
	}
	return told, nil
}
