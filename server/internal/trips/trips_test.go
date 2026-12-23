package trips

import (
	"errors"
	"fmt"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/policy"
)

var chg int

func cid() string { chg++; return fmt.Sprintf("c%d", chg) }

// A trip starts readable only by its maker and the travelers named; stops follow it; widening it is a
// deliberate step that carries the stops along.
func TestTripAudienceAndStops(t *testing.T) {
	f, ctx := newFx(t)
	tr, err := f.t.Create(ctx, f.robin, TripInput{Name: "Lake weekend", Destination: "Lake Cedar", Start: "2027-02-12", End: "2027-02-14",
		Travelers: []string{f.moMem}, Guests: []string{"Aunt Wren"}, ChangeID: cid()})
	if err != nil {
		t.Fatal(err)
	}
	st, err := f.t.AddStop(ctx, f.robin, tr.ID, StopInput{Day: "2027-02-12", Kind: "lodging", Title: "Cabin", Place: "The Cedar cabin", ChangeID: cid()})
	if err != nil {
		t.Fatal(err)
	}
	// Mo is a traveler, so sees the trip and the stop; Jules (an admin adult) and Casey are not on it.
	if _, err := f.t.Get(ctx, f.mo, tr.ID); err != nil {
		t.Fatalf("a traveler cannot read the trip: %v", err)
	}
	if l, err := f.t.Itinerary(ctx, f.mo, tr.ID); err != nil || len(l) != 1 {
		t.Fatalf("a traveler's itinerary: %v %v", l, err)
	}
	for name, who := range map[string]Actor{"jules": f.jules, "casey": f.casey} {
		if _, err := f.t.Get(ctx, who, tr.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s read a trip they are not on: %v", name, err)
		}
		if l, _ := f.t.Trips(ctx, who); len(l) != 0 {
			t.Fatalf("%s lists a trip they are not on", name)
		}
	}
	// Only the maker, or someone who may edit shared trips, widens it.
	if _, err := f.t.SetAudience(ctx, f.mo, tr.ID, policy.Audience{Kind: policy.AudienceEveryone}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a teen widened a trip they do not own: %v", err)
	}
	if _, err := f.t.SetAudience(ctx, f.robin, tr.ID, policy.Audience{Kind: policy.AudienceEveryone}); err != nil {
		t.Fatal(err)
	}
	if l, err := f.t.Itinerary(ctx, f.jules, tr.ID); err != nil || len(l) != 1 || l[0].ID != st.ID {
		t.Fatalf("a stop did not follow the widened trip: %v %v", l, err)
	}
	// A stop added after widening is readable too, and narrowing takes it away again.
	if _, err := f.t.AddStop(ctx, f.robin, tr.ID, StopInput{Day: "2027-02-13", Kind: "activity", Title: "Canoe", ChangeID: cid()}); err != nil {
		t.Fatal(err)
	}
	if l, _ := f.t.Itinerary(ctx, f.jules, tr.ID); len(l) != 2 {
		t.Fatalf("a new stop did not follow the trip: %v", l)
	}
	if _, err := f.t.SetAudience(ctx, f.robin, tr.ID, policy.Audience{Kind: policy.AudienceSelected, IDs: []string{f.robinMem}}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.Itinerary(ctx, f.jules, tr.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("narrowing left the itinerary open: %v", err)
	}
}

// Stops keep the order people set; unscheduled ones sit last; every stop must be listed to reorder.
func TestItineraryOrder(t *testing.T) {
	f, ctx := newFx(t)
	tr, _ := f.t.Create(ctx, f.robin, TripInput{Name: "Coast", Start: "2027-03-01", End: "2027-03-03", ChangeID: cid()})
	add := func(day, title string) Stop {
		t.Helper()
		s, err := f.t.AddStop(ctx, f.robin, tr.ID, StopInput{Day: day, Kind: "activity", Title: title, ChangeID: cid()})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	a := add("2027-03-02", "Beach")
	b := add("2027-03-01", "Drive")
	c := add("", "Find a bakery")
	d := add("2027-03-02", "Lunch")
	titles := func() string {
		l, err := f.t.Itinerary(ctx, f.robin, tr.ID)
		if err != nil {
			t.Fatal(err)
		}
		s := ""
		for _, x := range l {
			s += x.Title + ","
		}
		return s
	}
	if got := titles(); got != "Drive,Beach,Lunch,Find a bakery," {
		t.Fatalf("order: %s", got)
	}
	// Lunch before Beach, and the bakery planned onto day 3.
	if _, err := f.t.Reorder(ctx, f.robin, tr.ID, []Move{{b.ID, "2027-03-01"}, {d.ID, "2027-03-02"}, {a.ID, "2027-03-02"}, {c.ID, "2027-03-03"}}); err != nil {
		t.Fatal(err)
	}
	if got := titles(); got != "Drive,Lunch,Beach,Find a bakery," {
		t.Fatalf("after reorder: %s", got)
	}
	if _, err := f.t.Reorder(ctx, f.robin, tr.ID, []Move{{b.ID, "2027-03-01"}}); !errors.Is(err, ErrBad) {
		t.Fatalf("a partial list was accepted: %v", err)
	}
	if _, err := f.t.Reorder(ctx, f.robin, tr.ID, []Move{{b.ID, "2027-03-09"}, {d.ID, "2027-03-02"}, {a.ID, "2027-03-02"}, {c.ID, "2027-03-03"}}); !errors.Is(err, ErrBad) {
		t.Fatalf("a day outside the trip was accepted: %v", err)
	}
	// Unscheduling clears the times; times need a day.
	if _, err := f.t.EditStop(ctx, f.robin, d.ID, 2, StopEdit{Start: ptr("12:30")}, cid()); err != nil {
		t.Fatalf("a time on a scheduled stop: %v", err)
	}
	cur, _ := f.t.Itinerary(ctx, f.robin, tr.ID)
	var lunch Stop
	for _, x := range cur {
		if x.ID == d.ID {
			lunch = x
		}
	}
	e, err := f.t.EditStop(ctx, f.robin, d.ID, lunch.Revision, StopEdit{Day: ptr("")}, cid())
	if err != nil || e.Day != "" || e.Start != "" {
		t.Fatalf("unschedule: %+v %v", e, err)
	}
	if _, err := f.t.AddStop(ctx, f.robin, tr.ID, StopInput{Kind: "note", Title: "x", Start: "09:00", ChangeID: cid()}); !errors.Is(err, ErrBad) {
		t.Fatalf("a time without a day: %v", err)
	}
}

func ptr(s string) *string { return &s }

// Validation, permissions and removal.
func TestTripRules(t *testing.T) {
	f, ctx := newFx(t)
	for _, in := range []TripInput{
		{Name: "", ChangeID: cid()},
		{Name: "x", Start: "2027-03-02", End: "2027-03-01", ChangeID: cid()},
		{Name: "x", Start: "2027-03-02", ChangeID: cid()},
		{Name: "x", Guests: []string{" "}, ChangeID: cid()},
	} {
		if _, err := f.t.Create(ctx, f.robin, in); !errors.Is(err, ErrBad) {
			t.Fatalf("accepted %+v: %v", in, err)
		}
	}
	// A younger child cannot plan a trip.
	if _, err := f.t.Create(ctx, f.casey, TripInput{Name: "Park", ChangeID: cid()}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child planned a trip: %v", err)
	}
	tr, _ := f.t.Create(ctx, f.robin, TripInput{Name: "Park", Travelers: []string{f.moMem}, ChangeID: cid()})
	// A traveler who may only edit their own trips cannot edit someone else's.
	if _, err := f.t.Edit(ctx, f.mo, tr.ID, tr.Revision, TripEdit{Name: ptr("Mine")}, cid()); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a traveler edited a trip they do not own: %v", err)
	}
	// Adding a traveler lets them in; taking one off removes their access.
	e, err := f.t.Edit(ctx, f.robin, tr.ID, tr.Revision, TripEdit{Travelers: &[]string{f.julesMem}}, cid())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.Get(ctx, f.jules, e.ID); err != nil {
		t.Fatalf("a new traveler cannot read: %v", err)
	}
	if _, err := f.t.Get(ctx, f.mo, e.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a removed traveler still reads: %v", err)
	}
	if err := f.t.Remove(ctx, f.robin, tr.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.Get(ctx, f.robin, tr.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a removed trip still reads: %v", err)
	}
}

// QA-TRAVEL: a traveler sees the shared itinerary without the organizer's confirmation numbers. A
// booking has its own audience: sharing the trip widely or adding a traveler shows no booking.
func TestBookingsStayPrivate(t *testing.T) {
	f, ctx := newFx(t)
	tr, err := f.t.Create(ctx, f.robin, TripInput{Name: "Coast", Start: "2027-03-01", End: "2027-03-03", Travelers: []string{f.moMem, f.julesMem}, ChangeID: cid()})
	if err != nil {
		t.Fatal(err)
	}
	stop, _ := f.t.AddStop(ctx, f.robin, tr.ID, StopInput{Day: "2027-03-01", Kind: "lodging", Title: "Inn", ChangeID: cid()})
	b, err := f.t.AddBooking(ctx, f.robin, tr.ID, BookingInput{Kind: "lodging", Title: "Harbour Inn", Reference: "CONF-4471", Stop: stop.ID, ChangeID: cid()})
	if err != nil {
		t.Fatal(err)
	}
	// A traveler reads the trip and the itinerary but no booking, and never the number.
	if l, err := f.t.Bookings(ctx, f.mo, tr.ID); err != nil || len(l) != 0 {
		t.Fatalf("a traveler read a booking: %v %v", l, err)
	}
	if _, err := f.t.EditBooking(ctx, f.mo, b.ID, b.Revision, BookingEdit{Notes: ptr("x")}, cid()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a traveler edited a booking they cannot see: %v", err)
	}
	// Widening the trip to everyone, then adding a traveler, shows nothing.
	if _, err := f.t.SetAudience(ctx, f.robin, tr.ID, policy.Audience{Kind: policy.AudienceEveryone}); err != nil {
		t.Fatal(err)
	}
	if l, _ := f.t.Bookings(ctx, f.jules, tr.ID); len(l) != 0 {
		t.Fatalf("sharing the trip showed a booking: %v", l)
	}
	if _, err := f.t.SetAudience(ctx, f.robin, tr.ID, policy.Audience{Kind: policy.AudienceSelected, IDs: []string{f.robinMem, f.moMem, f.julesMem}}); err != nil {
		t.Fatal(err)
	}
	// Only the trip's maker picks readers, and only from the people on the trip.
	if _, err := f.t.SetBookingReaders(ctx, f.mo, tr.ID, []string{f.moMem}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a traveler picked readers: %v", err)
	}
	if _, err := f.t.SetBookingReaders(ctx, f.robin, tr.ID, []string{f.caseyMem}); !errors.Is(err, ErrBad) {
		t.Fatalf("someone off the trip was made a reader: %v", err)
	}
	if _, err := f.t.SetBookingReaders(ctx, f.robin, tr.ID, []string{f.moMem}); err != nil {
		t.Fatal(err)
	}
	if l, err := f.t.Bookings(ctx, f.mo, tr.ID); err != nil || len(l) != 1 || l[0].Reference != "CONF-4471" {
		t.Fatalf("a picked reader cannot read: %v %v", l, err)
	}
	if l, _ := f.t.Bookings(ctx, f.jules, tr.ID); len(l) != 0 {
		t.Fatalf("an unpicked traveler reads a booking: %v", l)
	}
	// The reference never appears in the itinerary or the trip.
	if l, _ := f.t.Itinerary(ctx, f.jules, tr.ID); len(l) != 1 || l[0].Notes != "" {
		t.Fatalf("itinerary: %v", l)
	}
	// A reader who leaves the trip loses access; a traveler adds a booking only the maker and they see.
	cur, _ := f.t.Get(ctx, f.robin, tr.ID)
	if _, err := f.t.Edit(ctx, f.robin, tr.ID, cur.Revision, TripEdit{Travelers: &[]string{f.julesMem}}, cid()); err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.Bookings(ctx, f.mo, tr.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a removed traveler still reads bookings: %v", err)
	}
	nb, err := f.t.AddBooking(ctx, f.jules, tr.ID, BookingInput{Kind: "transport", Title: "Ferry", Reference: "F-9", ChangeID: cid()})
	if err != nil {
		t.Fatal(err)
	}
	if l, _ := f.t.Bookings(ctx, f.robin, tr.ID); len(l) != 2 {
		t.Fatalf("the maker should read both bookings: %v", l)
	}
	if l, _ := f.t.Bookings(ctx, f.jules, tr.ID); len(l) != 1 || l[0].ID != nb.ID {
		t.Fatalf("a booking's maker reads their own only: %v", l)
	}
	if _, err := f.t.AddBooking(ctx, f.robin, tr.ID, BookingInput{Kind: "other", Title: "x", Stop: "nope", ChangeID: cid()}); !errors.Is(err, ErrBad) {
		t.Fatalf("a stop that is not on the trip: %v", err)
	}
	if err := f.t.Remove(ctx, f.robin, tr.ID); err != nil {
		t.Fatal(err)
	}
}
