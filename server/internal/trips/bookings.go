package trips

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

const typeBooking = "booking"

// Booking kinds.
var bookingKinds = map[string]bool{"transport": true, "lodging": true, "activity": true, "other": true}

// Booking is a reservation on a trip with its confirmation number. It is sealed and has an audience
// of its own: the person who added it, the trip's maker, and the people the trip's maker has picked
// to read bookings. It never follows the trip's audience, so sharing a trip with the whole group, or
// adding a traveler, shows no booking. It is not part of the itinerary, a notice, a shared screen or
// Search.
type Booking struct {
	ID        string
	Revision  int
	Trip      string
	Stop      string // an itinerary stop it belongs to, optional
	Kind      string
	Title     string
	Provider  string
	Reference string // confirmation number or booking reference
	Notes     string
	Expires   string // the day a travel document runs out, optional (Proposed, S32 task 6)
}

// BookingInput is a new booking.
type BookingInput struct {
	Stop, Kind, Title, Provider, Reference, Notes string
	Expires                                       string
	ChangeID                                      string
}

func (in BookingInput) check() error {
	if !bookingKinds[in.Kind] {
		return fmt.Errorf("%w: a booking is transport, lodging, an activity or other", ErrBad)
	}
	if strings.TrimSpace(in.Title) == "" || !validText(in.Title, 160) || !validText(in.Provider, 120) || !validText(in.Reference, 120) || !validText(in.Notes, 2000) {
		return fmt.Errorf("%w: a booking needs a title of up to 160 characters; a provider and a reference are up to 120 and notes up to 2000", ErrBad)
	}
	if in.Expires != "" {
		if _, ok := day(in.Expires); !ok {
			return fmt.Errorf("%w: an expiry is a day such as 2027-03-08", ErrBad)
		}
	}
	return nil
}

func bookingOf(r records.Record) Booking {
	return Booking{ID: r.ID, Revision: r.Revision, Trip: str(r.Payload, "trip"), Stop: str(r.Payload, "stop"), Kind: str(r.Payload, "kind"),
		Title: str(r.Payload, "title"), Provider: str(r.Payload, "provider"), Reference: str(r.Payload, "reference"), Notes: str(r.Payload, "notes"), Expires: str(r.Payload, "expires")}
}

// bookingAudience is who may read a trip's bookings: the trip's maker, the booking's maker and the
// readers the trip's maker picked.
func bookingAudience(trip records.Record, maker string) policy.Audience {
	ids := append([]string{trip.OwnerID, maker}, strs(trip.Payload["bookingReaders"])...)
	return policy.Audience{Kind: policy.AudienceSelected, IDs: uniq(ids)}
}

const maxBookings = 100

// AddBooking records a reservation. The person must be able to read the trip.
func (s *Service) AddBooking(ctx context.Context, a Actor, tripID string, in BookingInput) (Booking, error) {
	tr, err := s.trip(ctx, a, tripID)
	if err != nil {
		return Booking{}, err
	}
	if err := in.check(); err != nil {
		return Booking{}, err
	}
	if in.ChangeID == "" {
		return Booking{}, fmt.Errorf("%w: missing change id", ErrBad)
	}
	if in.Stop != "" {
		st, err := s.stop(ctx, a, in.Stop)
		if err != nil || str(st.Payload, "trip") != tripID {
			return Booking{}, fmt.Errorf("%w: that stop is not on this trip", ErrBad)
		}
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return Booking{}, err
	}
	have, err := s.bookingRecords(ctx, a, tripID)
	if err != nil {
		return Booking{}, err
	}
	if len(have) >= maxBookings {
		return Booking{}, fmt.Errorf("%w: a trip holds up to %d bookings", ErrBad, maxBookings)
	}
	res, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: records.ClassSensitive, Audience: bookingAudience(tr, me),
		Payload: map[string]any{"type": typeBooking, "trip": tripID, "stop": in.Stop, "kind": in.Kind, "title": strings.TrimSpace(in.Title),
			"provider": in.Provider, "reference": in.Reference, "notes": in.Notes, "expires": in.Expires}, ChangeID: in.ChangeID})
	if err != nil {
		return Booking{}, err
	}
	return bookingOf(res.Record), nil
}

func (s *Service) bookingRecords(ctx context.Context, a Actor, tripID string) ([]records.Record, error) {
	recs, err := s.Records.ListUnfiltered(ctx, a.GroupID, Family)
	if err != nil {
		return nil, err
	}
	out := []records.Record{}
	for _, r := range recs {
		if str(r.Payload, "type") == typeBooking && str(r.Payload, "trip") == tripID {
			out = append(out, r)
		}
	}
	return out, nil
}

// Bookings lists the bookings on a trip that the actor may read, by kind then title.
func (s *Service) Bookings(ctx context.Context, a Actor, tripID string) ([]Booking, error) {
	if _, err := s.trip(ctx, a, tripID); err != nil {
		return nil, err
	}
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	out := []Booking{}
	for _, r := range recs {
		if str(r.Payload, "type") == typeBooking && str(r.Payload, "trip") == tripID {
			out = append(out, bookingOf(r))
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title)
	})
	return out, nil
}

