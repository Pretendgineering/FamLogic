// Package trips plans a trip before it happens (S32, spec 06S): the trip, its
// travelers and an ordered itinerary of stops. A planned stop is never a
// recorded movement; nothing here reads or writes the location trail.
//
// A trip is a record in family "trips" and every stop is a record in the same
// family that follows the trip's audience. A trip starts readable only by its
// maker and the travelers they name: widening it is a deliberate step that
// only the maker (or someone who may edit shared trips) takes, and stops move
// with it. Booking details are a later piece with their own, narrower audience.
package trips

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/polls"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Family is the record family and the permission area.
const Family = "trips"

const (
	typeTrip = "trip"
	typeStop = "stop"
)

// Stop kinds (06S: transport, lodging, activity, plus meals and plain notes).
var stopKinds = map[string]bool{"transport": true, "lodging": true, "activity": true, "meal": true, "note": true}

// Errors, safe to show.
var (
	ErrBad        = errors.New("that is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
)

// Actor is who is acting, in one group.
type Actor = records.Actor

// Authorize reports whether an account may take an action in an area.
type Authorize = records.Authorize

// Service stores and reads trips.
type Service struct {
	Records *records.Service
	Allow   Authorize
	// Lists makes packing checklists in Tasks, and Events puts a trip on a calendar. Nil leaves each off.
	Lists  Lists
	Events Events
	// Polls re-aligns the polls on a trip (a vote on where to go) when its travelers change, so a person
	// taken off the trip loses its polls. Nil leaves polls off.
	Polls PollRealigner
	// DB and Notify are used only by the pre-trip reminder sweep; without them it does nothing.
	DB     *sql.DB
	Notify Notifier
}

// PollRealigner makes the polls hanging off a record follow that record's audience.
type PollRealigner interface {
	Realign(ctx context.Context, group, hostID string, info polls.HostInfo) (int, error)
}

// realignPolls makes a trip's polls follow its audience as it now stands.
func (s *Service) realignPolls(ctx context.Context, group, tripID string) error {
	if s.Polls == nil {
		return nil
	}
	r, err := s.Records.GetUnfiltered(ctx, group, tripID)
	if err != nil {
		return nil // the trip is gone; nothing to follow
	}
	_, err = s.Polls.Realign(ctx, group, tripID, polls.HostInfo{Owner: r.OwnerID, Class: r.Class, Audience: r.Audience})
	return err
}

func validText(s string, max int) bool {
	return utf8.RuneCountInString(s) <= max && !strings.ContainsRune(s, 0)
}

func str(p map[string]any, k string) string { v, _ := p[k].(string); return v }

func strs(v any) []string {
	out := []string{}
	l, _ := v.([]any)
	for _, x := range l {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func anys(in []string) []any {
	out := make([]any, 0, len(in))
	for _, s := range in {
		out = append(out, s)
	}
	return out
}

func day(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", s)
	return t, err == nil
}

func clock(s string) bool {
	_, err := time.Parse("15:04", s)
	return err == nil
}

// Trip is a planned trip as its reader sees it.
type Trip struct {
	ID          string
	Revision    int
	Name        string
	Destination string
	Start, End  string // days, 2026-12-21; both or neither
	Notes       string
	Travelers   []string // membership ids; the group members on the trip
	Guests      []string // names of people outside the group, text only
	// BookingReaders are the people, besides the maker of the trip and of each booking, who may read
	// its bookings (confirmation numbers and the like). Empty until the maker picks.
	BookingReaders []string
	// Calendar is the entry that stands for the whole trip, when it has been put on a calendar.
	Calendar  *CalendarLink
	Archived  bool
	Owner     string
	Audience  policy.Audience
	UpdatedAt time.Time
}

// TripInput is a new trip.
type TripInput struct {
	Name, Destination, Start, End, Notes string
	Travelers, Guests                    []string
	ChangeID                             string
}

func (in TripInput) check() error {
	if strings.TrimSpace(in.Name) == "" || !validText(in.Name, 120) {
		return fmt.Errorf("%w: give the trip a name of up to 120 characters", ErrBad)
	}
	if !validText(in.Destination, 160) || !validText(in.Notes, 4000) {
		return fmt.Errorf("%w: a destination is up to 160 characters and notes up to 4000", ErrBad)
	}
	if err := checkDays(in.Start, in.End); err != nil {
		return err
	}
	return checkPeople(in.Guests)
}

func checkDays(start, end string) error {
	if (start == "") != (end == "") {
		return fmt.Errorf("%w: give both the first and the last day, or neither", ErrBad)
	}
	if start == "" {
		return nil
	}
	a, ok1 := day(start)
	b, ok2 := day(end)
	if !ok1 || !ok2 || b.Before(a) || b.Sub(a) > 366*24*time.Hour {
		return fmt.Errorf("%w: days look like 2026-12-21, the last day is not before the first, and a trip is at most a year", ErrBad)
	}
	return nil
}

func checkPeople(guests []string) error {
	if len(guests) > 30 {
		return fmt.Errorf("%w: up to 30 guests", ErrBad)
	}
	for _, g := range guests {
		if strings.TrimSpace(g) == "" || !validText(g, 80) {
			return fmt.Errorf("%w: a guest needs a name of up to 80 characters", ErrBad)
		}
	}
	return nil
}

func uniq(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func tripOf(r records.Record) Trip {
	var cl *CalendarLink
	if l, ok, _ := linkOf(r); ok {
		cl = &l
	}
	return Trip{Calendar: cl, ID: r.ID, Revision: r.Revision, Name: str(r.Payload, "name"), Destination: str(r.Payload, "destination"),
		Start: str(r.Payload, "start"), End: str(r.Payload, "end"), Notes: str(r.Payload, "notes"),
		Travelers: strs(r.Payload["travelers"]), Guests: strs(r.Payload["guests"]), BookingReaders: strs(r.Payload["bookingReaders"]), Archived: r.Payload["archived"] == true,
		Owner: r.OwnerID, Audience: r.Audience, UpdatedAt: r.UpdatedAt}
}

func (s *Service) may(ctx context.Context, a Actor, action string) bool {
	ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Family, action)
	return err == nil && ok
}

// Create plans a trip. Its readers are the maker and the named travelers, never the whole group
// unless it is widened afterwards (06S: publishing needs a deliberate action).
func (s *Service) Create(ctx context.Context, a Actor, in TripInput) (Trip, error) {
	if err := in.check(); err != nil {
		return Trip{}, err
	}
	if in.ChangeID == "" {
		return Trip{}, fmt.Errorf("%w: missing change id", ErrBad)
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return Trip{}, err
	}
	trav := uniq(in.Travelers)
	readers := uniq(append([]string{me}, trav...))
	res, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: records.ClassShared,
		Audience: policy.Audience{Kind: policy.AudienceSelected, IDs: readers},
		Payload: map[string]any{"type": typeTrip, "name": strings.TrimSpace(in.Name), "destination": in.Destination, "start": in.Start, "end": in.End,
			"notes": in.Notes, "travelers": anys(trav), "guests": anys(uniq(in.Guests)), "archived": false}, ChangeID: in.ChangeID})
	if err != nil {
		return Trip{}, err
	}
	return tripOf(res.Record), nil
}

func (s *Service) trip(ctx context.Context, a Actor, id string) (records.Record, error) {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil {
		return records.Record{}, err
	}
	if r.Family != Family || str(r.Payload, "type") != typeTrip {
		return records.Record{}, ErrNotFound
	}
	return r, nil
}

// Get returns one trip the actor may read.
func (s *Service) Get(ctx context.Context, a Actor, id string) (Trip, error) {
	r, err := s.trip(ctx, a, id)
	if err != nil {
		return Trip{}, err
	}
	return tripOf(r), nil
}

// Trips lists the trips the actor may read, soonest first, undated ones last.
func (s *Service) Trips(ctx context.Context, a Actor) ([]Trip, error) {
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	out := []Trip{}
	for _, r := range recs {
		if str(r.Payload, "type") == typeTrip {
			out = append(out, tripOf(r))
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		x, y := out[i], out[j]
		if (x.Start == "") != (y.Start == "") {
			return x.Start != ""
		}
		if x.Start != y.Start {
			return x.Start < y.Start
		}
		return strings.ToLower(x.Name) < strings.ToLower(y.Name)
	})
	return out, nil
}

// TripEdit changes a trip. Nil leaves a value as it is.
type TripEdit struct {
	Name, Destination, Notes *string
	Start, End               *string
	Travelers, Guests        *[]string
	Archived                 *bool
}

// Edit applies a change at a revision the caller has seen. Changing the travelers also lets the
// new ones read the trip and its stops; removing one takes that access away unless the trip is wider.
func (s *Service) Edit(ctx context.Context, a Actor, id string, base int, in TripEdit, changeID string) (Trip, error) {
	cur, err := s.trip(ctx, a, id)
	if err != nil {
		return Trip{}, err
	}
	ct := tripOf(cur)
	patch := map[string]any{}
	chk := TripInput{Name: ct.Name, Destination: ct.Destination, Start: ct.Start, End: ct.End, Notes: ct.Notes, Guests: ct.Guests}
	if in.Name != nil {
		chk.Name = strings.TrimSpace(*in.Name)
		patch["name"] = chk.Name
	}
	if in.Destination != nil {
		chk.Destination = *in.Destination
		patch["destination"] = *in.Destination
	}
	if in.Notes != nil {
		chk.Notes = *in.Notes
		patch["notes"] = *in.Notes
	}
	if in.Start != nil || in.End != nil {
		if in.Start != nil {
			chk.Start = *in.Start
		}
		if in.End != nil {
			chk.End = *in.End
		}
		patch["start"], patch["end"] = chk.Start, chk.End
	}
	if in.Guests != nil {
		chk.Guests = uniq(*in.Guests)
		patch["guests"] = anys(chk.Guests)
	}
	if err := chk.check(); err != nil {
		return Trip{}, err
	}
	if in.Travelers != nil {
		patch["travelers"] = anys(uniq(*in.Travelers))
	}
	if in.Archived != nil {
		patch["archived"] = *in.Archived
	}
	res, err := s.Records.Update(ctx, a, id, base, patch, changeID)
	if err != nil {
		return Trip{}, err
	}
	if in.Travelers != nil {
		if err := s.syncTravelers(ctx, a, res.Record, ct.Travelers, uniq(*in.Travelers)); err != nil {
			return Trip{}, err
		}
		if err := s.pruneReaders(ctx, a, id); err != nil {
			return Trip{}, err
		}
	}
	if err := s.realignPolls(ctx, a.GroupID, id); err != nil {
		return Trip{}, err
	}
	s.resync(ctx, a, id)
	return s.Get(ctx, a, id)
}

// syncTravelers lets new travelers read the trip and its stops. Anyone taken off the trip keeps no
// access from the traveler list; a wider audience set deliberately stays as it is.
func (s *Service) syncTravelers(ctx context.Context, a Actor, r records.Record, before, after []string) error {
	if r.Audience.Kind != policy.AudienceSelected {
		return nil
	}
	keep := map[string]bool{r.OwnerID: true}
	for _, id := range after {
		keep[id] = true
	}
	was := map[string]bool{}
	for _, id := range before {
		was[id] = true
	}
	ids := []string{}
	for _, id := range r.Audience.IDs {
		if keep[id] || !was[id] {
			ids = append(ids, id)
		}
	}
	for _, id := range after {
		ids = append(ids, id)
	}
	ids = uniq(ids)
	if err := s.Records.ReplaceAudience(ctx, a.GroupID, r.ID, policy.Audience{Kind: policy.AudienceSelected, IDs: ids}); err != nil {
		return err
	}
	return s.alignStops(ctx, a, r.ID)
}

func (s *Service) stopRecords(ctx context.Context, a Actor, tripID string) ([]records.Record, error) {
	recs, err := s.Records.ListUnfiltered(ctx, a.GroupID, Family)
	if err != nil {
		return nil, err
	}
	out := []records.Record{}
	for _, r := range recs {
		if str(r.Payload, "type") == typeStop && str(r.Payload, "trip") == tripID {
			out = append(out, r)
		}
	}
	return out, nil
}

func (s *Service) alignStops(ctx context.Context, a Actor, tripID string) error {
	stops, err := s.stopRecords(ctx, a, tripID)
	if err != nil || len(stops) == 0 {
		return err
	}
	ids := make([]string, 0, len(stops))
	for _, r := range stops {
		ids = append(ids, r.ID)
	}
	return s.Records.AlignAudience(ctx, a.GroupID, tripID, ids)
}

// SetAudience widens or narrows who may read a trip and its stops. It is deliberate: the maker or
// someone who may edit shared trips. Selected needs at least the people named; everyone publishes
// the trip to the whole group.
func (s *Service) SetAudience(ctx context.Context, a Actor, id string, aud policy.Audience) (Trip, error) {
	r, err := s.trip(ctx, a, id)
	if err != nil {
		return Trip{}, err
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return Trip{}, err
	}
	if r.OwnerID != me && !s.may(ctx, a, "edit_shared") {
		return Trip{}, ErrNotAllowed
	}
	if aud.Kind != policy.AudienceEveryone && aud.Kind != policy.AudienceSelected {
		return Trip{}, fmt.Errorf("%w: a trip is shared with everyone or with the people you pick", ErrBad)
	}
	if err := s.Records.ReplaceAudience(ctx, a.GroupID, id, aud); err != nil {
		return Trip{}, err
	}
	if err := s.alignStops(ctx, a, id); err != nil {
		return Trip{}, err
	}
	if err := s.realignPolls(ctx, a.GroupID, id); err != nil {
		return Trip{}, err
	}
	s.resync(ctx, a, id)
	return s.Get(ctx, a, id)
}

// Remove moves a trip and its stops to the recycle bin.
func (s *Service) Remove(ctx context.Context, a Actor, id string) error {
	if _, err := s.trip(ctx, a, id); err != nil {
		return err
	}
	stops, err := s.stopRecords(ctx, a, id)
	if err != nil {
		return err
	}
	bs, err := s.bookingRecords(ctx, a, id)
	if err != nil {
		return err
	}
	if link, ok, _ := s.Calendar(ctx, a, id); ok && s.Events != nil {
		_ = s.Events.Remove(ctx, a, link.Event)
	}
	if err := s.Records.Delete(ctx, a, id); err != nil {
		return err
	}
	for _, st := range append(stops, bs...) {
		_ = s.Records.Delete(ctx, a, st.ID)
	}
	return nil
}
