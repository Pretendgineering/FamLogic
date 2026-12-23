package trips

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Stop is one item in a trip's itinerary: a leg of transport, a place to sleep, an activity, a meal
// or a note. A stop with no day is unscheduled; one with no times is "sometime that day".
type Stop struct {
	ID       string
	Revision int
	Trip     string
	Day      string // 2026-12-21, or empty when unscheduled
	Position int    // order within the trip, rewritten by Reorder
	Kind     string
	Title    string
	Place    string
	Start    string // 15:04, optional
	End      string // 15:04, optional
	Notes    string
}

// StopInput is a new stop. It is added at the end of its day.
type StopInput struct {
	Day, Kind, Title, Place, Start, End, Notes string
	ChangeID                                   string
}

func (in StopInput) check(trip Trip) error {
	if !stopKinds[in.Kind] {
		return fmt.Errorf("%w: a stop is transport, lodging, an activity, a meal or a note", ErrBad)
	}
	if strings.TrimSpace(in.Title) == "" || !validText(in.Title, 160) || !validText(in.Place, 200) || !validText(in.Notes, 2000) {
		return fmt.Errorf("%w: a stop needs a title of up to 160 characters; a place is up to 200 and notes up to 2000", ErrBad)
	}
	if in.Day != "" {
		d, ok := day(in.Day)
		if !ok {
			return fmt.Errorf("%w: a day looks like 2026-12-21", ErrBad)
		}
		if trip.Start != "" {
			a, _ := day(trip.Start)
			b, _ := day(trip.End)
			if d.Before(a) || d.After(b) {
				return fmt.Errorf("%w: that day is outside the trip's dates", ErrBad)
			}
		}
	}
	for _, c := range []string{in.Start, in.End} {
		if c != "" && !clock(c) {
			return fmt.Errorf("%w: a time looks like 14:30", ErrBad)
		}
	}
	if in.Start != "" && in.End != "" && in.End < in.Start {
		return fmt.Errorf("%w: a stop ends after it starts", ErrBad)
	}
	if (in.Start != "" || in.End != "") && in.Day == "" {
		return fmt.Errorf("%w: a stop with a time needs a day", ErrBad)
	}
	return nil
}

func stopOf(r records.Record) Stop {
	pos := 0
	if f, ok := r.Payload["position"].(float64); ok {
		pos = int(f)
	}
	return Stop{ID: r.ID, Revision: r.Revision, Trip: str(r.Payload, "trip"), Day: str(r.Payload, "day"), Position: pos,
		Kind: str(r.Payload, "kind"), Title: str(r.Payload, "title"), Place: str(r.Payload, "place"),
		Start: str(r.Payload, "start"), End: str(r.Payload, "end"), Notes: str(r.Payload, "notes")}
}

const maxStops = 300

// AddStop appends a stop to a trip. It follows the trip's audience from the first moment.
func (s *Service) AddStop(ctx context.Context, a Actor, tripID string, in StopInput) (Stop, error) {
	tr, err := s.trip(ctx, a, tripID)
	if err != nil {
		return Stop{}, err
	}
	if err := in.check(tripOf(tr)); err != nil {
		return Stop{}, err
	}
	if in.ChangeID == "" {
		return Stop{}, fmt.Errorf("%w: missing change id", ErrBad)
	}
	existing, err := s.stopRecords(ctx, a, tripID)
	if err != nil {
		return Stop{}, err
	}
	if len(existing) >= maxStops {
		return Stop{}, fmt.Errorf("%w: a trip holds up to %d stops", ErrBad, maxStops)
	}
	next := 0
	for _, r := range existing {
		if p := stopOf(r).Position; p >= next {
			next = p + 1
		}
	}
	_, aud := records.FollowAudience(tr.OwnerID, tr.Class, tr.Audience, "")
	res, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: records.ClassShared, Audience: aud,
		Payload: map[string]any{"type": typeStop, "trip": tripID, "day": in.Day, "position": next, "kind": in.Kind,
			"title": strings.TrimSpace(in.Title), "place": in.Place, "start": in.Start, "end": in.End, "notes": in.Notes}, ChangeID: in.ChangeID})
	if err != nil {
		return Stop{}, err
	}
	if err := s.Records.AlignAudience(ctx, a.GroupID, tripID, []string{res.Record.ID}); err != nil {
		return Stop{}, err
	}
	return stopOf(res.Record), nil
}

func (s *Service) stop(ctx context.Context, a Actor, id string) (records.Record, error) {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil {
		return records.Record{}, err
	}
	if r.Family != Family || str(r.Payload, "type") != typeStop {
		return records.Record{}, ErrNotFound
	}
	return r, nil
}

// StopEdit changes a stop. Nil leaves a value as it is; an empty Day makes it unscheduled.
type StopEdit struct {
	Day, Kind, Title, Place, Start, End, Notes *string
}

