package calendar

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/notify"
)

// Leave-by limits and defaults (Proposed). There is no automatic travel time:
// the person types the minutes or takes them from one of their saved trips.
const (
	MaxTravelMinutes     = 12 * 60
	MaxPrepMinutes       = 240
	MaxBufferMinutes     = 120
	DefaultPrepMinutes   = 10
	DefaultBufferMinutes = 5
	// Negative lead values mark leave-by reminders in calendar_reminders_sent,
	// which keeps them apart from the ordinary "minutes before" reminders.
	leaveDropoff = -1
	leavePickup  = -2
)

// LeaveBy is an event's leave-by setting.
type LeaveBy struct {
	TravelMinutes, PrepMinutes, BufferMinutes int
}

func (l LeaveBy) check() error {
	if l.TravelMinutes < 1 || l.TravelMinutes > MaxTravelMinutes || l.PrepMinutes < 0 || l.PrepMinutes > MaxPrepMinutes || l.BufferMinutes < 0 || l.BufferMinutes > MaxBufferMinutes {
		return fmt.Errorf("%w: travel is 1 to %d minutes, getting ready up to %d and arriving early up to %d", ErrBad, MaxTravelMinutes, MaxPrepMinutes, MaxBufferMinutes)
	}
	return nil
}

// Before is how long before the event's start the reminder goes out.
func (l LeaveBy) Before() time.Duration {
	return time.Duration(l.TravelMinutes+l.BufferMinutes+l.PrepMinutes) * time.Minute
}

// LeaveBy returns an event's setting for anyone who can read the event.
func (s *Service) LeaveBy(ctx context.Context, a Actor, eventID string) (LeaveBy, bool, error) {
	if _, err := s.GetEvent(ctx, a, eventID); err != nil {
		return LeaveBy{}, false, err
	}
	return s.leaveBy(ctx, eventID)
}

func (s *Service) leaveBy(ctx context.Context, eventID string) (LeaveBy, bool, error) {
	var l LeaveBy
	err := s.DB.QueryRowContext(ctx, `SELECT travel_minutes, prep_minutes, buffer_minutes FROM calendar_leave_by WHERE event_id = ?`, eventID).Scan(&l.TravelMinutes, &l.PrepMinutes, &l.BufferMinutes)
	if err == sql.ErrNoRows {
		return LeaveBy{}, false, nil
	}
	return l, err == nil, err
}

