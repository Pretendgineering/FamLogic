package rewards

import (
	"errors"
	"fmt"
	"sync"
	"testing"
)

func TestEarnPaysAnEventOnce(t *testing.T) {
	f, _ := newFx(t)
	f.earn(t, f.caseyMem, "completion:c1:casey:earn", 3)
	f.earn(t, f.caseyMem, "completion:c1:casey:earn", 3) // a retry or a second device
	f.earn(t, f.caseyMem, "completion:c2:casey:earn", 2)
	if b := f.balance(t, f.casey, ""); b != 5 {
		t.Fatalf("balance %d, want 5", b)
	}
	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM star_ledger WHERE member_id = ?`, f.caseyMem).Scan(&n)
	if n != 2 {
		t.Fatalf("%d ledger entries, want 2", n)
	}
}

func TestLedgerIsAppendOnly(t *testing.T) {
	f, _ := newFx(t)
	f.earn(t, f.caseyMem, "k", 3)
	if _, err := f.db.Exec(`UPDATE star_ledger SET amount = 99`); err == nil {
		t.Fatal("the ledger was edited")
	}
	if _, err := f.db.Exec(`DELETE FROM star_ledger`); err == nil {
		t.Fatal("the ledger was erased")
	}
}

func TestChildRedemptionWaitsForApproval(t *testing.T) {
	f, ctx := newFx(t)
	f.earn(t, f.caseyMem, "k1", 5)
	it, err := f.s.AddItem(ctx, f.jules, "Movie night pick", 5, "")
	if err != nil {
		t.Fatal(err)
	}
	r, err := f.s.Redeem(ctx, f.casey, it.ID, "ask1")
	if err != nil || r.Status != StatusPending {
		t.Fatalf("request: %+v %v", r, err)
	}
	if b := f.balance(t, f.casey, ""); b != 5 {
		t.Fatalf("stars left before approval: %d", b)
	}
	// Asking again with the same change id is the same request.
	if again, _ := f.s.Redeem(ctx, f.casey, it.ID, "ask1"); again.ID != r.ID {
		t.Fatalf("a second request was made")
	}
	if _, err := f.s.Approve(ctx, f.casey, r.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child approved: %v", err)
	}
	ok, err := f.s.Approve(ctx, f.robin, r.ID)
	if err != nil || ok.Status != StatusApproved || ok.DecidedBy != f.robinMem {
		t.Fatalf("approve: %+v %v", ok, err)
	}
	// QA-REWARDS second bullet: replaying the approval spends once.
	for i := 0; i < 3; i++ {
		if _, err := f.s.Approve(ctx, f.robin, r.ID); err != nil {
			t.Fatalf("replay %d: %v", i, err)
		}
	}
	if b := f.balance(t, f.casey, ""); b != 0 {
		t.Fatalf("balance %d after approval, want 0", b)
	}
	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM star_ledger WHERE kind = 'redeem'`).Scan(&n)
	if n != 1 {
		t.Fatalf("%d debits, want 1", n)
	}
}

func TestAdultsAndNoApprovalItemsSpendAtOnce(t *testing.T) {
	f, ctx := newFx(t)
	f.earn(t, f.robinMem, "r", 10)
	f.earn(t, f.caseyMem, "c", 10)
	costly, _ := f.s.AddItem(ctx, f.jules, "Pizza", 6, "")
	free, _ := f.s.AddItem(ctx, f.jules, "Sticker", 2, "none")
	if r, err := f.s.Redeem(ctx, f.robin, costly.ID, "a"); err != nil || r.Status != StatusApproved {
		t.Fatalf("adult: %+v %v", r, err)
	}
	if r, err := f.s.Redeem(ctx, f.casey, free.ID, "b"); err != nil || r.Status != StatusApproved || r.DecidedBy != "system" {
		t.Fatalf("no-approval item: %+v %v", r, err)
	}
	if f.balance(t, f.robin, "") != 4 || f.balance(t, f.casey, "") != 8 {
		t.Fatal("balances wrong after spending")
	}
	// An adult cannot spend what they do not have.
	if _, err := f.s.Redeem(ctx, f.robin, costly.ID, "c"); !errors.Is(err, ErrInsufficient) {
		t.Fatalf("overspent: %v", err)
	}
}

