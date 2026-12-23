package calendar

import (
	"context"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/policy"
)

type fakeSlots []RoutineSlot

func (f fakeSlots) Slots(context.Context, Actor, time.Time, time.Time) ([]RoutineSlot, error) {
	return f, nil
}

func kinds(h []Hint) map[string]int {
	m := map[string]int{}
	for _, x := range h {
		m[x.Kind]++
	}
	return m
}

func TestHintsAdviseOnRidesAndClashesAndChangeNothing(t *testing.T) {
	f, ctx := newFx(t)
	cal := f.cal(t, f.robin, "Family", &policy.Audience{Kind: policy.AudienceEveryone}, "c1")
	a, _ := f.c.CreateEvent(ctx, f.robin, ev(cal.ID, "Soccer", "2026-12-28T16:00:00", "2026-12-28T17:00:00", "UTC", "", "e1"))
	b, _ := f.c.CreateEvent(ctx, f.robin, ev(cal.ID, "Piano", "2026-12-28T17:00:00", "2026-12-28T18:00:00", "UTC", "", "e2"))
	c, _ := f.c.CreateEvent(ctx, f.robin, ev(cal.ID, "Dentist", "2026-12-28T17:10:00", "2026-12-28T17:40:00", "UTC", "", "e3"))
	for _, id := range []string{a.ID, b.ID, c.ID} {
		if err := f.c.Invite(ctx, f.robin, id, []InviteInput{{MemberID: f.julesMem}}); err != nil {
			t.Fatal(err)
		}
	}
	from, to := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)
	if h, err := f.c.Hints(ctx, f.casey, from, to); err != nil || len(h) != 0 {
		t.Fatalf("no rides arranged, no hints: %+v %v", h, err)
	}
	// Jules drives the pickup after Soccer (ends 17:00) and the drop-off at Piano (starts 17:00): the two duties overlap.
	f.c.RideAct(ctx, f.jules, a.ID, "", Pickup, RideOffer, "")
	f.c.RideAct(ctx, f.jules, b.ID, "", Dropoff, RideOffer, "")
	f.c.RideAct(ctx, f.robin, b.ID, "", Pickup, RideAsk, f.julesMem)
	f.c.Routines = fakeSlots{{RoutineID: "r1", Title: "Bedtime", Members: []string{f.julesMem}, Start: time.Date(2026, 12, 28, 17, 30, 0, 0, time.UTC)}}
	h, err := f.c.Hints(ctx, f.casey, from, to)
	if err != nil {
		t.Fatal(err)
	}
	got := kinds(h)
	if got[HintDriverClash] != 1 || got[HintDriverBusy] != 4 || got[HintRideAsked] != 1 || got[HintRideOpen] != 1 || got[HintRoutineClash] != 2 {
		t.Fatalf("%v\n%+v", got, h)
	}
	// Reading hints changed no ride.
	rides, _, _ := f.c.Rides(ctx, f.robin, b.ID)
	if len(rides) != 2 {
		t.Fatalf("%+v", rides)
	}
	if _, err := f.c.Hints(ctx, f.casey, from, from.Add(MaxHintSpan+time.Hour)); err == nil {
		t.Fatal("a window past the limit was answered")
	}
}

func TestHintsNeverNameWhatTheViewerCannotRead(t *testing.T) {
	f, ctx := newFx(t)
	family := f.cal(t, f.robin, "Family", &policy.Audience{Kind: policy.AudienceEveryone}, "c1")
	mine := f.cal(t, f.jules, "Jules", nil, "c2") // private to Jules
	a, _ := f.c.CreateEvent(ctx, f.robin, ev(family.ID, "Soccer", "2026-12-28T16:00:00", "2026-12-28T17:00:00", "UTC", "", "e1"))
	f.c.Invite(ctx, f.robin, a.ID, []InviteInput{{MemberID: f.julesMem}})
	f.c.CreateEvent(ctx, f.jules, ev(mine.ID, "Job interview", "2026-12-28T17:00:00", "2026-12-28T18:00:00", "UTC", "", "e2"))
	f.c.RideAct(ctx, f.jules, a.ID, "", Pickup, RideOffer, "")
	from, to := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)
	h, err := f.c.Hints(ctx, f.robin, from, to)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range h {
		if x.OtherEvent == "Job interview" {
			t.Fatalf("a private event was named to someone who cannot read it: %+v", x)
		}
	}
	h, _ = f.c.Hints(ctx, f.jules, from, to)
	if kinds(h)[HintDriverBusy] != 1 {
		t.Fatalf("the owner sees their own clash: %+v", h)
	}
}
