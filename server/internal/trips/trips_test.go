package trips

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/polls"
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

type fakeLists struct {
	made   map[string][]string // id -> assignees
	titles map[string]string
	gone   map[string]bool
}

func (l *fakeLists) Template(_ context.Context, _ Actor, id string) (string, []string, error) {
	if id != "tpl1" {
		return "", nil, ErrNotFound
	}
	return "Beach weekend", []string{"Sunscreen", "Towels"}, nil
}
func (l *fakeLists) Create(_ context.Context, _ Actor, title string, items, assignees []string, _ string) (string, error) {
	id := fmt.Sprintf("list%d", len(l.made)+1)
	l.made[id], l.titles[id] = assignees, title
	return id, nil
}
func (l *fakeLists) Title(_ context.Context, _ Actor, id string) (string, bool) {
	t, ok := l.titles[id]
	return t, ok && !l.gone[id]
}

type fakeEvents struct {
	live  map[string]string // event id -> title|start|end|audience kind
	count int
}

func (e *fakeEvents) Make(_ context.Context, _ Actor, cal, title, start, end, zone string, aud policy.Audience, _ string) (string, error) {
	e.count++
	id := fmt.Sprintf("ev%d", e.count)
	e.live[id] = fmt.Sprintf("%s|%s|%s|%s|%s", title, start, end, zone, aud.Kind)
	return id, nil
}
func (e *fakeEvents) Remove(_ context.Context, _ Actor, id string) error {
	delete(e.live, id)
	return nil
}

// A packing list comes from a template for people on the trip; the trip only links it.
func TestPackingAndCalendar(t *testing.T) {
	f, ctx := newFx(t)
	lists := &fakeLists{made: map[string][]string{}, titles: map[string]string{}, gone: map[string]bool{}}
	evs := &fakeEvents{live: map[string]string{}}
	f.t.Lists, f.t.Events = lists, evs
	tr, _ := f.t.Create(ctx, f.robin, TripInput{Name: "Coast", Destination: "Secret Cove", Start: "2027-03-01", End: "2027-03-03", Travelers: []string{f.moMem}, ChangeID: cid()})
	if _, err := f.t.StartPacking(ctx, f.robin, tr.ID, "nope", nil, cid()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unknown template: %v", err)
	}
	if _, err := f.t.StartPacking(ctx, f.robin, tr.ID, "tpl1", []string{f.caseyMem}, cid()); !errors.Is(err, ErrBad) {
		t.Fatalf("a list for someone off the trip: %v", err)
	}
	p, err := f.t.StartPacking(ctx, f.robin, tr.ID, "tpl1", []string{f.moMem}, cid())
	if err != nil || p.Title != "Coast: Beach weekend" || len(lists.made[p.ID]) != 1 {
		t.Fatalf("packing: %+v %v", p, err)
	}
	if l, _ := f.t.Packing(ctx, f.robin, tr.ID); len(l) != 1 {
		t.Fatalf("the trip lists its packing: %v", l)
	}
	lists.gone[p.ID] = true
	if l, _ := f.t.Packing(ctx, f.robin, tr.ID); len(l) != 0 {
		t.Fatalf("a list the person cannot read is shown: %v", l)
	}
	// The calendar entry carries the name and dates only, and follows the trip.
	link, err := f.t.AddToCalendar(ctx, f.robin, tr.ID, "cal1", "Europe/London")
	if err != nil {
		t.Fatal(err)
	}
	if got := evs.live[link.Event]; got != "Coast|2027-03-01|2027-03-03|Europe/London|selected" || strings.Contains(got, "Secret Cove") {
		t.Fatalf("entry: %q", got)
	}
	if _, err := f.t.AddToCalendar(ctx, f.robin, tr.ID, "cal1", "Europe/London"); !errors.Is(err, ErrBad) {
		t.Fatalf("a second entry: %v", err)
	}
	// A stop never touches the calendar.
	if _, err := f.t.AddStop(ctx, f.robin, tr.ID, StopInput{Day: "2027-03-01", Kind: "lodging", Title: "Cove Inn", Place: "Secret Cove", ChangeID: cid()}); err != nil {
		t.Fatal(err)
	}
	if evs.count != 1 {
		t.Fatalf("a stop changed the calendar: %d", evs.count)
	}
	cur, _ := f.t.Get(ctx, f.robin, tr.ID)
	if _, err := f.t.Edit(ctx, f.robin, tr.ID, cur.Revision, TripEdit{Name: ptr("Coast trip"), End: ptr("2027-03-04")}, cid()); err != nil {
		t.Fatal(err)
	}
	if len(evs.live) != 1 {
		t.Fatalf("the entry was not replaced: %v", evs.live)
	}
	for _, v := range evs.live {
		if v != "Coast trip|2027-03-01|2027-03-04|Europe/London|selected" {
			t.Fatalf("entry after the edit: %q", v)
		}
	}
	if _, err := f.t.SetAudience(ctx, f.robin, tr.ID, policy.Audience{Kind: policy.AudienceEveryone}); err != nil {
		t.Fatal(err)
	}
	for _, v := range evs.live {
		if !strings.HasSuffix(v, "|everyone") {
			t.Fatalf("the entry did not follow the audience: %q", v)
		}
	}
	if err := f.t.RemoveFromCalendar(ctx, f.robin, tr.ID); err != nil || len(evs.live) != 0 {
		t.Fatalf("remove from calendar: %v %v", err, evs.live)
	}
	if _, ok, _ := f.t.Calendar(ctx, f.robin, tr.ID); ok {
		t.Fatal("the link stayed")
	}
}

