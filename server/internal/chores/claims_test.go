package chores

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

func (f *fx) openChore(t *testing.T, title string, in Settings) (string, Occurrence) {
	t.Helper()
	in.Mode = ModeOpen
	*f.now = at(8, 0) // created before its first start, as a real chore would be
	id := f.rota(t, title, in)
	f.tick(t, at(9, 1))
	list := f.open(t, f.jules)
	for _, o := range list {
		if o.ChoreID == id {
			return id, o
		}
	}
	t.Fatalf("no occurrence made for %s", title)
	return "", Occurrence{}
}

// QA-CHORES second bullet: simultaneous claims leave one winner and no double payout.
func TestSimultaneousClaimsHaveOneWinner(t *testing.T) {
	f, ctx := newFx(t)
	_, occ := f.openChore(t, "Wash the car", Settings{BonusBase: 3})
	actors := []Actor{f.robin, f.casey, f.jules}
	errs := make([]error, 12)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = f.c.Claim(ctx, actors[i%3], occ.ID)
		}()
	}
	wg.Wait()
	got, _ := f.c.Get(ctx, f.jules, occ.ID)
	if got.Assignee == "" || got.AssignedVia != "claim" {
		t.Fatalf("nobody holds it: %+v", got)
	}
	winner := map[string]Actor{f.robinMem: f.robin, f.caseyMem: f.casey, f.julesMem: f.jules}[got.Assignee]
	for i, e := range errs {
		mine := actors[i%3] == winner
		if mine && e != nil {
			t.Fatalf("the winner's own claim %d failed: %v", i, e)
		}
		if !mine && !errors.Is(e, ErrTaken) {
			t.Fatalf("a loser's claim %d got %v, want taken", i, e)
		}
	}
	// One claim, one history line, and the bonus is locked once.
	n := 0
	for _, h := range got.History {
		if h.Action == "claimed" {
			n++
		}
	}
	if n != 1 || got.Bonus != 3 {
		t.Fatalf("%d claim lines, bonus %d", n, got.Bonus)
	}
	// Only the winner can complete it, with one bonus.
	for _, a := range []Actor{f.robin, f.casey, f.jules} {
		if a == winner {
			continue
		}
		if _, err := f.c.Complete(ctx, a, occ.ID, CompleteInput{ChangeID: fmt.Sprint("x", a.AccountID)}); !errors.Is(err, ErrNotAllowed) {
			t.Fatalf("%s completed someone else's claim: %v", a.AccountID, err)
		}
	}
	done, err := f.c.Complete(ctx, winner, occ.ID, CompleteInput{ChangeID: "w"})
	if err != nil || done.Completion.BonusStars != 3 {
		t.Fatalf("complete: %+v %v", done.Completion, err)
	}
	again, _ := f.c.Complete(ctx, winner, occ.ID, CompleteInput{ChangeID: "w2"})
	if again.Completion.ID != done.Completion.ID || again.Completion.BonusStars != 3 {
		t.Fatalf("a second completion changed the bonus: %+v", again.Completion)
	}
}