// BookingEdit changes a booking. Nil leaves a value as it is; an empty Stop unlinks it.
type BookingEdit struct {
	Stop, Kind, Title, Provider, Reference, Notes, Expires *string
}

// EditBooking applies a change at a revision the caller has seen.
func (s *Service) EditBooking(ctx context.Context, a Actor, id string, base int, in BookingEdit, changeID string) (Booking, error) {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil || r.Family != Family || str(r.Payload, "type") != typeBooking {
		return Booking{}, ErrNotFound
	}
	cur := bookingOf(r)
	chk := BookingInput{Stop: cur.Stop, Kind: cur.Kind, Title: cur.Title, Provider: cur.Provider, Reference: cur.Reference, Notes: cur.Notes, Expires: cur.Expires}
	patch := map[string]any{}
	set := func(dst *string, src *string, key string) {
		if src != nil {
			*dst = *src
			patch[key] = *src
		}
	}
	set(&chk.Stop, in.Stop, "stop")
	set(&chk.Kind, in.Kind, "kind")
	set(&chk.Title, in.Title, "title")
	set(&chk.Provider, in.Provider, "provider")
	set(&chk.Reference, in.Reference, "reference")
	set(&chk.Notes, in.Notes, "notes")
	set(&chk.Expires, in.Expires, "expires")
	if err := chk.check(); err != nil {
		return Booking{}, err
	}
	if in.Title != nil {
		patch["title"] = strings.TrimSpace(*in.Title)
	}
	if in.Stop != nil && *in.Stop != "" {
		st, err := s.stop(ctx, a, *in.Stop)
		if err != nil || str(st.Payload, "trip") != cur.Trip {
			return Booking{}, fmt.Errorf("%w: that stop is not on this trip", ErrBad)
		}
	}
	res, err := s.Records.Update(ctx, a, id, base, patch, changeID)
	if err != nil {
		return Booking{}, err
	}
	return bookingOf(res.Record), nil
}

// RemoveBooking removes a booking.
func (s *Service) RemoveBooking(ctx context.Context, a Actor, id string) error {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil || r.Family != Family || str(r.Payload, "type") != typeBooking {
		return ErrNotFound
	}
	return s.Records.Delete(ctx, a, id)
}

// SetBookingReaders chooses who, besides the trip's maker and each booking's maker, may read the
// trip's bookings. Only the trip's maker changes it; it applies to every booking at once.
func (s *Service) SetBookingReaders(ctx context.Context, a Actor, tripID string, readers []string) (Trip, error) {
	tr, err := s.trip(ctx, a, tripID)
	if err != nil {
		return Trip{}, err
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return Trip{}, err
	}
	if tr.OwnerID != me {
		return Trip{}, ErrNotAllowed
	}
	readers = uniq(readers)
	on := map[string]bool{}
	for _, t := range strs(tr.Payload["travelers"]) {
		on[t] = true
	}
	for _, r := range readers {
		if !on[r] {
			return Trip{}, fmt.Errorf("%w: only people on the trip can read its bookings", ErrBad)
		}
	}
	if _, err := s.Records.Update(ctx, a, tripID, tr.Revision, map[string]any{"bookingReaders": anys(readers)}, "readers-"+tripID+"-"+fmt.Sprint(tr.Revision+1)); err != nil {
		return Trip{}, err
	}
	return s.applyReaders(ctx, a, tripID)
}

// applyReaders gives every booking of a trip the audience the trip's current readers imply.
func (s *Service) applyReaders(ctx context.Context, a Actor, tripID string) (Trip, error) {
	tr, err := s.trip(ctx, a, tripID)
	if err != nil {
		return Trip{}, err
	}
	bs, err := s.bookingRecords(ctx, a, tripID)
	if err != nil {
		return Trip{}, err
	}
	for _, b := range bs {
		aud := bookingAudience(tr, b.OwnerID)
		if err := s.Records.ReplaceAudience(ctx, a.GroupID, b.ID, aud); err != nil {
			return Trip{}, err
		}
	}
	return tripOf(tr), nil
}

// pruneReaders drops booking readers who are no longer on the trip and brings every booking's
// audience into line.
func (s *Service) pruneReaders(ctx context.Context, a Actor, tripID string) error {
	tr, err := s.trip(ctx, a, tripID)
	if err != nil {
		return err
	}
	on := map[string]bool{}
	for _, t := range strs(tr.Payload["travelers"]) {
		on[t] = true
	}
	keep := []string{}
	for _, r := range strs(tr.Payload["bookingReaders"]) {
		if on[r] {
			keep = append(keep, r)
		}
	}
	if len(keep) != len(strs(tr.Payload["bookingReaders"])) {
		if _, err := s.Records.Update(ctx, a, tripID, tr.Revision, map[string]any{"bookingReaders": anys(keep)}, "prune-"+tripID+"-"+fmt.Sprint(tr.Revision+1)); err != nil {
			return err
		}
	}
	_, err = s.applyReaders(ctx, a, tripID)
	return err
}