func TestApprovalStaysPendingWhenTheBalanceFellShort(t *testing.T) {
	f, ctx := newFx(t)
	f.earn(t, f.caseyMem, "k", 5)
	a, _ := f.s.AddItem(ctx, f.jules, "A", 5, "")
	r, _ := f.s.Redeem(ctx, f.casey, a.ID, "1")
	// She spends on something else first.
	free, _ := f.s.AddItem(ctx, f.jules, "B", 3, "none")
	if _, err := f.s.Redeem(ctx, f.casey, free.ID, "2"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Approve(ctx, f.robin, r.ID); !errors.Is(err, ErrInsufficient) {
		t.Fatalf("approved without the stars: %v", err)
	}
	if got, _ := f.s.request(t.Context(), r.ID); got.Status != StatusPending {
		t.Fatalf("status %s, want pending", got.Status)
	}
}

// QA-REWARDS first bullet: two devices going for the last affordable reward
// leave one winner, and a correction restores the exact balance with its reason.
func TestLastAffordableRewardHasOneWinnerAndACorrectionRestoresTheBalance(t *testing.T) {
	f, ctx := newFx(t)
	f.earn(t, f.caseyMem, "k", 5)
	it, _ := f.s.AddItem(ctx, f.jules, "Skate park", 5, "")
	var reqs []string
	for i := 0; i < 2; i++ {
		r, err := f.s.Redeem(ctx, f.casey, it.ID, fmt.Sprint("dev", i))
		if err != nil {
			t.Fatal(err)
		}
		reqs = append(reqs, r.ID)
	}
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range reqs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			who := f.robin
			if i == 1 {
				who = f.jules
			}
			_, errs[i] = f.s.Approve(ctx, who, reqs[i])
		}()
	}
	wg.Wait()
	won := 0
	for _, e := range errs {
		switch {
		case e == nil:
			won++
		case !errors.Is(e, ErrInsufficient):
			t.Fatalf("unexpected %v", e)
		}
	}
	if won != 1 || f.balance(t, f.casey, "") != 0 {
		t.Fatalf("%d winners, balance %d", won, f.balance(t, f.casey, ""))
	}
	// An adult corrects it: the exact balance returns, with the reason visible.
	var debit string
	f.db.QueryRow(`SELECT id FROM star_ledger WHERE kind = 'redeem'`).Scan(&debit)
	rev, err := f.s.Reverse(ctx, f.robin, debit, "the event was cancelled")
	if err != nil || rev.Amount != 5 || rev.ReversesID != debit || rev.Reason != "the event was cancelled" {
		t.Fatalf("reverse: %+v %v", rev, err)
	}
	if b := f.balance(t, f.casey, ""); b != 5 {
		t.Fatalf("balance after correction %d, want 5", b)
	}
	again, err := f.s.Reverse(ctx, f.robin, debit, "twice")
	if err != nil || again.ID != rev.ID {
		t.Fatalf("a second reversal made a new entry: %+v %v", again, err)
	}
	if _, err := f.s.Reverse(ctx, f.robin, rev.ID, "undo the undo"); !errors.Is(err, ErrBad) {
		t.Fatalf("reversed a reversal: %v", err)
	}
	led, _ := f.s.Ledger(ctx, f.casey, "", 50)
	linked := false
	for _, e := range led {
		if e.ID == debit && e.ReversedBy == rev.ID {
			linked = true
		}
	}
	if !linked {
		t.Fatalf("the original does not show its reversal: %+v", led)
	}
}

func TestAdjustRules(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.s.Adjust(ctx, f.casey, f.caseyMem, 5, "free", "a1"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child adjusted: %v", err)
	}
	if _, err := f.s.Adjust(ctx, f.robin, f.caseyMem, 5, "", "a1"); !errors.Is(err, ErrBad) {
		t.Fatalf("no reason: %v", err)
	}
	e, err := f.s.Adjust(ctx, f.robin, f.caseyMem, 5, "helped a neighbour", "a1")
	if err != nil || e.Kind != KindAdjust || e.Actor != f.robinMem {
		t.Fatalf("adjust: %+v %v", e, err)
	}
	if again, _ := f.s.Adjust(ctx, f.robin, f.caseyMem, 5, "helped a neighbour", "a1"); again.ID != e.ID {
		t.Fatalf("a retry adjusted twice")
	}
	if b := f.balance(t, f.casey, ""); b != 5 {
		t.Fatalf("balance %d", b)
	}
	if _, err := f.s.Adjust(ctx, f.robin, f.caseyMem, -6, "oops", "a2"); !errors.Is(err, ErrInsufficient) {
		t.Fatalf("took the balance below zero: %v", err)
	}
	if _, err := f.s.Adjust(ctx, f.robin, f.caseyMem, -5, "spent", "a3"); err != nil {
		t.Fatal(err)
	}
}

