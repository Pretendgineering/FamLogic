package tasks

import (
	"context"
	"fmt"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// PlacePingEvery is the least time between two arrival reminders for the same task and person (spec 06H: at most once every half hour).
const PlacePingEvery = 30 * time.Minute

// checkPlace accepts an empty place, or one the person may see.
func (s *Service) checkPlace(ctx context.Context, a records.Actor, place string) error {
	if place == "" {
		return nil
	}
	if s.PlaceKnown == nil || !s.PlaceKnown(ctx, a, place) {
		return fmt.Errorf("%w: that place is not one you can use", ErrBad)
	}
	return nil
}

// Arrived tells the people a to-do is tied to a place that someone has arrived there. Only an open task with that place counts, and it
// goes to the person who arrived only if the task is assigned to them, or is theirs when nobody is assigned. Each task and person is told at most
// once every half hour, so standing at the edge of a place never repeats it. It returns how many it told.
func (s *Service) Arrived(ctx context.Context, group, account, place string) (int, error) {
	if s.Notify == nil {
		return 0, nil
	}
	var member string
	if err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE account_id = ? AND group_id = ? AND removed_at IS NULL`, account, group).Scan(&member); err != nil {
		return 0, nil
	}
	recs, err := s.Records.ListUnfiltered(ctx, group, Family)
	if err != nil {
		return 0, err
	}
	now := s.now()
	told := 0
	for _, r := range recs {
		t := fromRecord(r)
		if t.Status != StatusOpen || t.PlaceID != place {
			continue
		}
		mine := false
		isChore := false
		if s.ChoreFor != nil {
			isChore, mine = s.ChoreFor(ctx, group, t.ID, member)
		}
		if !isChore {
			who := t.Assignees
			if len(who) == 0 {
				who = []string{t.Owner}
			}
			for _, m := range who {
				if m == member {
					mine = true
				}
			}
		}
		if !mine {
			continue
		}
		var last string
		_ = s.DB.QueryRowContext(ctx, `SELECT at FROM task_place_pings WHERE task_id = ? AND member_id = ?`, t.ID, member).Scan(&last)
		if last != "" {
			if at, err := time.Parse(time.RFC3339Nano, last); err == nil && now.Sub(at) < PlacePingEvery {
				continue
			}
		}
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO task_place_pings (task_id, member_id, at) VALUES (?, ?, ?)
			ON CONFLICT (task_id, member_id) DO UPDATE SET at = excluded.at`, t.ID, member, now.Format(time.RFC3339Nano)); err != nil {
			return told, err
		}
		if _, _, err := s.Notify.Notify(ctx, notify.Notice{GroupID: group, AccountID: account, Category: Family, RecordRef: t.ID}); err != nil {
			return told, err
		}
		told++
	}
	n, err := s.templatesArrived(ctx, group, account, member, place)
	return told + n, err
}

// templatesArrived offers the checklists whose templates are linked to this place to the person who arrived. Nothing is made: the
// person starts one from the offer (spec: nothing is attached until a person accepts). Each template and person is told at most once
// every half hour, and only a person who may see tasks is told. It returns how many it told.
func (s *Service) templatesArrived(ctx context.Context, group, account, member, place string) (int, error) {
	ok, err := s.Allow(ctx, account, group, Family, "view")
	if err != nil || !ok {
		return 0, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT t.id FROM checklist_templates t JOIN checklist_template_links l ON l.template_id = t.id
		WHERE t.group_id = ? AND t.retired_at IS NULL AND l.kind = ? AND l.value = ? ORDER BY t.id`, group, LinkArrival, place)
	if err != nil {
		return 0, err
	}
	var found []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		found = append(found, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	now := s.now()
	told := 0
	for _, id := range found {
		var last string
		_ = s.DB.QueryRowContext(ctx, `SELECT at FROM task_place_pings WHERE task_id = ? AND member_id = ?`, id, member).Scan(&last)
		if last != "" {
			if at, err := time.Parse(time.RFC3339Nano, last); err == nil && now.Sub(at) < PlacePingEvery {
				continue
			}
		}
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO task_place_pings (task_id, member_id, at) VALUES (?, ?, ?)
			ON CONFLICT (task_id, member_id) DO UPDATE SET at = excluded.at`, id, member, now.Format(time.RFC3339Nano)); err != nil {
			return told, err
		}
		if _, _, err := s.Notify.Notify(ctx, notify.Notice{GroupID: group, AccountID: account, Category: Family, RecordRef: id}); err != nil {
			return told, err
		}
		told++
	}
	return told, nil
}
