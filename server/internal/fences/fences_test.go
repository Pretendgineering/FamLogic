package fences

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/places"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

var base = places.Point{Lat: 10, Lng: 20}

func at(north float64) places.Point { return places.Point{Lat: base.Lat + north/111320, Lng: base.Lng} }

func (f *fx) home(t *testing.T) places.Place {
	t.Helper()
	p, err := f.pl.Create(context.Background(), f.jules, places.Input{Name: "Home", Shape: places.Circle, Centre: base, RadiusM: 100, Shared: true})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func (f *fx) see(t *testing.T, north float64) {
	t.Helper()
	*f.now = f.now.Add(time.Minute)
	if err := f.c.Observe(context.Background(), f.robin, f.robinMem, at(north)); err != nil {
		t.Fatal(err)
	}
}

func TestArrivalNeedsTwoReadingsAndTheFirstReadingIsQuiet(t *testing.T) {
	f, ctx := newFx(t)
	home := f.home(t)
	r, err := f.c.Create(ctx, f.robin, Input{PlaceID: home.ID, Direction: Arrive, Text: "Take the bins out"})
	if err != nil || r.PlaceName != "Home" || r.CooldownMin != DefaultCooldown {
		t.Fatalf("a reminder: %+v %v", r, err)
	}
	f.see(t, 500) // first reading ever: far away, sets the start quietly
	f.see(t, 50)  // one reading inside: not yet
	if len(f.sent) != 0 {
		t.Fatalf("one reading is not an arrival: %v", f.sent)
	}
	f.see(t, 500) // back out: the count starts again
	f.see(t, 40)
	if len(f.sent) != 0 {
		t.Fatalf("a jump in and out is not an arrival: %v", f.sent)
	}
	f.see(t, 30)
	if len(f.sent) != 1 || f.sent[0].ref != r.ID || f.sent[0].account != "acc_robin" {
		t.Fatalf("two in a row arrive and tell Robin once: %v", f.sent)
	}
	f.see(t, 20)
	f.see(t, 10)
	if len(f.sent) != 1 {
		t.Fatalf("staying does not fire again: %v", f.sent)
	}
}

func TestSwitchingOnWhileAlreadyAtAPlaceIsNotAnArrival(t *testing.T) {
	f, ctx := newFx(t)
	home := f.home(t)
	f.c.Create(ctx, f.robin, Input{PlaceID: home.ID, Direction: Arrive, Text: "Hello"})
	f.see(t, 10)
	f.see(t, 10)
	f.see(t, 10)
	if len(f.sent) != 0 {
		t.Fatalf("already inside at the first reading: %v", f.sent)
	}
}

func TestLeavingNeedsTheMarginAndOnceRemindersAreUsedUp(t *testing.T) {
	f, ctx := newFx(t)
	home := f.home(t)
	leave, _ := f.c.Create(ctx, f.robin, Input{PlaceID: home.ID, Direction: Leave, Text: "Lock up", Once: true})
	f.see(t, 20)
	f.see(t, 105) // outside the circle but inside the margin: still at home
	f.see(t, 110)
	if len(f.sent) != 0 {
		t.Fatalf("the edge does not flicker: %v", f.sent)
	}
	f.see(t, 150) // past the margin (100 + 30)
	f.see(t, 160)
	if len(f.sent) != 1 || f.sent[0].ref != leave.ID {
		t.Fatalf("leaving fires: %v", f.sent)
	}
	f.see(t, 20)
	f.see(t, 20)
	f.see(t, 160)
	f.see(t, 160)
	if len(f.sent) != 1 {
		t.Fatalf("a one-time reminder is used up: %v", f.sent)
	}
	got, _ := f.c.List(ctx, f.robin)
	if len(got) != 1 || !got[0].Done || got[0].LastFired == "" {
		t.Fatalf("it shows as done: %+v", got)
	}
}

func TestCooldownAndOwnershipAndChecks(t *testing.T) {
	f, ctx := newFx(t)
	home := f.home(t)
	arrive, _ := f.c.Create(ctx, f.robin, Input{PlaceID: home.ID, Direction: Arrive, Text: "Feed the cat", CooldownMin: 30})
	f.see(t, 500)
	f.see(t, 10)
	f.see(t, 10) // fires
	f.see(t, 500)
	f.see(t, 500)
	f.see(t, 10)
	f.see(t, 10) // five minutes later: inside the cooldown
	if len(f.sent) != 1 {
		t.Fatalf("the cooldown holds: %v", f.sent)
	}
	*f.now = f.now.Add(time.Hour)
	f.see(t, 500)
	f.see(t, 500)
	f.see(t, 10)
	f.see(t, 10)
	if len(f.sent) != 2 {
		t.Fatalf("after the cooldown it fires again: %v", f.sent)
	}
	if got, _ := f.c.List(ctx, f.jules); len(got) != 0 {
		t.Fatalf("a reminder is only its owner's: %+v", got)
	}
	if err := f.c.Remove(ctx, f.jules, arrive.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("someone else cannot remove it: %v", err)
	}
	for i, in := range []Input{{PlaceID: home.ID, Direction: "near", Text: "x"}, {PlaceID: home.ID, Direction: Arrive, Text: " "}, {PlaceID: home.ID, Direction: Arrive, Text: "x", CooldownMin: -1}} {
		if _, err := f.c.Create(ctx, f.robin, in); !errors.Is(err, ErrBad) {
			t.Fatalf("case %d accepted: %v", i, err)
		}
	}
	if _, err := f.c.Create(ctx, f.robin, Input{PlaceID: "pl_nope", Direction: Arrive, Text: "x"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unknown place: %v", err)
	}
	if err := f.c.Remove(ctx, f.robin, arrive.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.c.List(ctx, f.robin); len(got) != 0 {
		t.Fatalf("removed: %+v", got)
	}
}

func TestASettledArrivalTellsWhatWaitsForIt(t *testing.T) {
	f, _ := newFx(t)
	home := f.home(t)
	var told []string
	f.c.OnArrive = func(_ context.Context, group, account, place string) error {
		told = append(told, account+" "+place)
		return nil
	}
	f.see(t, 500)
	f.see(t, 50)
	if len(told) != 0 {
		t.Fatalf("one reading is not an arrival: %v", told)
	}
	f.see(t, 30)
	f.see(t, 20)
	if len(told) != 1 || told[0] != "acc_robin "+home.ID {
		t.Fatalf("a settled arrival is told once, with no reminder needed: %v", told)
	}
}

func TestEverySettledArrivalAndDepartureIsToldToTheMap(t *testing.T) {
	f, _ := newFx(t)
	home := f.home(t)
	var seen []string
	f.c.OnVisit = func(_ context.Context, _ records.Actor, member, place, dir string, _ places.Point) error {
		seen = append(seen, member+" "+place+" "+dir)
		return nil
	}
	f.see(t, 500)
	f.see(t, 30)
	if len(seen) != 0 {
		t.Fatalf("one reading settles nothing: %v", seen)
	}
	f.see(t, 20)
	f.see(t, 400)
	f.see(t, 400)
	want := []string{f.robinMem + " " + home.ID + " arrive", f.robinMem + " " + home.ID + " leave"}
	if len(seen) != 2 || seen[0] != want[0] || seen[1] != want[1] {
		t.Fatalf("an arrival then a departure, each once: %v", seen)
	}
}