func TestReversalOfAnEarningIsNeverRefusedForALowBalance(t *testing.T) {
	f, ctx := newFx(t)
	f.earn(t, f.caseyMem, "completion:c9:casey:earn", 4)
	free, _ := f.s.AddItem(ctx, f.jules, "Treat", 4, "none")
	if _, err := f.s.Redeem(ctx, f.casey, free.ID, "t"); err != nil {
		t.Fatal(err)
	}
	tx, _ := f.db.Begin()
	if err := f.s.ReverseEvent(ctx, tx, f.group, "completion:c9:", f.robinMem, "the chore was undone"); err != nil {
		t.Fatal(err)
	}
	tx.Commit()
	if b := f.balance(t, f.casey, ""); b != -4 {
		t.Fatalf("balance %d, want -4 (the correction stands)", b)
	}
	// Running it again reverses nothing more.
	tx, _ = f.db.Begin()
	f.s.ReverseEvent(ctx, tx, f.group, "completion:c9:", f.robinMem, "again")
	tx.Commit()
	if b := f.balance(t, f.casey, ""); b != -4 {
		t.Fatalf("a second reversal moved the balance to %d", b)
	}
}

func TestVisibilityAndCatalogRights(t *testing.T) {
	f, ctx := newFx(t)
	f.earn(t, f.robinMem, "r", 7)
	if _, _, err := f.s.Balance(ctx, f.casey, f.robinMem); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child saw an adult's balance: %v", err)
	}
	if _, b, err := f.s.Balance(ctx, f.jules, f.robinMem); err != nil || b != 7 {
		t.Fatalf("an adult could not see it: %d %v", b, err)
	}
	if _, err := f.s.Ledger(ctx, f.casey, f.robinMem, 10); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child read a ledger: %v", err)
	}
	if _, err := f.s.AddItem(ctx, f.casey, "Everything", 1, ""); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child added a reward: %v", err)
	}
	if _, err := f.s.AddItem(ctx, f.jules, "", 5, ""); !errors.Is(err, ErrBad) {
		t.Fatalf("a nameless reward: %v", err)
	}
	it, _ := f.s.AddItem(ctx, f.jules, "Pancakes", 3, "")
	if list, _ := f.s.Catalog(ctx, f.casey, false); len(list) != 1 {
		t.Fatalf("catalog %v", list)
	}
	if err := f.s.RetireItem(ctx, f.jules, it.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := f.s.Catalog(ctx, f.casey, false); len(list) != 0 {
		t.Fatalf("a retired reward is still on offer: %v", list)
	}
	if _, err := f.s.Redeem(ctx, f.casey, it.ID, "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("asked for a retired reward: %v", err)
	}
}

func TestDeclineAndCancel(t *testing.T) {
	f, ctx := newFx(t)
	f.earn(t, f.caseyMem, "k", 5)
	it, _ := f.s.AddItem(ctx, f.jules, "Zoo", 5, "")
	r1, _ := f.s.Redeem(ctx, f.casey, it.ID, "1")
	r2, _ := f.s.Redeem(ctx, f.casey, it.ID, "2")
	if _, err := f.s.Decline(ctx, f.robin, r1.ID, ""); !errors.Is(err, ErrBad) {
		t.Fatalf("declined without a reason: %v", err)
	}
	d, err := f.s.Decline(ctx, f.robin, r1.ID, "not this week")
	if err != nil || d.Status != StatusDeclined || d.Note != "not this week" {
		t.Fatalf("decline: %+v %v", d, err)
	}
	if _, err := f.s.Approve(ctx, f.robin, r1.ID); !errors.Is(err, ErrDecided) {
		t.Fatalf("approved a declined request: %v", err)
	}
	if _, err := f.s.Cancel(ctx, f.robin, r2.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("someone else cancelled it: %v", err)
	}
	c, err := f.s.Cancel(ctx, f.casey, r2.ID)
	if err != nil || c.Status != StatusCancelled {
		t.Fatalf("cancel: %+v %v", c, err)
	}
	if b := f.balance(t, f.casey, ""); b != 5 {
		t.Fatalf("stars moved without an approval: %d", b)
	}
	mine, _ := f.s.Requests(ctx, f.casey, "")
	all, _ := f.s.Requests(ctx, f.robin, StatusPending)
	if len(mine) != 2 || len(all) != 0 {
		t.Fatalf("mine %d pending %d", len(mine), len(all))
	}
}