// SetLeaveBy sets or, with nil, clears an event's setting. It needs the right
// to edit the event. A saved trip, if named, supplies the travel minutes from
// the actor's own saved trips at this moment (a copy, so later changes to the
// trip do not move the reminder), and a zero Prep or Buffer takes the default
// only when the setting is new.
func (s *Service) SetLeaveBy(ctx context.Context, a Actor, eventID string, in *LeaveBy, savedTrip string) (LeaveBy, error) {
	ev, err := s.GetEvent(ctx, a, eventID)
	if err != nil {
		return LeaveBy{}, err
	}
	if err := s.eventCan(ctx, a, ev, "edit_items"); err != nil {
		return LeaveBy{}, err
	}
	if in == nil {
		_, err := s.DB.ExecContext(ctx, `DELETE FROM calendar_leave_by WHERE event_id = ?`, eventID)
		return LeaveBy{}, err
	}
	l := *in
	if savedTrip != "" {
		if s.Trips == nil {
			return LeaveBy{}, fmt.Errorf("%w: saved trips are not available", ErrBad)
		}
		m, err := s.Trips(ctx, a, savedTrip)
		if err != nil {
			return LeaveBy{}, fmt.Errorf("%w: choose one of your saved trips", ErrBad)
		}
		l.TravelMinutes = m
	}
	if err := l.check(); err != nil {
		return LeaveBy{}, err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO calendar_leave_by (event_id, travel_minutes, prep_minutes, buffer_minutes, set_by, set_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(event_id) DO UPDATE SET travel_minutes = excluded.travel_minutes, prep_minutes = excluded.prep_minutes, buffer_minutes = excluded.buffer_minutes, set_by = excluded.set_by, set_at = excluded.set_at`,
		eventID, l.TravelMinutes, l.PrepMinutes, l.BufferMinutes, a.AccountID, s.now().UTC().Format(time.RFC3339Nano))
	return l, err
}

// sweepLeaveBy tells the driver of each leg (or the organiser, for the way
// there when nobody is driving) when it is time to start getting ready, once
// per person per date. A reminder is still sent late, up to the moment the
// event starts, so a restart does not lose it.
func (s *Service) sweepLeaveBy(ctx context.Context, now time.Time) (int, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT event_id, travel_minutes, prep_minutes, buffer_minutes FROM calendar_leave_by`)
	if err != nil {
		return 0, err
	}
	set := map[string]LeaveBy{}
	for rows.Next() {
		var id string
		var l LeaveBy
		if err := rows.Scan(&id, &l.TravelMinutes, &l.PrepMinutes, &l.BufferMinutes); err != nil {
			rows.Close()
			return 0, err
		}
		set[id] = l
	}
	rows.Close()
	if len(set) == 0 {
		return 0, nil
	}
	grows, err := s.DB.QueryContext(ctx, `SELECT id FROM groups`)
	if err != nil {
		return 0, err
	}
	var gs []string
	for grows.Next() {
		var g string
		if err := grows.Scan(&g); err != nil {
			grows.Close()
			return 0, err
		}
		gs = append(gs, g)
	}
	grows.Close()
	sort.Strings(gs)
	sent := 0
	for _, g := range gs {
		recs, err := s.Records.ListUnfiltered(ctx, g, Family)
		if err != nil {
			return sent, err
		}
		for _, r := range recs {
			l, ok := set[r.ID]
			if !ok || str(r.Payload, "kind") != kindEvent {
				continue
			}
			ev := eventOf(r)
			inst, err := ev.instances(now.Add(-time.Hour), now.Add(l.Before()+time.Hour))
			if err != nil {
				continue
			}
			for _, in := range inst {
				n, err := s.leaveByFor(ctx, g, ev, in, l, now)
				sent += n
				if err != nil {
					return sent, err
				}
			}
		}
	}
	return sent, nil
}

func (s *Service) leaveByFor(ctx context.Context, group string, ev Event, in Instance, l LeaveBy, now time.Time) (int, error) {
	sent := 0
	legs := []struct {
		leg    string
		code   int
		target time.Time
	}{{"dropoff", leaveDropoff, in.Start}}
	if !in.End.IsZero() && in.End.After(in.Start) {
		legs = append(legs, struct {
			leg    string
			code   int
			target time.Time
		}{"pickup", leavePickup, in.End})
	}
	for _, lg := range legs {
		if lg.target.Add(-l.Before()).After(now) || !lg.target.After(now) {
			continue // not time yet, or the moment has passed
		}
		driver, err := s.driverFor(ctx, ev.ID, in.OccurrenceKey, lg.leg)
		if err != nil {
			return sent, err
		}
		if driver == "" {
			if lg.leg == "pickup" {
				continue // nobody is collecting: nothing to remind
			}
			driver = ev.Owner
		}
		var acc string
		if err := s.DB.QueryRowContext(ctx, `SELECT account_id FROM memberships WHERE id = ? AND removed_at IS NULL`, driver).Scan(&acc); err != nil {
			if err == sql.ErrNoRows {
				continue
			}
			return sent, err
		}
		res, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO calendar_reminders_sent (event_id, occurrence, lead_minutes, member_id, sent_at) VALUES (?, ?, ?, ?, ?)`,
			ev.ID, in.OccurrenceKey, lg.code, driver, s.now().Format(time.RFC3339Nano))
		if err != nil {
			return sent, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			continue
		}
		leaveAt := lg.target.Add(-time.Duration(l.TravelMinutes+l.BufferMinutes) * time.Minute)
		if _, _, err := s.Notify.Notify(ctx, notify.Notice{GroupID: group, AccountID: acc, Category: Family, RecordRef: ev.ID, Preview: leaveText(ev.Title, leaveAt, ev.Zone, lg.leg)}); err != nil {
			_, _ = s.DB.ExecContext(ctx, `DELETE FROM calendar_reminders_sent WHERE event_id = ? AND occurrence = ? AND lead_minutes = ? AND member_id = ?`, ev.ID, in.OccurrenceKey, lg.code, driver)
			return sent, err
		}
		sent++
	}
	return sent, nil
}

func leaveText(title string, at time.Time, zone, leg string) string {
	if loc, err := time.LoadLocation(zone); err == nil {
		at = at.In(loc)
	}
	what := "Leave by"
	if leg == "pickup" {
		what = "Leave to collect, by"
	}
	return fmt.Sprintf("%s %s for %s", what, at.Format("3:04 PM"), title)
}

// driverFor is the person who said yes to a leg of one date: a date's own
// assignment first, then the one for every date.
func (s *Service) driverFor(ctx context.Context, eventID, occurrence, leg string) (string, error) {
	var d string
	err := s.DB.QueryRowContext(ctx, `SELECT driver FROM calendar_rides WHERE event_id = ? AND leg = ? AND driver <> '' AND occurrence IN (?, '') ORDER BY occurrence DESC LIMIT 1`, eventID, leg, occurrence).Scan(&d)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return d, err
}
