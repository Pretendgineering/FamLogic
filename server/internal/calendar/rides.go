package calendar

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/notify"
)

// Ride legs and actions (06Q, IDEA-081).
const (
	Dropoff = "dropoff"
	Pickup  = "pickup"

	RideOffer    = "offer"     // I will drive.
	RideAsk      = "ask"       // I ask someone else to drive (needs the right to edit the event).
	RideSwap     = "swap"      // I am driving and ask someone to take it over.
	RideAccept   = "accept"    // I was asked, and I say yes.
	RideDecline  = "decline"   // I was asked, and I say no.
	RideStepDown = "step_down" // I was driving and no longer can.
)

// Ride is the state of one drop-off or pickup. Driver is the person who has
// said yes (empty while it is open). Asked is the person who has been asked to
// take it and has not answered. Seeing a driver gives no access to their
// location: a driver assignment is a responsibility, not a location grant.
type Ride struct {
	EventID    string
	Occurrence string // empty means every date
	Leg        string
	Driver     string
	Asked      string
	AskedBy    string
}

// RideLogEntry is one recorded offer, request, answer or handover.
type RideLogEntry struct {
	At    time.Time
	Actor string
	Occ   string
	Leg   string
	Kind  string
	From  string
	To    string
}

// Rides lists the rides of an event with its handover record. Anyone who can
// read the event can read this: the driver's name is not a secret from the
// passengers.
func (s *Service) Rides(ctx context.Context, a Actor, eventID string) ([]Ride, []RideLogEntry, error) {
	if _, err := s.GetEvent(ctx, a, eventID); err != nil {
		return nil, nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT occurrence, leg, driver, asked, asked_by FROM calendar_rides WHERE event_id = ? ORDER BY occurrence, leg`, eventID)
	if err != nil {
		return nil, nil, err
	}
	rides := []Ride{}
	for rows.Next() {
		r := Ride{EventID: eventID}
		if err := rows.Scan(&r.Occurrence, &r.Leg, &r.Driver, &r.Asked, &r.AskedBy); err != nil {
			rows.Close()
			return nil, nil, err
		}
		rides = append(rides, r)
	}
	rows.Close()
	lr, err := s.DB.QueryContext(ctx, `SELECT at, actor, occurrence, leg, kind, from_member, to_member FROM calendar_ride_log WHERE event_id = ? ORDER BY at, id`, eventID)
	if err != nil {
		return nil, nil, err
	}
	defer lr.Close()
	log := []RideLogEntry{}
	for lr.Next() {
		var e RideLogEntry
		var at string
		if err := lr.Scan(&at, &e.Actor, &e.Occ, &e.Leg, &e.Kind, &e.From, &e.To); err != nil {
			return nil, nil, err
		}
		e.At, _ = time.Parse(time.RFC3339Nano, at)
		log = append(log, e)
	}
	return rides, log, lr.Err()
}

// RidesWaiting lists the rides where the actor has been asked and has not yet
// answered, for events they can still read.
func (s *Service) RidesWaiting(ctx context.Context, a Actor) ([]Ride, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT event_id, occurrence, leg, driver, asked, asked_by FROM calendar_rides WHERE asked = ? ORDER BY event_id, occurrence, leg`, me)
	if err != nil {
		return nil, err
	}
	var all []Ride
	for rows.Next() {
		var r Ride
		if err := rows.Scan(&r.EventID, &r.Occurrence, &r.Leg, &r.Driver, &r.Asked, &r.AskedBy); err != nil {
			rows.Close()
			return nil, err
		}
		all = append(all, r)
	}
	rows.Close()
	out := []Ride{}
	for _, r := range all {
		if _, err := s.GetEvent(ctx, a, r.EventID); err == nil {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].EventID < out[j].EventID })
	return out, nil
}

// canDriveFor says whether a member may be on a ride: the organiser or an
// invitee, so a drive is always a duty of someone who is part of the event.
func (s *Service) isParticipant(ctx context.Context, ev Event, member string) (bool, error) {
	if member == ev.Owner {
		return true, nil
	}
	return s.isInvited(ctx, ev.ID, member)
}