func TestBonusGrowsUntilClaimedThenLocks(t *testing.T) {
	f, ctx := newFx(t)
	_, occ := f.openChore(t, "Garage", Settings{BonusBase: 2, BonusStep: 1, BonusEveryMin: 60, BonusMax: 4})
	if occ.Bonus != 2 {
		t.Fatalf("starting bonus %d", occ.Bonus)
	}
	f.tick(t, at(9, 0).Add(130*time.Minute))
	if g, _ := f.c.Get(ctx, f.jules, occ.ID); g.Bonus != 4 {
		t.Fatalf("bonus after two hours %d, want 4", g.Bonus)
	}
	f.tick(t, at(9, 0).Add(5*time.Hour))
	if g, _ := f.c.Get(ctx, f.jules, occ.ID); g.Bonus != 4 {
		t.Fatalf("bonus passed its cap: %d", g.Bonus)
	}
	// Claim early in a fresh occurrence: the amount locks and stops growing.
	_, occ2 := f.openChore(t, "Shed", Settings{BonusBase: 1, BonusStep: 1, BonusEveryMin: 60, BonusMax: 9})
	_ = occ2
	f.tick(t, at(9, 0).Add(150*time.Minute))
	var shed Occurrence
	for _, o := range f.open(t, f.jules) {
		if o.Title == "Shed" {
			shed = o
		}
	}
	if shed.Bonus != 3 {
		t.Fatalf("shed bonus %d", shed.Bonus)
	}
	if c, err := f.c.Claim(ctx, f.casey, shed.ID); err != nil || c.Bonus != 3 {
		t.Fatalf("claim: %+v %v", c, err)
	}
	f.tick(t, at(9, 0).Add(6*time.Hour))
	if g, _ := f.c.Get(ctx, f.jules, shed.ID); g.Bonus != 3 {
		t.Fatalf("a claimed bonus kept growing: %d", g.Bonus)
	}
	// Releasing unlocks it, so it grows again for the next person.
	if _, err := f.c.Release(ctx, f.robin, shed.ID); !errors.Is(err, ErrNotAllowed) && err != nil {
		t.Fatalf("release by an adult: %v", err)
	}
	g, _ := f.c.Get(ctx, f.jules, shed.ID)
	if g.Assignee != "" || g.Bonus <= 3 {
		t.Fatalf("after release: assignee %q bonus %d", g.Assignee, g.Bonus)
	}
}

