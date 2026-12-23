package journeys

import (
	"errors"
	"testing"
	"time"
)

func TestDepartureAndEtaAreSeparateGrantsAndNeverCarryAPosition(t *testing.T) {
	f, ctx := newFx(t)
	j, err := f.c.Start(ctx, f.jules, Input{Destination: "Soccer practice", Minutes: 25, Recipients: []RecipientInput{
		{Member: f.robinMem, Departure: true, ETA: true},
		{Member: f.patMem, Departure: true},
	}})
	if err != nil || j.Status != Active || j.EtaState != EtaOK {
		t.Fatalf("start: %v %+v", err, j)
	}
	if len(f.sent) != 2 {
		t.Fatalf("both recipients with the departure grant are told once, got %v", f.sent)
	}
	robin, _ := f.c.Incoming(ctx, f.robin)
	if len(robin) != 1 || robin[0].EtaAt == "" || robin[0].EtaState != EtaOK || robin[0].Destination != "Soccer practice" {
		t.Fatalf("robin has the ETA grant: %+v", robin)
	}
	pat, _ := f.c.Incoming(ctx, f.pat)
	if len(pat) != 1 || pat[0].EtaAt != "" || pat[0].EtaState != "" {
		t.Fatalf("pat has departure only and must not see the ETA: %+v", pat)
	}
	jules, _ := f.c.Incoming(ctx, f.jules)
	if len(jules) != 0 {
		t.Fatal("the traveller is not a recipient of their own journey")
	}
}

func TestOnlyASignificantDelayTellsRecipientsAndStaleIsLabelled(t *testing.T) {
	f, ctx := newFx(t)
	j, _ := f.c.Start(ctx, f.jules, Input{Destination: "Airport", Minutes: 30, Recipients: []RecipientInput{{Member: f.robinMem, ETA: true}}})
	f.sent = nil
	if _, err := f.c.SetETA(ctx, f.jules, j.ID, 33); err != nil || len(f.sent) != 0 {
		t.Fatalf("a small change is not a notice: %v %v", err, f.sent)
	}
	if _, err := f.c.SetETA(ctx, f.jules, j.ID, 45); err != nil || len(f.sent) != 1 {
		t.Fatalf("a delay of 10 minutes or more is: %v %v", err, f.sent)
	}
	*f.now = f.now.Add(25 * time.Minute)
	in, _ := f.c.Incoming(ctx, f.robin)
	if len(in) != 1 || in[0].EtaState != EtaStale {
		t.Fatalf("an estimate not refreshed for a while is stale: %+v", in)
	}
	none, _ := f.c.Start(ctx, f.jules, Input{Destination: "Library", Recipients: []RecipientInput{{Member: f.robinMem, ETA: true}}})
	if none.EtaState != EtaUnavailable {
		t.Fatalf("no estimate is unavailable, not zero: %+v", none)
	}
}

func TestArrivalCancelAndTimeoutEndItAndTellEachPersonOnce(t *testing.T) {
	f, ctx := newFx(t)
	j, _ := f.c.Start(ctx, f.jules, Input{Destination: "School", Minutes: 10, Recipients: []RecipientInput{{Member: f.robinMem, Departure: true, ETA: true}, {Member: f.patMem, ETA: true}}})
	f.sent = nil
	if _, err := f.c.Arrive(ctx, f.jules, j.ID); err != nil || len(f.sent) != 2 {
		t.Fatalf("arrive tells each person once: %v %v", err, f.sent)
	}
	if _, err := f.c.Cancel(ctx, f.jules, j.ID); !errors.Is(err, ErrEnded) {
		t.Fatalf("an ended journey cannot be ended again: %v", err)
	}
	if in, _ := f.c.Incoming(ctx, f.robin); len(in) != 0 {
		t.Fatal("an ended journey is not shown")
	}
	k, _ := f.c.Start(ctx, f.jules, Input{Destination: "Lake", ExpiresMinute: 60, Recipients: []RecipientInput{{Member: f.robinMem, Departure: true}}})
	*f.now = f.now.Add(61 * time.Minute)
	if mine, _ := f.c.Mine(ctx, f.jules); len(mine) != 0 {
		t.Fatalf("a journey that timed out is over: %+v", mine)
	}
	if _, err := f.c.SetETA(ctx, f.jules, k.ID, 5); !errors.Is(err, ErrEnded) {
		t.Fatalf("no updates after timeout: %v", err)
	}
}

func TestOnlyTheTravellerChangesAJourneyAndRecipientsMustBeMembers(t *testing.T) {
	f, ctx := newFx(t)
	j, _ := f.c.Start(ctx, f.jules, Input{Destination: "Home", Recipients: []RecipientInput{{Member: f.robinMem, Departure: true}}})
	if _, err := f.c.Cancel(ctx, f.robin, j.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a recipient cannot end someone else's journey: %v", err)
	}
	for name, in := range map[string]Input{
		"self":        {Destination: "x", Recipients: []RecipientInput{{Member: f.julesMem, ETA: true}}},
		"stranger":    {Destination: "x", Recipients: []RecipientInput{{Member: "mem_nobody", ETA: true}}},
		"no grant":    {Destination: "x", Recipients: []RecipientInput{{Member: f.robinMem}}},
		"duplicate":   {Destination: "x", Recipients: []RecipientInput{{Member: f.robinMem, ETA: true}, {Member: f.robinMem, Departure: true}}},
		"no place":    {Destination: ""},
		"bad minutes": {Destination: "x", Minutes: -1},
	} {
		if _, err := f.c.Start(ctx, f.jules, in); !errors.Is(err, ErrBad) {
			t.Fatalf("%s should be refused: %v", name, err)
		}
	}
}

func TestSavedTripsStartInOneTapAndSkipPeopleWhoLeft(t *testing.T) {
	f, ctx := newFx(t)
	s, err := f.c.Save(ctx, f.jules, "School run", Input{Destination: "School", Minutes: 15, Recipients: []RecipientInput{{Member: f.robinMem, Departure: true, ETA: true}, {Member: f.patMem, ETA: true}}})
	if err != nil {
		t.Fatal(err)
	}
	if l, _ := f.c.Saved(ctx, f.jules); len(l) != 1 || l[0].Name != "School run" {
		t.Fatalf("saved: %+v", l)
	}
	if l, _ := f.c.Saved(ctx, f.robin); len(l) != 0 {
		t.Fatal("saved trips are private to their owner")
	}
	if _, err := f.db.Exec(`UPDATE memberships SET removed_at = ? WHERE id = ?`, stamp(*f.now), f.patMem); err != nil {
		t.Fatal(err)
	}
	j, err := f.c.StartSaved(ctx, f.jules, s.ID)
	if err != nil || len(j.Recipients) != 1 || j.Recipients[0].Member != f.robinMem || j.EtaState != EtaOK {
		t.Fatalf("start saved: %v %+v", err, j)
	}
	if err := f.c.RemoveSaved(ctx, f.jules, s.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.StartSaved(ctx, f.jules, s.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("removed trip: %v", err)
	}
}