// RideAct changes one ride. With the default permissions, anyone who is the
// organiser or an invitee may offer to drive or step down from a drive they
// hold; asking someone else needs the right to edit the event (the organiser,
// or an adult with edit rights on the calendar); the person asked answers for
// themselves. Every change is recorded. Nothing reassigns a ride on its own.
func (s *Service) RideAct(ctx context.Context, a Actor, eventID, occurrence, leg, action, member string) (Ride, error) {
	if leg != Dropoff && leg != Pickup {
		return Ride{}, fmt.Errorf("%w: a ride is a drop-off or a pickup", ErrBad)
	}
	ev, err := s.GetEvent(ctx, a, eventID)
	if err != nil {
		return Ride{}, err
	}
	if occurrence != "" && !ev.isOccurrence(occurrence) {
		return Ride{}, fmt.Errorf("%w: %s is not one of this event's dates", ErrBad, occurrence)
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return Ride{}, err
	}
	inEvent, err := s.isParticipant(ctx, ev, me)
	if err != nil {
		return Ride{}, err
	}
	canEdit := s.eventCan(ctx, a, ev, "edit_items") == nil
	if !inEvent && !canEdit {
		return Ride{}, ErrNotAllowed
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Ride{}, err
	}
	defer tx.Rollback()
	now := s.now().Format(time.RFC3339Nano)
	r := Ride{EventID: eventID, Occurrence: occurrence, Leg: leg}
	err = tx.QueryRowContext(ctx, `SELECT driver, asked, asked_by FROM calendar_rides WHERE event_id = ? AND occurrence = ? AND leg = ?`, eventID, occurrence, leg).Scan(&r.Driver, &r.Asked, &r.AskedBy)
	if err != nil && err != sql.ErrNoRows {
		return Ride{}, err
	}
	log := func(kind, from, to string) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO calendar_ride_log (id, event_id, occurrence, leg, at, actor, kind, from_member, to_member) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			ids.New("rl", s.now()), eventID, occurrence, leg, now, me, kind, from, to)
		return err
	}
	bad := func(msg string) (Ride, error) { return Ride{}, fmt.Errorf("%w: %s", ErrBad, msg) }
	target := func() (string, error) {
		if member == "" {
			return "", fmt.Errorf("%w: say who", ErrBad)
		}
		if member == me {
			return "", fmt.Errorf("%w: choose someone else", ErrBad)
		}
		ok, err := s.isParticipant(ctx, ev, member)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", fmt.Errorf("%w: only the organiser or someone invited can drive", ErrBad)
		}
		return member, nil
	}
	switch action {
	case RideOffer:
		if !inEvent {
			return Ride{}, ErrNotAllowed
		}
		if r.Driver != "" || r.Asked != "" {
			return bad("this ride already has a driver or a request waiting")
		}
		r.Driver = me
		if err := log(RideOffer, "", me); err != nil {
			return Ride{}, err
		}
	case RideAsk:
		if !canEdit {
			return Ride{}, ErrNotAllowed
		}
		to, err := target()
		if err != nil {
			return Ride{}, err
		}
		if r.Asked != "" {
			return bad("someone has already been asked")
		}
		r.Asked, r.AskedBy = to, me
		if err := log(RideAsk, r.Driver, to); err != nil {
			return Ride{}, err
		}
	case RideSwap:
		if r.Driver != me {
			return Ride{}, ErrNotAllowed
		}
		to, err := target()
		if err != nil {
			return Ride{}, err
		}
		if r.Asked != "" {
			return bad("someone has already been asked")
		}
		r.Asked, r.AskedBy = to, me
		if err := log(RideSwap, me, to); err != nil {
			return Ride{}, err
		}
	case RideAccept, RideDecline:
		if r.Asked == "" || r.Asked != me {
			return Ride{}, ErrNotAllowed
		}
		from := r.Driver
		if action == RideAccept {
			r.Driver = me
		}
		if err := log(action, from, me); err != nil {
			return Ride{}, err
		}
		r.Asked, r.AskedBy = "", ""
	case RideStepDown:
		if r.Driver != me {
			return Ride{}, ErrNotAllowed
		}
		r.Driver = ""
		if err := log(RideStepDown, me, ""); err != nil {
			return Ride{}, err
		}
	default:
		return bad("an action is offer, ask, swap, accept, decline or step_down")
	}
	if r.Driver == "" && r.Asked == "" {
		_, err = tx.ExecContext(ctx, `DELETE FROM calendar_rides WHERE event_id = ? AND occurrence = ? AND leg = ?`, eventID, occurrence, leg)
	} else {
		_, err = tx.ExecContext(ctx, `INSERT INTO calendar_rides (event_id, occurrence, leg, driver, asked, asked_by, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (event_id, occurrence, leg) DO UPDATE SET driver = excluded.driver, asked = excluded.asked, asked_by = excluded.asked_by, updated_at = excluded.updated_at`,
			eventID, occurrence, leg, r.Driver, r.Asked, r.AskedBy, now)
	}
	if err != nil {
		return Ride{}, err
	}
	if err := tx.Commit(); err != nil {
		return Ride{}, err
	}
	if (action == RideAsk || action == RideSwap) && s.Notify != nil && r.Asked != "" {
		// Tell the person asked. The answer is already saved, so a delivery problem is not the asker's.
		var account string
		if err := s.DB.QueryRowContext(ctx, `SELECT account_id FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, r.Asked, a.GroupID).Scan(&account); err == nil {
			_, _, _ = s.Notify.Notify(ctx, notify.Notice{GroupID: a.GroupID, AccountID: account, Category: Family, RecordRef: eventID})
		}
	}
	return r, nil
}
