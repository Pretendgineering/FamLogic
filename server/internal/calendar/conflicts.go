package calendar

import (
	"context"
	"fmt"
	"sort"
	"time"
)

// Conflict hint kinds (06Q, IDEA-085). Hints are advice: nothing here blocks an
// event or changes a ride, and nothing is reassigned.
const (
	HintDriverBusy   = "driver_busy"   // a driver's duty overlaps another event they are part of
	HintDriverClash  = "driver_clash"  // one driver has two duties that overlap
	HintRideOpen     = "ride_open"     // one leg of a ride is arranged and the other has no driver
	HintRideAsked    = "ride_asked"    // someone has been asked to drive and has not answered
	HintRoutineClash = "routine_clash" // a routine is due while its person is at an event
)

// DutyMinutes is how long a drop-off or pickup is taken to need, around the
// event's start or end. Until journeys give real travel times this is a fixed
// allowance (Proposed).
const DutyMinutes = 30

// MaxHintSpan bounds one read of hints.
const MaxHintSpan = 62 * 24 * time.Hour

// Hint is one piece of advice about a clash, as the actor may see it. It names
// only events the actor can read.
type Hint struct {
	Kind         string
	EventID      string
	Occurrence   string // the date's key, for a repeating event
	Title        string
	Start        time.Time
	Leg          string // for ride hints
	Member       string // the person the hint is about
	OtherEvent   string // the event or routine title it clashes with, when the actor may see it
	OtherStart   time.Time
	OtherRoutine bool
}

// RoutineSlots reads when routines are due, for the routine clash hint. Nil
// turns that hint off.
type RoutineSlots interface {
	Slots(ctx context.Context, a Actor, from, to time.Time) ([]RoutineSlot, error)
}

// RoutineSlot is one time a routine is due and who it is for.
type RoutineSlot struct {
	RoutineID string
	Title     string
	Members   []string
	Start     time.Time
}

type duty struct {
	inst     Instance
	leg      string
	member   string
	from, to time.Time
}