// EditStop applies a change at a revision the caller has seen.
func (s *Service) EditStop(ctx context.Context, a Actor, id string, base int, in StopEdit, changeID string) (Stop, error) {
	r, err := s.stop(ctx, a, id)
	if err != nil {
		return Stop{}, err
	}
	tr, err := s.trip(ctx, a, str(r.Payload, "trip"))
	if err != nil {
		return Stop{}, err
	}
	cur := stopOf(r)
	chk := StopInput{Day: cur.Day, Kind: cur.Kind, Title: cur.Title, Place: cur.Place, Start: cur.Start, End: cur.End, Notes: cur.Notes}
	patch := map[string]any{}
	set := func(dst *string, src *string, key string) {
		if src != nil {
			*dst = *src
			patch[key] = *src
		}
	}
	set(&chk.Day, in.Day, "day")
	set(&chk.Kind, in.Kind, "kind")
	set(&chk.Title, in.Title, "title")
	set(&chk.Place, in.Place, "place")
	set(&chk.Start, in.Start, "start")
	set(&chk.End, in.End, "end")
	set(&chk.Notes, in.Notes, "notes")
	if in.Day != nil && *in.Day == "" && in.Start == nil && in.End == nil {
		// Unscheduling a stop also clears its times, which need a day.
		chk.Start, chk.End = "", ""
		patch["start"], patch["end"] = "", ""
	}
	if err := chk.check(tripOf(tr)); err != nil {
		return Stop{}, err
	}
	if in.Title != nil {
		patch["title"] = strings.TrimSpace(*in.Title)
	}
	res, err := s.Records.Update(ctx, a, id, base, patch, changeID)
	if err != nil {
		return Stop{}, err
	}
	return stopOf(res.Record), nil
}

// RemoveStop removes a stop from its trip.
func (s *Service) RemoveStop(ctx context.Context, a Actor, id string) error {
	if _, err := s.stop(ctx, a, id); err != nil {
		return err
	}
	return s.Records.Delete(ctx, a, id)
}

// Itinerary lists a trip's stops in order: scheduled days first by day, then the order the people
// set, with unscheduled stops after them.
func (s *Service) Itinerary(ctx context.Context, a Actor, tripID string) ([]Stop, error) {
	if _, err := s.trip(ctx, a, tripID); err != nil {
		return nil, err
	}
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	out := []Stop{}
	for _, r := range recs {
		if str(r.Payload, "type") == typeStop && str(r.Payload, "trip") == tripID {
			out = append(out, stopOf(r))
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		x, y := out[i], out[j]
		if (x.Day == "") != (y.Day == "") {
			return x.Day != ""
		}
		if x.Day != y.Day {
			return x.Day < y.Day
		}
		return x.Position < y.Position
	})
	return out, nil
}

// Move places one stop in a new order, on a day.
type Move struct {
	ID  string
	Day string // the day it now sits on; unchanged when equal to its current day
}

// Reorder sets the order of a trip's stops from a full list, and moves a stop to another day when
// its entry says so. Every stop the person can see must appear exactly once, so a half-seen list
// cannot scramble stops it did not know about. Previewing changes to linked calendar entries comes
// with the calendar links.
func (s *Service) Reorder(ctx context.Context, a Actor, tripID string, order []Move) ([]Stop, error) {
	cur, err := s.Itinerary(ctx, a, tripID)
	if err != nil {
		return nil, err
	}
	have := map[string]Stop{}
	for _, st := range cur {
		have[st.ID] = st
	}
	if len(order) != len(have) {
		return nil, fmt.Errorf("%w: list every stop exactly once", ErrBad)
	}
	tr, _ := s.trip(ctx, a, tripID)
	seen := map[string]bool{}
	for _, m := range order {
		st, ok := have[m.ID]
		if !ok || seen[m.ID] {
			return nil, fmt.Errorf("%w: list every stop exactly once", ErrBad)
		}
		seen[m.ID] = true
		if m.Day != st.Day {
			chk := StopInput{Day: m.Day, Kind: st.Kind, Title: st.Title, Place: st.Place, Start: st.Start, End: st.End, Notes: st.Notes}
			if m.Day == "" {
				chk.Start, chk.End = "", ""
			}
			if err := chk.check(tripOf(tr)); err != nil {
				return nil, err
			}
		}
	}
	for i, m := range order {
		st := have[m.ID]
		patch := map[string]any{}
		if st.Position != i {
			patch["position"] = i
		}
		if m.Day != st.Day {
			patch["day"] = m.Day
			if m.Day == "" {
				patch["start"], patch["end"] = "", ""
			}
		}
		if len(patch) == 0 {
			continue
		}
		if _, err := s.Records.Update(ctx, a, m.ID, st.Revision, patch, "reorder-"+m.ID+"-"+fmt.Sprint(st.Revision+1)); err != nil {
			return nil, err
		}
	}
	return s.Itinerary(ctx, a, tripID)
}