type fakePolls struct{ got []string }

func (p *fakePolls) Realign(_ context.Context, group, hostID string, info polls.HostInfo) (int, error) {
	p.got = append(p.got, hostID+"|"+string(info.Audience.Kind)+"|"+strings.Join(info.Audience.IDs, ","))
	return 1, nil
}

// A vote on where to go hangs off the trip and follows it: a person taken off the trip, or a trip
// narrowed to its travelers, loses the poll.
func TestTripPollsFollowTheTrip(t *testing.T) {
	f, ctx := newFx(t)
	pl := &fakePolls{}
	f.t.Polls = pl
	tr, err := f.t.Create(ctx, f.robin, TripInput{Name: "Coast", Start: "2027-03-01", End: "2027-03-03", Travelers: []string{f.moMem}, ChangeID: cid()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.SetAudience(ctx, f.robin, tr.ID, policy.Audience{Kind: policy.AudienceEveryone}); err != nil {
		t.Fatal(err)
	}
	if len(pl.got) != 1 || pl.got[0] != tr.ID+"|everyone|" {
		t.Fatalf("sharing with everyone: %v", pl.got)
	}
	pl.got = nil
	if _, err := f.t.SetAudience(ctx, f.robin, tr.ID, policy.Audience{Kind: policy.AudienceSelected, IDs: []string{f.robinMem, f.moMem}}); err != nil {
		t.Fatal(err)
	}
	if len(pl.got) != 1 || !strings.HasPrefix(pl.got[0], tr.ID+"|selected|") {
		t.Fatalf("narrowing the trip: %v", pl.got)
	}
	// Taking a traveler off the trip realigns the polls too.
	pl.got = nil
	cur, _ := f.t.Get(ctx, f.robin, tr.ID)
	none := []string{}
	if _, err := f.t.Edit(ctx, f.robin, tr.ID, cur.Revision, TripEdit{Travelers: &none}, cid()); err != nil {
		t.Fatal(err)
	}
	if len(pl.got) != 1 {
		t.Fatalf("editing travelers: %v", pl.got)
	}
}

type fakeNotify struct{ sent []string }

func (n *fakeNotify) Notify(_ context.Context, x notify.Notice) (notify.Outcome, int, error) {
	n.sent = append(n.sent, x.AccountID+"|"+x.Category+"|"+x.RecordRef+"|"+x.Preview)
	var o notify.Outcome
	return o, 1, nil
}

// A week before and the day before, the people on a trip are told once each; the rest of the group is
// not, and the notice names the trip but never the destination.
func TestPreTripReminders(t *testing.T) {
	f, ctx := newFx(t)
	f.t.DB = f.rs.DB
	nt := &fakeNotify{}
	f.t.Notify = nt
	tr, err := f.t.Create(ctx, f.robin, TripInput{Name: "Coast", Destination: "Secret Cove", Start: "2027-03-08", End: "2027-03-10", Travelers: []string{f.moMem}, ChangeID: cid()})
	if err != nil {
		t.Fatal(err)
	}
	later, _ := f.t.Create(ctx, f.robin, TripInput{Name: "Far away", Start: "2027-06-01", End: "2027-06-03", ChangeID: cid()})
	_ = later
	at := func(day string) time.Time { d, _ := time.Parse("2006-01-02", day); return d.Add(8 * time.Hour) }
	n, err := f.t.Sweep(ctx, at("2027-03-01"))
	if err != nil || n != 2 || len(nt.sent) != 2 {
		t.Fatalf("a week before: %d %v %v", n, err, nt.sent)
	}
	for _, s := range nt.sent {
		if !strings.Contains(s, "|trips|"+tr.ID+"|Coast starts in 7 days") || strings.Contains(s, "Secret Cove") {
			t.Fatalf("notice: %q", s)
		}
	}
	if n, _ := f.t.Sweep(ctx, at("2027-03-01")); n != 0 {
		t.Fatalf("the same day told people twice: %d", n)
	}
	if n, _ := f.t.Sweep(ctx, at("2027-03-03")); n != 0 {
		t.Fatalf("a day with nothing due: %d", n)
	}
	nt.sent = nil
	if n, _ := f.t.Sweep(ctx, at("2027-03-07")); n != 2 || !strings.Contains(nt.sent[0], "Coast starts tomorrow") {
		t.Fatalf("the day before: %d %v", n, nt.sent)
	}
	// An archived trip is left alone.
	cur, _ := f.t.Get(ctx, f.robin, tr.ID)
	arch := true
	if _, err := f.t.Edit(ctx, f.robin, tr.ID, cur.Revision, TripEdit{Archived: &arch}, cid()); err != nil {
		t.Fatal(err)
	}
	nt.sent = nil
	if n, _ := f.t.Sweep(ctx, at("2027-03-07")); n != 0 {
		t.Fatalf("archived trip reminded: %v", nt.sent)
	}
}

// Travel document reminders: only the people who may read a booking are told, once, close to the trip, and the
// notice carries neither the booking, its number nor the date.
func TestTravelDocumentReminders(t *testing.T) {
	f, ctx := newFx(t)
	f.t.DB = f.rs.DB
	nt := &fakeNotify{}
	f.t.Notify = nt
	tr, err := f.t.Create(ctx, f.robin, TripInput{Name: "Coast", Start: "2027-03-08", End: "2027-03-10", Travelers: []string{f.moMem}, ChangeID: cid()})
	if err != nil {
		t.Fatal(err)
	}
	soon, err := f.t.AddBooking(ctx, f.robin, tr.ID, BookingInput{Kind: "other", Title: "Passport Cedar", Reference: "P-90210", Expires: "2027-05-01", ChangeID: cid()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.AddBooking(ctx, f.robin, tr.ID, BookingInput{Kind: "other", Title: "Passport Lake", Expires: "2029-01-01", ChangeID: cid()}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.AddBooking(ctx, f.robin, tr.ID, BookingInput{Kind: "other", Title: "Old card", Expires: "2027-03-09", ChangeID: cid()}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.AddBooking(ctx, f.robin, tr.ID, BookingInput{Kind: "other", Title: "Bad day", Expires: "soon", ChangeID: cid()}); !errors.Is(err, ErrBad) {
		t.Fatalf("a bad expiry day: %v", err)
	}
	at := func(day string) time.Time { d, _ := time.Parse("2006-01-02", day); return d.Add(8 * time.Hour) }
	if n, _ := f.t.Sweep(ctx, at("2027-01-01")); n != 0 {
		t.Fatalf("told too early: %v", nt.sent)
	}
	n, err := f.t.Sweep(ctx, at("2027-02-01"))
	if err != nil || n != 2 || len(nt.sent) != 2 {
		t.Fatalf("close to the trip: %d %v %v", n, err, nt.sent)
	}
	var soonSeen, expiredSeen bool
	for _, s := range nt.sent {
		for _, bad := range []string{"Passport", "P-90210", "2027-05-01", "2027-03-09", "Old card"} {
			if strings.Contains(s, bad) {
				t.Fatalf("the notice leaked %q: %q", bad, s)
			}
		}
		soonSeen = soonSeen || strings.Contains(s, "expires soon, check if it needs renewing")
		expiredSeen = expiredSeen || strings.Contains(s, "will have expired by the end of the trip")
	}
	if !soonSeen || !expiredSeen {
		t.Fatalf("wording: %v", nt.sent)
	}
	if n, _ := f.t.Sweep(ctx, at("2027-02-02")); n != 0 {
		t.Fatalf("told twice: %v", nt.sent)
	}
	// A traveler who may not read the booking is told nothing; once chosen as a reader they are.
	if _, err := f.t.SetBookingReaders(ctx, f.robin, tr.ID, []string{f.moMem}); err != nil {
		t.Fatal(err)
	}
	nt.sent = nil
	if n, _ := f.t.Sweep(ctx, at("2027-02-03")); n != 2 {
		t.Fatalf("a new reader was not told: %d %v", n, nt.sent)
	}
	// A changed date is told again.
	if _, err := f.t.EditBooking(ctx, f.robin, soon.ID, soon.Revision, BookingEdit{Expires: ptr("2027-04-01")}, cid()); err != nil {
		t.Fatal(err)
	}
	nt.sent = nil
	if n, _ := f.t.Sweep(ctx, at("2027-02-04")); n != 2 {
		t.Fatalf("a changed date was not told again: %d %v", n, nt.sent)
	}
}

// A trip reused as a template brings its itinerary, moved to the new dates, and nothing private.
func TestCopyATripAsATemplate(t *testing.T) {
	f, ctx := newFx(t)
	src, err := f.t.Create(ctx, f.robin, TripInput{Name: "Coast 2026", Destination: "Secret Cove", Notes: "Bring the kite", Start: "2026-08-10", End: "2026-08-12",
		Travelers: []string{f.moMem}, Guests: []string{"Aunt Wren"}, ChangeID: cid()})
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range []StopInput{
		{Day: "2026-08-10", Kind: "lodging", Title: "Harbour Inn", Start: "15:00", ChangeID: cid()},
		{Day: "2026-08-12", Kind: "activity", Title: "Lighthouse", Start: "10:00", End: "11:30", ChangeID: cid()},
		{Kind: "note", Title: "Ask about the ferry", ChangeID: cid()},
	} {
		if _, err := f.t.AddStop(ctx, f.robin, src.ID, in); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.t.AddBooking(ctx, f.robin, src.ID, BookingInput{Kind: "lodging", Title: "Harbour Inn", Reference: "CONF-4471", Expires: "2027-01-01", ChangeID: cid()}); err != nil {
		t.Fatal(err)
	}
	cp := cid()
	nt, err := f.t.Copy(ctx, f.robin, src.ID, CopyInput{Name: "Coast 2027", Start: "2027-08-16", End: "2027-08-18", Travelers: []string{f.moMem}, ChangeID: cp})
	if err != nil {
		t.Fatal(err)
	}
	if nt.ID == src.ID || nt.Destination != "Secret Cove" || nt.Notes != "Bring the kite" || len(nt.Guests) != 0 || nt.Archived {
		t.Fatalf("copied trip: %+v", nt)
	}
	st, _ := f.t.Itinerary(ctx, f.robin, nt.ID)
	if len(st) != 3 || st[0].Day != "2027-08-16" || st[0].Start != "15:00" || st[1].Day != "2027-08-18" || st[1].End != "11:30" || st[2].Day != "" {
		t.Fatalf("itinerary: %+v", st)
	}
	if bs, _ := f.t.Bookings(ctx, f.robin, nt.ID); len(bs) != 0 {
		t.Fatalf("a booking came across: %v", bs)
	}
	// The same call again makes no second trip and no second stop.
	again, err := f.t.Copy(ctx, f.robin, src.ID, CopyInput{Name: "Coast 2027", Start: "2027-08-16", End: "2027-08-18", Travelers: []string{f.moMem}, ChangeID: cp})
	if err != nil || again.ID != nt.ID {
		t.Fatalf("repeat: %v %v", again.ID, err)
	}
	if st2, _ := f.t.Itinerary(ctx, f.robin, nt.ID); len(st2) != 3 {
		t.Fatalf("a repeat added stops: %d", len(st2))
	}
	// Someone who cannot read the source cannot copy it; without new dates the stops come across unscheduled.
	if _, err := f.t.Copy(ctx, f.jules, src.ID, CopyInput{Name: "Mine", ChangeID: cid()}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("copied a trip they cannot read: %v", err)
	}
	un, err := f.t.Copy(ctx, f.robin, src.ID, CopyInput{Name: "Someday", ChangeID: cid()})
	if err != nil {
		t.Fatal(err)
	}
	if us, _ := f.t.Itinerary(ctx, f.robin, un.ID); len(us) != 3 || us[0].Day != "" || us[0].Start != "" {
		t.Fatalf("undated copy: %+v", us)
	}
}
