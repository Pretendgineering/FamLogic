package calendar

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/notify"
)

// RSVPNudgeLead is how long before a deadline an invitee who has not answered
// is reminded, once (Proposed).
const RSVPNudgeLead = 24 * time.Hour

// RSVPBy returns an event's RSVP deadline, if it has one. Anyone who can read
// the event may ask, so an invitee sees when an answer is wanted.
func (s *Service) RSVPBy(ctx context.Context, a Actor, eventID string) (time.Time, bool, error) {
	if _, err := s.GetEvent(ctx, a, eventID); err != nil {
		return time.Time{}, false, err
	}
	return s.rsvpBy(ctx, eventID)
}

func (s *Service) rsvpBy(ctx context.Context, eventID string) (time.Time, bool, error) {
	var at string
	err := s.DB.QueryRowContext(ctx, `SELECT due_at FROM calendar_rsvp_by WHERE event_id = ?`, eventID).Scan(&at)
	if err == sql.ErrNoRows {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	t, err := time.Parse(time.RFC3339, at)
	return t, err == nil, err
}

// SetRSVPBy sets or, with a zero time, clears an event's RSVP deadline. It
// needs the right to edit the event, and the deadline must be in the future
// and before the event starts. An answer after the deadline is still taken
// (Proposed): the deadline is a request, not a lock.
func (s *Service) SetRSVPBy(ctx context.Context, a Actor, eventID string, due time.Time) error {
	ev, err := s.GetEvent(ctx, a, eventID)
	if err != nil {
		return err
	}
	if err := s.eventCan(ctx, a, ev, "edit_items"); err != nil {
		return err
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return err
	}
	if due.IsZero() {
		if _, err := s.DB.ExecContext(ctx, `DELETE FROM calendar_rsvp_by WHERE event_id = ?`, eventID); err != nil {
			return err
		}
		_, err = s.DB.ExecContext(ctx, `DELETE FROM calendar_rsvp_nudges WHERE event_id = ?`, eventID)
		return err
	}
	if !due.After(s.now()) {
		return fmt.Errorf("%w: the deadline must be in the future", ErrBad)
	}
	if start, err := ev.firstStart(); err == nil && !due.Before(start) {
		return fmt.Errorf("%w: the deadline must be before the event starts", ErrBad)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO calendar_rsvp_by (event_id, due_at, set_by, set_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (event_id) DO UPDATE SET due_at = excluded.due_at, set_by = excluded.set_by, set_at = excluded.set_at`,
		eventID, due.UTC().Format(time.RFC3339), me, s.now().Format(time.RFC3339Nano)); err != nil {
		return err
	}
	// A new deadline earns a fresh nudge.
	if _, err := tx.ExecContext(ctx, `DELETE FROM calendar_rsvp_nudges WHERE event_id = ?`, eventID); err != nil {
		return err
	}
	return tx.Commit()
}

// sweepRSVP nudges each invitee who has not answered, once, when a deadline is
// within a day. It returns how many people it told.
func (s *Service) sweepRSVP(ctx context.Context, now time.Time) (int, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT event_id, due_at FROM calendar_rsvp_by WHERE due_at > ? AND due_at <= ?`,
		now.UTC().Format(time.RFC3339), now.Add(RSVPNudgeLead).UTC().Format(time.RFC3339))
	if err != nil {
		return 0, err
	}
	var due []string
	for rows.Next() {
		var id, at string
		if err := rows.Scan(&id, &at); err != nil {
			rows.Close()
			return 0, err
		}
		due = append(due, id)
	}
	rows.Close()
	sent := 0
	for _, id := range due {
		var group string
		if err := s.DB.QueryRowContext(ctx, `SELECT group_id FROM records WHERE id = ? AND deleted_at IS NULL`, id).Scan(&group); err != nil {
			continue // the event is gone
		}
		who, err := s.DB.QueryContext(ctx, `SELECT i.member_id, m.account_id FROM calendar_invites i JOIN memberships m ON m.id = i.member_id
			WHERE i.event_id = ? AND i.occurrence = '' AND i.response = 'awaiting' AND m.removed_at IS NULL`, id)
		if err != nil {
			return sent, err
		}
		type p struct{ member, account string }
		var ps []p
		for who.Next() {
			var x p
			if err := who.Scan(&x.member, &x.account); err != nil {
				who.Close()
				return sent, err
			}
			ps = append(ps, x)
		}
		who.Close()
		for _, x := range ps {
			res, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO calendar_rsvp_nudges (event_id, member_id, sent_at) VALUES (?, ?, ?)`, id, x.member, now.Format(time.RFC3339Nano))
			if err != nil {
				return sent, err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				continue
			}
			if _, _, err := s.Notify.Notify(ctx, notify.Notice{GroupID: group, AccountID: x.account, Category: Family, RecordRef: id}); err != nil {
				_, _ = s.DB.ExecContext(ctx, `DELETE FROM calendar_rsvp_nudges WHERE event_id = ? AND member_id = ?`, id, x.member)
				return sent, err
			}
			sent++
		}
	}
	return sent, nil
}

// firstStart is the instant a one-off event starts, or a repeating event's first date.
func (e Event) firstStart() (time.Time, error) {
	l, err := jobs.ParseLocal(e.Start)
	if err != nil {
		return time.Time{}, err
	}
	loc, err := jobs.LoadZone(e.Zone)
	if err != nil {
		return time.Time{}, err
	}
	return l.In(loc), nil
}
