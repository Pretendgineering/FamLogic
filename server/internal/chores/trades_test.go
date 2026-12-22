package chores

import (
	"errors"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/rewards"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

// An open daily chore anyone may claim, paying stars when done.
func (f *fx) starChore(t *testing.T, title string, stars int) {
	t.Helper()
	f.c.Rewards = &rewards.Service{DB: f.db, Allow: f.c.Allow, Now: f.c.Now}
	task, err := f.t.Create(t.Context(), f.jules, tasks.CreateInput{Title: title, Recurrence: &tasks.Recurrence{Rule: "FREQ=DAILY"}, ChangeID: "c-" + title, Audience: &everyone})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Configure(t.Context(), f.jules, task.ID, Settings{Mode: ModeOpen, Zone: "UTC", Start: "2026-12-20T09:00:00", Rule: "FREQ=DAILY", DueAfterMin: 600, Stars: stars}); err != nil {
		t.Fatal(err)
	}
}

func (f *fx) give(t *testing.T, member string, n int) {
	t.Helper()
	tx, _ := f.db.Begin()
	if err := f.c.Rewards.Earn(t.Context(), tx, f.group, member, "seed:"+member, n, rewards.KindEarn, "seed"); err != nil {
		t.Fatal(err)
	}
	tx.Commit()
}

func (f *fx) held(t *testing.T, a Actor, id string) Occurrence {
	t.Helper()
	o, err := f.c.Get(t.Context(), a, id)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestAdultsTradeAtOnceAndOnlyTheNewHolderCompletes(t *testing.T) {
	f, ctx := newFx(t)
	f.starChore(t, "Bins", 0)
	f.tick(t, at(9, 30))
	occ := f.open(t, f.robin)[0]
	if _, err := f.c.Claim(ctx, f.robin, occ.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Offer(ctx, f.jules, occ.ID, f.robinMem, 0, "", "x"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("offered someone else's chore: %v", err)
	}
	tr, err := f.c.Offer(ctx, f.robin, occ.ID, f.julesMem, 0, "", "o1")
	if err != nil || tr.Status != TradeOffered || tr.Responsible != f.robinMem {
		t.Fatalf("offer %+v %v", tr, err)
	}
	if again, _ := f.c.Offer(ctx, f.robin, occ.ID, f.julesMem, 0, "", "o1"); again.ID != tr.ID {
		t.Fatal("a retry made a second offer")
	}
	if _, err := f.c.Offer(ctx, f.robin, occ.ID, f.julesMem, 0, "", "o2"); !errors.Is(err, ErrTaken) {
		t.Fatalf("two live offers: %v", err)
	}
	if _, err := f.c.AcceptTrade(ctx, f.robin, tr.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the offerer accepted their own offer: %v", err)
	}
	got, err := f.c.AcceptTrade(ctx, f.jules, tr.ID)
	if err != nil || got.Status != TradeEffective {
		t.Fatalf("accept %+v %v", got, err)
	}
	if f.held(t, f.jules, occ.ID).Assignee != f.julesMem {
		t.Fatal("the chore did not move")
	}
	if _, err := f.c.Complete(ctx, f.robin, occ.ID, CompleteInput{ChangeID: "r"}); err == nil {
		t.Fatal("the old holder completed a chore that is no longer theirs")
	}
	if _, err := f.c.Complete(ctx, f.jules, occ.ID, CompleteInput{ChangeID: "j"}); err != nil {
		t.Fatal(err)
	}
}

// QA-TRADE second bullet and 06AA: the original assignment stands until a guardian approves.
func TestManagedChildTradeWaitsForAGuardian(t *testing.T) {
	f, ctx := newFx(t)
	f.starChore(t, "Bins", 0)
	f.tick(t, at(9, 30))
	occ := f.open(t, f.casey)[0]
	f.c.Claim(ctx, f.casey, occ.ID)
	tr, _ := f.c.Offer(ctx, f.casey, occ.ID, f.robinMem, 0, "", "o1")
	acc, err := f.c.AcceptTrade(ctx, f.robin, tr.ID)
	if err != nil || acc.Status != TradeAccepted || !acc.NeedsGuardian || acc.Responsible != f.caseyMem {
		t.Fatalf("accept %+v %v", acc, err)
	}
	if f.held(t, f.jules, occ.ID).Assignee != f.caseyMem {
		t.Fatal("the chore moved before a guardian agreed")
	}
	if _, err := f.c.ApproveTrade(ctx, f.casey, tr.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child approved: %v", err)
	}
	// A guardian says no: the original assignment stands.
	rej, err := f.c.RejectTrade(ctx, f.jules, tr.ID, "bins are Casey's job this week")
	if err != nil || rej.Status != TradeRejected || f.held(t, f.jules, occ.ID).Assignee != f.caseyMem {
		t.Fatalf("reject %+v %v", rej, err)
	}
	if _, err := f.c.ApproveTrade(ctx, f.jules, tr.ID); !errors.Is(err, ErrClosed) {
		t.Fatalf("approved a rejected trade: %v", err)
	}
	// A new offer, approved this time, takes effect once.
	tr2, _ := f.c.Offer(ctx, f.casey, occ.ID, f.robinMem, 0, "", "o2")
	f.c.AcceptTrade(ctx, f.robin, tr2.ID)
	for i := 0; i < 2; i++ {
		ok, err := f.c.ApproveTrade(ctx, f.jules, tr2.ID)
		if err != nil || ok.Status != TradeEffective {
			t.Fatalf("approve %d: %+v %v", i, ok, err)
		}
	}
	if f.held(t, f.jules, occ.ID).Assignee != f.robinMem {
		t.Fatal("the approved trade did not move the chore")
	}
	// An adult can give it back while it is open.
	back, err := f.c.ReverseTrade(ctx, f.jules, tr2.ID, "Casey wanted it after all")
	if err != nil || back.Status != TradeReversed || f.held(t, f.jules, occ.ID).Assignee != f.caseyMem {
		t.Fatalf("reverse %+v %v", back, err)
	}
	// Nothing moves on the next day's occurrence: it follows the chore's own rule.
	f.tick(t, at(9, 30).AddDate(0, 0, 1))
	for _, o := range f.open(t, f.robin) {
		if o.ID != occ.ID && o.Assignee != "" {
			t.Fatalf("the trade leaked into the next run: %+v", o)
		}
	}
}

// QA-TRADE first bullet: a withdrawn offer cannot be accepted from an old screen.
func TestWithdrawnExpiredAndStaleTradesCannotBeAccepted(t *testing.T) {
	f, ctx := newFx(t)
	f.starChore(t, "Bins", 0)
	f.tick(t, at(9, 30))
	occ := f.open(t, f.robin)[0]
	f.c.Claim(ctx, f.robin, occ.ID)
	tr, _ := f.c.Offer(ctx, f.robin, occ.ID, f.julesMem, 0, "", "o1")
	if _, err := f.c.WithdrawTrade(ctx, f.robin, tr.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.AcceptTrade(ctx, f.jules, tr.ID); !errors.Is(err, ErrClosed) {
		t.Fatalf("accepted a withdrawn offer: %v", err)
	}
	if f.held(t, f.jules, occ.ID).Assignee != f.robinMem {
		t.Fatal("a withdrawn offer moved the chore")
	}
	// An offer nobody answers runs out.
	tr2, _ := f.c.Offer(ctx, f.robin, occ.ID, f.julesMem, 0, "", "o2")
	*f.now = f.now.Add(11 * 60 * time.Minute)
	if _, err := f.c.AcceptTrade(ctx, f.jules, tr2.ID); !errors.Is(err, ErrClosed) {
		t.Fatalf("accepted an expired offer: %v", err)
	}
	list, _ := f.c.Trades(ctx, f.robin)
	if len(list) != 2 || list[0].Status != TradeExpired {
		t.Fatalf("trades %+v", list)
	}
}

func TestApprovalAfterTheChoreIsDoneVoidsTheTrade(t *testing.T) {
	f, ctx := newFx(t)
	f.starChore(t, "Bins", 0)
	f.tick(t, at(9, 30))
	occ := f.open(t, f.casey)[0]
	f.c.Claim(ctx, f.casey, occ.ID)
	tr, _ := f.c.Offer(ctx, f.casey, occ.ID, f.robinMem, 0, "", "o1")
	f.c.AcceptTrade(ctx, f.robin, tr.ID)
	if _, err := f.c.Complete(ctx, f.casey, occ.ID, CompleteInput{ChangeID: "c"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.ApproveTrade(ctx, f.jules, tr.ID); !errors.Is(err, ErrClosed) {
		t.Fatalf("approved a trade for a finished chore: %v", err)
	}
	if got := f.held(t, f.jules, occ.ID); got.Completion == nil || got.Completion.Performers[0] != f.caseyMem {
		t.Fatalf("the completion changed hands: %+v", got.Completion)
	}
}

func TestTradedStarsMoveOnlyOnVerifiedCompletionAndUndoReturnsThem(t *testing.T) {
	f, ctx := newFx(t)
	f.starChore(t, "Bins", 2)
	f.give(t, f.robinMem, 5)
	f.tick(t, at(9, 30))
	occ := f.open(t, f.robin)[0]
	f.c.Claim(ctx, f.robin, occ.ID)
	tr, _ := f.c.Offer(ctx, f.robin, occ.ID, f.julesMem, 3, "", "o1")
	if _, err := f.c.AcceptTrade(ctx, f.jules, tr.ID); err != nil {
		t.Fatal(err)
	}
	if f.stars(t, f.robin, "") != 5 || f.stars(t, f.jules, "") != 0 {
		t.Fatal("stars moved before the work was done")
	}
	if _, err := f.c.Complete(ctx, f.jules, occ.ID, CompleteInput{ChangeID: "j"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Complete(ctx, f.jules, occ.ID, CompleteInput{ChangeID: "j2"}); err != nil {
		t.Fatal(err)
	}
	if r, j := f.stars(t, f.robin, ""), f.stars(t, f.jules, ""); r != 2 || j != 5 {
		t.Fatalf("robin %d jules %d, want 2 and 5 (3 traded plus 2 earned)", r, j)
	}
	if _, err := f.c.Undo(ctx, f.jules, occ.ID); err != nil {
		t.Fatal(err)
	}
	if r, j := f.stars(t, f.robin, ""), f.stars(t, f.jules, ""); r != 5 || j != 0 {
		t.Fatalf("after undo robin %d jules %d, want 5 and 0", r, j)
	}
	// Offering more than the offerer has is refused at acceptance.
	f.tick(t, at(9, 30).AddDate(0, 0, 1))
	var next Occurrence
	for _, o := range f.open(t, f.robin) {
		if o.ID != occ.ID {
			next = o
		}
	}
	f.c.Claim(ctx, f.robin, next.ID)
	big, _ := f.c.Offer(ctx, f.robin, next.ID, f.julesMem, 50, "", "o9")
	if _, err := f.c.AcceptTrade(ctx, f.jules, big.ID); !errors.Is(err, ErrBad) {
		t.Fatalf("accepted a trade the offerer cannot pay for: %v", err)
	}
}
