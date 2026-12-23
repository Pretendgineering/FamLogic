package calendar

import (
	"context"
	"errors"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/policy"
)

func rideFx(t *testing.T) (*fx, string) {
	f, ctx := newFx(t)
	cal := f.cal(t, f.robin, "Family", &policy.Audience{Kind: policy.AudienceEveryone}, "c1")
	e, err := f.c.CreateEvent(ctx, f.robin, ev(cal.ID, "Soccer", "2026-12-28T16:00:00", "2026-12-28T17:00:00", "Europe/London", "", "e1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.c.Invite(ctx, f.robin, e.ID, []InviteInput{{MemberID: f.julesMem}}); err != nil {
		t.Fatal(err)
	}
	return f, e.ID
}

func TestOfferAskSwapAndHandoversAreRecorded(t *testing.T) {
	f, id := rideFx(t)
	ctx := context.Background()
	// An invitee offers to drive the pickup.
	r, err := f.c.RideAct(ctx, f.jules, id, "", Pickup, RideOffer, "")
	if err != nil || r.Driver != f.julesMem {
		t.Fatalf("%+v %v", r, err)
	}
	// A second offer on a taken ride is refused.
	if _, err := f.c.RideAct(ctx, f.robin, id, "", Pickup, RideOffer, ""); !errors.Is(err, ErrBad) {
		t.Fatalf("second offer: %v", err)
	}
	// The organiser asks Jules to do the drop-off; nothing is assigned until Jules says yes.
	r, err = f.c.RideAct(ctx, f.robin, id, "", Dropoff, RideAsk, f.julesMem)
	if err != nil || r.Driver != "" || r.Asked != f.julesMem {
		t.Fatalf("%+v %v", r, err)
	}
	waiting, _ := f.c.RidesWaiting(ctx, f.jules)
	if len(waiting) != 1 || waiting[0].Leg != Dropoff {
		t.Fatalf("waiting: %+v", waiting)
	}
	if _, err := f.c.RideAct(ctx, f.robin, id, "", Dropoff, RideAccept, ""); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("only the person asked answers: %v", err)
	}
	r, err = f.c.RideAct(ctx, f.jules, id, "", Dropoff, RideAccept, "")
	if err != nil || r.Driver != f.julesMem || r.Asked != "" {
		t.Fatalf("%+v %v", r, err)
	}
	// Jules swaps the pickup to the organiser, who declines; Jules still drives.
	if _, err := f.c.RideAct(ctx, f.jules, id, "", Pickup, RideSwap, f.robinMem); err != nil {
		t.Fatal(err)
	}
	r, err = f.c.RideAct(ctx, f.robin, id, "", Pickup, RideDecline, "")
	if err != nil || r.Driver != f.julesMem || r.Asked != "" {
		t.Fatalf("decline keeps the driver: %+v %v", r, err)
	}
	// A swap that is accepted is a handover.
	f.c.RideAct(ctx, f.jules, id, "", Pickup, RideSwap, f.robinMem)
	r, err = f.c.RideAct(ctx, f.robin, id, "", Pickup, RideAccept, "")
	if err != nil || r.Driver != f.robinMem {
		t.Fatalf("%+v %v", r, err)
	}
	rides, log, err := f.c.Rides(ctx, f.robin, id)
	if err != nil || len(rides) != 2 {
		t.Fatalf("%+v %v", rides, err)
	}
	kinds := ""
	for _, e := range log {
		kinds += e.Kind + " "
	}
	if kinds != "offer ask accept swap decline swap accept " {
		t.Fatalf("log: %q", kinds)
	}
	// Stepping down opens the ride; nobody else can step someone down.
	if _, err := f.c.RideAct(ctx, f.jules, id, "", Pickup, RideStepDown, ""); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("not the driver: %v", err)
	}
	if _, err := f.c.RideAct(ctx, f.robin, id, "", Pickup, RideStepDown, ""); err != nil {
		t.Fatal(err)
	}
	rides, _, _ = f.c.Rides(ctx, f.robin, id)
	if len(rides) != 1 {
		t.Fatalf("an open ride keeps no row: %+v", rides)
	}
}

func TestRidesStayWithPeopleInTheEvent(t *testing.T) {
	f, id := rideFx(t)
	ctx := context.Background()
	// Casey can read the family calendar but is not invited: no offers, and cannot be asked.
	if _, err := f.c.RideAct(ctx, f.casey, id, "", Dropoff, RideOffer, ""); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("uninvited offer: %v", err)
	}
	if _, err := f.c.RideAct(ctx, f.robin, id, "", Dropoff, RideAsk, f.caseyMem); !errors.Is(err, ErrBad) {
		t.Fatalf("asking someone outside the event: %v", err)
	}
	// An invitee cannot ask someone else to drive (that needs the right to edit the event).
	if _, err := f.c.RideAct(ctx, f.jules, id, "", Dropoff, RideAsk, f.robinMem); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("invitee asking: %v", err)
	}
	// Bad leg, action, date.
	if _, err := f.c.RideAct(ctx, f.robin, id, "", "ride", RideOffer, ""); !errors.Is(err, ErrBad) {
		t.Fatalf("leg: %v", err)
	}
	if _, err := f.c.RideAct(ctx, f.robin, id, "", Pickup, "take", ""); !errors.Is(err, ErrBad) {
		t.Fatalf("action: %v", err)
	}
	if _, err := f.c.RideAct(ctx, f.robin, id, "2030-01-01T00:00:00", Pickup, RideOffer, ""); !errors.Is(err, ErrBad) {
		t.Fatalf("date: %v", err)
	}
	// Anyone who can read the event sees who drives, with no location.
	f.c.RideAct(ctx, f.robin, id, "", Pickup, RideOffer, "")
	rides, _, err := f.c.Rides(ctx, f.casey, id)
	if err != nil || len(rides) != 1 || rides[0].Driver != f.robinMem {
		t.Fatalf("%+v %v", rides, err)
	}
}

func TestAskingSomeoneToDriveTellsThemAndAFailureDoesNotUndoIt(t *testing.T) {
	f, id := rideFx(t)
	ctx := context.Background()
	n := &fakeNotifier{}
	f.c.Notify = n
	if _, err := f.c.RideAct(ctx, f.robin, id, "", Dropoff, RideAsk, f.julesMem); err != nil {
		t.Fatal(err)
	}
	if len(n.got) != 1 || n.got[0].RecordRef != id || n.got[0].GroupID != f.group {
		t.Fatalf("%+v", n.got)
	}
	// An offer, an answer and a step down tell no one.
	f.c.RideAct(ctx, f.jules, id, "", Dropoff, RideAccept, "")
	f.c.RideAct(ctx, f.jules, id, "", Pickup, RideOffer, "")
	if len(n.got) != 1 {
		t.Fatalf("only a request is announced: %+v", n.got)
	}
	// A broken outbox does not undo the request.
	n.fail = true
	r, err := f.c.RideAct(ctx, f.robin, id, "", Pickup, RideAsk, f.robinMem)
	_ = r
	if err == nil {
		t.Fatal("asking yourself should be refused")
	}
	r, err = f.c.RideAct(ctx, f.jules, id, "", Pickup, RideSwap, f.robinMem)
	if err != nil || r.Asked != f.robinMem {
		t.Fatalf("%+v %v", r, err)
	}
}