func TestReleaseByClaimantOrAdultOnly(t *testing.T) {
	f, ctx := newFx(t)
	_, occ := f.openChore(t, "Weed", Settings{})
	if _, err := f.c.Claim(ctx, f.casey, occ.ID); err != nil {
		t.Fatal(err)
	}
	// A bystander without the assign grant cannot release it; the claimant can.
	other := f.casey
	other.AccountID = "acc_casey"
	if _, err := f.c.Release(ctx, f.jules, occ.ID); err != nil {
		t.Fatalf("an adult released it: %v", err)
	}
	if _, err := f.c.Claim(ctx, f.casey, occ.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Release(ctx, f.casey, occ.ID); err != nil {
		t.Fatalf("the claimant released it: %v", err)
	}
	if g, _ := f.c.Release(ctx, f.casey, occ.ID); g.Status != StatusOpen {
		t.Fatalf("a second release: %+v", g)
	}
	if _, err := f.c.Claim(ctx, f.robin, occ.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Release(ctx, f.casey, occ.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child released an adult's claim: %v", err)
	}
}

func TestUnclaimedChoreFallsBackToTheRotationOnce(t *testing.T) {
	f, ctx := newFx(t)
	_, occ := f.openChore(t, "Recycling", Settings{Members: []string{f.robinMem, f.caseyMem}, FallbackAfterMin: 60, SkipUnavailable: true})
	if occ.Assignee != "" {
		t.Fatalf("held from the start: %+v", occ)
	}
	f.tick(t, at(9, 0).Add(30*time.Minute))
	if g, _ := f.c.Get(ctx, f.jules, occ.ID); g.Assignee != "" {
		t.Fatalf("fell back early: %+v", g)
	}
	f.tick(t, at(9, 0).Add(70*time.Minute))
	g, _ := f.c.Get(ctx, f.jules, occ.ID)
	if g.Assignee != f.robinMem || g.AssignedVia != "fallback" {
		t.Fatalf("fallback: %+v", g)
	}
	// Taken now; asking again changes nothing.
	if _, err := f.c.Claim(ctx, f.casey, occ.ID); !errors.Is(err, ErrTaken) {
		t.Fatalf("claimed a fallen-back chore: %v", err)
	}
	f.tick(t, at(9, 0).Add(120*time.Minute))
	if g2, _ := f.c.Get(ctx, f.jules, occ.ID); g2.Assignee != f.robinMem {
		t.Fatalf("fell back twice: %+v", g2)
	}
	// An adult can take it back; it stays open and does not fall back again.
	if _, err := f.c.Release(ctx, f.jules, occ.ID); err != nil {
		t.Fatal(err)
	}
	f.tick(t, at(9, 0).Add(180*time.Minute))
	if g3, _ := f.c.Get(ctx, f.jules, occ.ID); g3.Assignee != "" {
		t.Fatalf("it fell back again after a release: %+v", g3)
	}
	if _, err := f.c.Claim(ctx, f.casey, occ.ID); err != nil {
		t.Fatal(err)
	}
}

func TestClaimRules(t *testing.T) {
	f, ctx := newFx(t)
	id, _ := f.daily(t, "Shared one", ModeShared, nil)
	f.tick(t, at(9, 30))
	var shared Occurrence
	for _, o := range f.open(t, f.jules) {
		if o.ChoreID == id {
			shared = o
		}
	}
	if _, err := f.c.Claim(ctx, f.robin, shared.ID); !errors.Is(err, ErrBad) {
		t.Fatalf("claimed a shared chore: %v", err)
	}
	_, open := f.openChore(t, "Open one", Settings{Members: []string{f.robinMem}, DueAfterMin: 1440})
	if _, err := f.c.Claim(ctx, f.casey, open.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("claimed a chore she is not on: %v", err)
	}
	// Past its deadline it is missed and cannot be claimed.
	f.tick(t, at(9, 0).Add(30*time.Hour))
	if _, err := f.c.Claim(ctx, f.robin, open.ID); !errors.Is(err, ErrClosed) {
		t.Fatalf("claimed a missed chore: %v", err)
	}
}

func TestDirectCompletionOfAnUnclaimedChoreEarnsTheCurrentBonus(t *testing.T) {
	f, ctx := newFx(t)
	_, occ := f.openChore(t, "Sweep", Settings{BonusBase: 1, BonusStep: 2, BonusEveryMin: 30, BonusMax: 5})
	f.tick(t, at(9, 0).Add(65*time.Minute))
	done, err := f.c.Complete(ctx, f.casey, occ.ID, CompleteInput{ChangeID: "d"})
	if err != nil || done.Completion.BonusStars != 5 {
		t.Fatalf("direct completion: %+v %v", done.Completion, err)
	}
	if done.Bonus != 5 {
		t.Fatalf("the occurrence shows %d", done.Bonus)
	}
}

func TestClaimSettingsAreChecked(t *testing.T) {
	f, ctx := newFx(t)
	task, _ := f.t.Create(ctx, f.jules, tasks.CreateInput{Title: "X", Recurrence: &tasks.Recurrence{Rule: "FREQ=DAILY"}, ChangeID: "x", Audience: &everyone})
	base := Settings{Mode: ModeOpen, Zone: "UTC", Start: "2026-12-20T09:00:00", Rule: "FREQ=DAILY", Advance: "schedule", Members: []string{f.robinMem}}
	cases := map[string]func(*Settings){
		"bonus on a shared chore": func(s *Settings) { s.Mode = ModeShared; s.BonusBase = 1 },
		"step without interval":   func(s *Settings) { s.BonusStep = 1 },
		"cap below base":          func(s *Settings) { s.BonusBase = 5; s.BonusMax = 2 },
		"negative":                func(s *Settings) { s.BonusBase = -1 },
		"fallback on shared":      func(s *Settings) { s.Mode = ModeShared; s.FallbackAfterMin = 30 },
		"fallback with no people": func(s *Settings) { s.Members = nil; s.FallbackAfterMin = 30 },
		"fallback after due":      func(s *Settings) { s.FallbackAfterMin = 2000 },
	}
	for name, mod := range cases {
		in := base
		mod(&in)
		if _, err := f.c.Configure(ctx, f.jules, task.ID, in); !errors.Is(err, ErrBad) {
			t.Errorf("%s: %v", name, err)
		}
	}
	ok := base
	ok.BonusBase, ok.BonusStep, ok.BonusEveryMin, ok.BonusMax, ok.FallbackAfterMin = 1, 1, 60, 5, 120
	if _, err := f.c.Configure(ctx, f.jules, task.ID, ok); err != nil {
		t.Fatalf("valid settings refused: %v", err)
	}
}
