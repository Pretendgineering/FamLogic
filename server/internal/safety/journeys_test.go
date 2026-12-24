package safety

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

func TestJourneyIsWaitingUntilSomeoneAcknowledgesAndThenWatched(t *testing.T) {
	f, ctx := newFx(t)
	j, err := f.c.StartJourney(ctx, f.robin, JourneyInput{Destination: "School", DurationMin: 30, Watchers: []string{f.julesMem, f.patMem}})
	if err != nil || j.Watching != "waiting" || len(j.Watchers) != 2 || len(f.sent) != 2 {
		t.Fatalf("start: %v %+v %v", err, j, f.sent)
	}
	for _, w := range j.Watchers {
		if w.State != WatcherRequested {
			t.Fatalf("nobody is watching until they say so: %+v", w)
		}
	}
	if _, err := f.c.StartJourney(ctx, f.robin, JourneyInput{DurationMin: 10}); !errors.Is(err, ErrBad) {
		t.Fatalf("one active journey at a time: %v", err)
	}
	f.sent = nil
	seen, err := f.c.WatchJourney(ctx, f.jules, j.ID)
	if err != nil || len(seen.Watchers) != 1 || seen.Watchers[0].State != WatcherAcknowledged || seen.Watching != "watched" || len(f.sent) != 1 {
		t.Fatalf("a watcher sees only their own row and the owner is told: %v %+v %v", err, seen, f.sent)
	}
	mine, _ := f.c.Journeys(ctx, f.robin)
	if len(mine) != 1 || mine[0].Watching != "watched" || len(mine[0].Watchers) != 2 {
		t.Fatalf("the owner sees who is watching and who has not answered: %+v", mine)
	}
	if _, err := f.c.WatchJourney(ctx, f.pat, "sfj_nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}
	other, _ := f.c.Journeys(ctx, f.jules)
	if len(other) != 1 {
		t.Fatalf("a watcher lists the journeys they were asked to watch: %+v", other)
	}
}

func TestJourneyMissedWarnsWatchersThenEscalatesOnlyIfNobodyAcknowledges(t *testing.T) {
	f, ctx := newFx(t)
	contactsOf(f, t, ContactInput{f.patMem, RolePrimary}, ContactInput{f.julesMem, RoleEscalation})
	j, _ := f.c.StartJourney(ctx, f.robin, JourneyInput{DurationMin: 30, GraceMin: 10, Watchers: []string{f.patMem}})
	f.c.WatchJourney(ctx, f.pat, j.ID)
	f.sent = nil
	*f.now = f.now.Add(39 * time.Minute)
	f.c.Sweep(ctx)
	if len(f.sent) != 0 {
		t.Fatalf("not yet missed inside the grace: %v", f.sent)
	}
	*f.now = f.now.Add(2 * time.Minute)
	f.c.Sweep(ctx)
	if len(f.sent) != 1 || f.sent[0].account != "acc_pat" {
		t.Fatalf("the person who acknowledged watching is warned: %v", f.sent)
	}
	f.c.Sweep(ctx)
	if len(f.sent) != 1 {
		t.Fatalf("warned once: %v", f.sent)
	}
	got, _ := f.c.Journeys(ctx, f.robin)
	if got[0].State != JourneyMissed {
		t.Fatalf("state: %+v", got[0])
	}
	*f.now = f.now.Add(16 * time.Minute)
	f.c.Sweep(ctx)
	if len(f.sent) != 2 || f.sent[1].account != "acc_jules" || f.sent[1].priority != "urgent" {
		t.Fatalf("nobody acknowledged, so the escalation contact is told urgently: %v", f.sent)
	}
	f.sent = nil
	done, err := f.c.ArriveJourney(ctx, f.robin, j.ID)
	if err != nil || done.State != JourneyArrived || len(f.sent) == 0 {
		t.Fatalf("a late arrival resolves it and tells those who were warned: %v %+v %v", err, done, f.sent)
	}
}

func TestJourneyWithNoWatcherWarnsFirstContactsAndAcknowledgementStopsEscalation(t *testing.T) {
	f, ctx := newFx(t)
	contactsOf(f, t, ContactInput{f.patMem, RolePrimary}, ContactInput{f.julesMem, RoleEscalation})
	j, _ := f.c.StartJourney(ctx, f.robin, JourneyInput{DurationMin: 10, CheckInEvery: 5})
	if j.Watching != "nobody" {
		t.Fatalf("nobody chosen says so: %+v", j)
	}
	*f.now = f.now.Add(6 * time.Minute)
	if _, err := f.c.JourneyCheckIn(ctx, f.robin, j.ID); err != nil {
		t.Fatal(err)
	}
	*f.now = f.now.Add(20 * time.Minute)
	f.sent = nil
	f.c.Sweep(ctx)
	if len(f.sent) != 1 || f.sent[0].account != "acc_pat" {
		t.Fatalf("with nobody watching the first contacts are warned: %v", f.sent)
	}
	al, _ := f.c.Alerts(ctx, f.pat)
	if len(al) != 1 {
		t.Fatalf("alerts: %+v", al)
	}
	f.c.Acknowledge(ctx, f.pat, al[0].ID)
	*f.now = f.now.Add(20 * time.Minute)
	f.sent = nil
	f.c.Sweep(ctx)
	if len(f.sent) != 0 {
		t.Fatalf("an acknowledged warning is not escalated: %v", f.sent)
	}
}

func TestJourneyExtendLimitsAndPracticeSendsNothing(t *testing.T) {
	f, ctx := newFx(t)
	contactsOf(f, t, ContactInput{f.patMem, RolePrimary})
	p, err := f.c.StartJourney(ctx, f.robin, JourneyInput{DurationMin: 10, Practice: true, Watchers: []string{f.patMem}})
	if err != nil || len(f.sent) != 0 {
		t.Fatalf("practice asks nobody: %v %v", err, f.sent)
	}
	for i := 0; i < MaxExtensions; i++ {
		if _, err := f.c.ExtendJourney(ctx, f.robin, p.ID, 15); err != nil {
			t.Fatalf("extend %d: %v", i, err)
		}
	}
	if _, err := f.c.ExtendJourney(ctx, f.robin, p.ID, 15); !errors.Is(err, ErrBad) {
		t.Fatalf("at most %d extensions: %v", MaxExtensions, err)
	}
	if _, err := f.c.ExtendJourney(ctx, f.pat, p.ID, 15); !errors.Is(err, ErrNotFound) {
		t.Fatalf("only the person extends: %v", err)
	}
	*f.now = f.now.Add(3 * time.Hour)
	f.c.Sweep(ctx)
	if len(f.sent) != 0 {
		t.Fatalf("a missed practice journey sends nothing: %v", f.sent)
	}
	if _, err := f.c.StartJourney(ctx, f.robin, JourneyInput{DurationMin: 2}); !errors.Is(err, ErrBad) {
		t.Fatalf("too short: %v", err)
	}
	if _, err := f.c.StartJourney(ctx, f.robin, JourneyInput{DurationMin: 20, Watchers: []string{"mem_nobody"}}); !errors.Is(err, ErrBad) {
		t.Fatalf("watcher must be in the group: %v", err)
	}
}

func TestAJourneyToAPlaceEndsAsArrivedWhenTheyArriveThereAndTellsWatchers(t *testing.T) {
	f, ctx := newFx(t)
	f.c.PlaceName = func(_ context.Context, _ records.Actor, p string) (string, bool) {
		return "School", p == "pl_school"
	}
	if _, err := f.c.StartJourney(ctx, f.robin, JourneyInput{DurationMin: 30, DestinationPlaceID: "pl_hidden"}); !errors.Is(err, ErrBad) {
		t.Fatalf("a place the person cannot see is refused: %v", err)
	}
	j, err := f.c.StartJourney(ctx, f.robin, JourneyInput{DurationMin: 30, DestinationPlaceID: "pl_school", Watchers: []string{f.julesMem}})
	if err != nil || j.Destination != "School" || !j.DetectsArrival {
		t.Fatalf("the place names the journey when no label is given: %+v %v", j, err)
	}
	f.c.WatchJourney(ctx, f.jules, j.ID)
	f.sent = nil
	if n, err := f.c.ArrivedAt(ctx, f.group, f.robinMem, "pl_elsewhere", 10.5, 20.25); err != nil || n != 0 {
		t.Fatalf("a different place changes nothing: %d %v", n, err)
	}
	if n, err := f.c.ArrivedAt(ctx, f.group, f.julesMem, "pl_school", 10.5, 20.25); err != nil || n != 0 {
		t.Fatalf("someone else arriving changes nothing: %d %v", n, err)
	}
	f.c.Zones = insideZone(true)
	if n, err := f.c.ArrivedAt(ctx, f.group, f.robinMem, "pl_school", 10.5, 20.25); err != nil || n != 0 {
		t.Fatalf("inside a private zone nothing is announced: %d %v", n, err)
	}
	f.c.Zones = insideZone(false)
	if n, err := f.c.ArrivedAt(ctx, f.group, f.robinMem, "pl_school", 10.5, 20.25); err != nil || n != 1 {
		t.Fatalf("arriving ends it: %d %v", n, err)
	}
	mine, _ := f.c.Journeys(ctx, f.robin)
	if len(mine) != 1 || mine[0].State != JourneyArrived || len(f.sent) != 1 {
		t.Fatalf("it ended as arrived and the watcher was told once: %+v %v", mine, f.sent)
	}
	if n, _ := f.c.ArrivedAt(ctx, f.group, f.robinMem, "pl_school", 10.5, 20.25); n != 0 {
		t.Fatalf("an ended journey is not ended twice: %d", n)
	}
}

type insideZone bool

func (z insideZone) Inside(context.Context, string, string, float64, float64) (bool, error) {
	return bool(z), nil
}