// Hints lists advisory conflict hints for [from, to) among the events the
// actor may read. A conflict with something the actor may not read is not
// shown at all, so a hint never reveals a private event. The calendar never
// acts on a hint.
func (s *Service) Hints(ctx context.Context, a Actor, from, to time.Time) ([]Hint, error) {
	if to.Sub(from) > MaxHintSpan {
		return nil, fmt.Errorf("%w: ask for hints over up to 62 days", ErrBad)
	}
	insts, err := s.Occurrences(ctx, a, from, to)
	if err != nil {
		return nil, err
	}
	rides, err := s.ridesFor(ctx, insts)
	if err != nil {
		return nil, err
	}
	people, err := s.participantsFor(ctx, a, insts)
	if err != nil {
		return nil, err
	}
	var out []Hint
	var duties []duty
	d := DutyMinutes * time.Minute
	for _, in := range insts {
		if in.Derived || in.AllDay {
			continue
		}
		byLeg := map[string]Ride{}
		for _, leg := range []string{Dropoff, Pickup} {
			if r, ok := rideOf(rides, in, leg); ok {
				byLeg[leg] = r
			}
		}
		if len(byLeg) == 0 {
			continue
		}
		for _, leg := range []string{Dropoff, Pickup} {
			r, has := byLeg[leg]
			if !has || (r.Driver == "" && r.Asked == "") {
				out = append(out, Hint{Kind: HintRideOpen, EventID: in.EventID, Occurrence: in.OccurrenceKey, Title: in.Title, Start: in.Start, Leg: leg})
				continue
			}
			if r.Asked != "" {
				out = append(out, Hint{Kind: HintRideAsked, EventID: in.EventID, Occurrence: in.OccurrenceKey, Title: in.Title, Start: in.Start, Leg: leg, Member: r.Asked})
			}
			if r.Driver != "" {
				at := in.Start
				if leg == Pickup {
					at = in.End
				}
				duties = append(duties, duty{inst: in, leg: leg, member: r.Driver, from: at.Add(-d / 2), to: at.Add(d / 2)})
			}
		}
	}
	// A driver's duties against each other, and against other events they are in.
	for i, x := range duties {
		for j := i + 1; j < len(duties); j++ {
			y := duties[j]
			if x.member == y.member && x.from.Before(y.to) && y.from.Before(x.to) {
				out = append(out, Hint{Kind: HintDriverClash, EventID: x.inst.EventID, Occurrence: x.inst.OccurrenceKey, Title: x.inst.Title, Start: x.inst.Start, Leg: x.leg, Member: x.member, OtherEvent: y.inst.Title, OtherStart: y.inst.Start})
			}
		}
		for _, in := range insts {
			if in.Derived || in.AllDay || (in.EventID == x.inst.EventID && in.OccurrenceKey == x.inst.OccurrenceKey) {
				continue
			}
			if !people[instKey(in)][x.member] {
				continue
			}
			if x.from.Before(in.End) && in.Start.Before(x.to) {
				out = append(out, Hint{Kind: HintDriverBusy, EventID: x.inst.EventID, Occurrence: x.inst.OccurrenceKey, Title: x.inst.Title, Start: x.inst.Start, Leg: x.leg, Member: x.member, OtherEvent: in.Title, OtherStart: in.Start})
			}
		}
	}
	if s.Routines != nil {
		slots, err := s.Routines.Slots(ctx, a, from, to)
		if err == nil {
			for _, sl := range slots {
				for _, in := range insts {
					if in.Derived || in.AllDay || sl.Start.Before(in.Start) || !sl.Start.Before(in.End) {
						continue
					}
					for _, m := range sl.Members {
						if people[instKey(in)][m] {
							out = append(out, Hint{Kind: HintRoutineClash, EventID: in.EventID, Occurrence: in.OccurrenceKey, Title: in.Title, Start: in.Start, Member: m, OtherEvent: sl.Title, OtherStart: sl.Start, OtherRoutine: true})
						}
					}
				}
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Start.Equal(out[j].Start) {
			return out[i].Start.Before(out[j].Start)
		}
		return out[i].Kind < out[j].Kind
	})
	return out, nil
}

func instKey(in Instance) string { return in.EventID + "|" + in.OccurrenceKey }

// rideOf is the ride for an instance's leg: that date's own ride when there
// is one, otherwise the one for every date.
func rideOf(all map[string]Ride, in Instance, leg string) (Ride, bool) {
	if r, ok := all[in.EventID+"|"+in.OccurrenceKey+"|"+leg]; ok {
		return r, true
	}
	r, ok := all[in.EventID+"||"+leg]
	return r, ok
}

func (s *Service) ridesFor(ctx context.Context, insts []Instance) (map[string]Ride, error) {
	out := map[string]Ride{}
	seen := map[string]bool{}
	for _, in := range insts {
		if in.Derived || seen[in.EventID] {
			continue
		}
		seen[in.EventID] = true
		rows, err := s.DB.QueryContext(ctx, `SELECT occurrence, leg, driver, asked, asked_by FROM calendar_rides WHERE event_id = ?`, in.EventID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			r := Ride{EventID: in.EventID}
			if err := rows.Scan(&r.Occurrence, &r.Leg, &r.Driver, &r.Asked, &r.AskedBy); err != nil {
				rows.Close()
				return nil, err
			}
			out[r.EventID+"|"+r.Occurrence+"|"+r.Leg] = r
		}
		rows.Close()
	}
	return out, nil
}

// participantsFor says who is in each instance: the organiser and anyone
// invited who has not said they are not coming. People the actor cannot see
// the event of never appear, because the instances are the actor's own list.
func (s *Service) participantsFor(ctx context.Context, a Actor, insts []Instance) (map[string]map[string]bool, error) {
	out := map[string]map[string]bool{}
	byEvent := map[string]map[string]bool{}
	for _, in := range insts {
		if in.Derived {
			continue
		}
		if _, ok := byEvent[in.EventID]; !ok {
			set := map[string]bool{}
			if ev, err := s.GetEvent(ctx, a, in.EventID); err == nil && ev.Owner != "" {
				set[ev.Owner] = true
			}
			rows, err := s.DB.QueryContext(ctx, `SELECT member_id FROM calendar_invites WHERE event_id = ? AND occurrence = '' AND response <> 'not_attending'`, in.EventID)
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var m string
				if err := rows.Scan(&m); err != nil {
					rows.Close()
					return nil, err
				}
				set[m] = true
			}
			rows.Close()
			byEvent[in.EventID] = set
		}
		out[instKey(in)] = byEvent[in.EventID]
	}
	return out, nil
}
