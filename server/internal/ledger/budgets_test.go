package ledger

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

type recordsActor = records.Actor

func ctxBg() context.Context { return context.Background() }

func lineByCat(r Report, id string) ReportLine {
	for _, l := range r.Lines {
		if l.CategoryID == id {
			return l
		}
	}
	return ReportLine{}
}

func addTx(t *testing.T, f *fx, acct, date string, amount int64, in TxnInput) Transaction {
	t.Helper()
	in.AccountID, in.Date, in.Amount, in.ChangeID = acct, date, amount, cid()
	tx, err := f.l.AddTransaction(ctxBg(), f.mo, in)
	if err != nil {
		t.Fatal(err)
	}
	return tx
}

func TestAMonthlyBudgetLaysPlansAgainstWhatHappened(t *testing.T) {
	f, ctx := newFx(t)
	f.l.Clock = func() time.Time { return *f.now }
	usd := mustAccount(t, f, f.mo, "Wallet", "USD", 0)
	sav := mustAccount(t, f, f.mo, "Savings", "USD", 0)
	eur := mustAccount(t, f, f.mo, "Euros", "EUR", 0)
	food, _ := f.l.CreateCategory(ctx, f.mo, CategoryInput{Name: "Food", Flow: Expense, ChangeID: cid()})
	snack, _ := f.l.CreateCategory(ctx, f.mo, CategoryInput{Name: "Snacks", Flow: Expense, ParentID: food.ID, ChangeID: cid()})
	fun, _ := f.l.CreateCategory(ctx, f.mo, CategoryInput{Name: "Fun", Flow: Expense, ChangeID: cid()})
	pay, _ := f.l.CreateCategory(ctx, f.mo, CategoryInput{Name: "Allowance", Flow: Income, ChangeID: cid()})
	b, err := f.l.CreateBudget(ctx, f.mo, BudgetInput{Name: "December", Currency: "USD", Period: PeriodMonth, ChangeID: cid(),
		Lines: []Line{{food.ID, 30000}, {fun.ID, 10000}, {pay.ID, 200000}}})
	if err != nil {
		t.Fatal(err)
	}
	addTx(t, f, usd.ID, "2026-12-03", -1999, TxnInput{CategoryID: food.ID})
	addTx(t, f, usd.ID, "2026-12-04", -301, TxnInput{CategoryID: snack.ID}) // a subcategory counts toward its parent's line
	addTx(t, f, usd.ID, "2026-12-05", -1001, TxnInput{Splits: []Split{{food.ID, -600}, {fun.ID, -401}}})
	addTx(t, f, usd.ID, "2026-12-06", -500, TxnInput{}) // no category
	addTx(t, f, usd.ID, "2026-12-07", 200000, TxnInput{CategoryID: pay.ID})
	addTx(t, f, usd.ID, "2026-11-30", -9999, TxnInput{CategoryID: food.ID}) // last month
	addTx(t, f, eur.ID, "2026-12-08", -7777, TxnInput{})                    // another currency never counts
	if _, err := f.l.Transfer(ctx, f.mo, TransferInput{From: usd.ID, To: sav.ID, Date: "2026-12-09", Amount: 4000, ChangeID: cid()}); err != nil {
		t.Fatal(err)
	}
	r, err := f.l.BudgetReport(ctx, f.mo, b.ID, "2026-12-20")
	if err != nil {
		t.Fatal(err)
	}
	if r.Start != "2026-12-01" || r.End != "2026-12-31" || r.Currency != "USD" {
		t.Fatalf("%+v", r)
	}
	if l := lineByCat(r, food.ID); l.Actual != 1999+301+600 || l.Left != 30000-2900 || l.Flow != Expense {
		t.Fatalf("food %+v", l)
	}
	if l := lineByCat(r, fun.ID); l.Actual != 401 || l.Left != 10000-401 {
		t.Fatalf("fun %+v", l)
	}
	if l := lineByCat(r, pay.ID); l.Actual != 200000 || l.Left != 0 || l.Flow != Income {
		t.Fatalf("income %+v", l)
	}
	if r.Unplanned.Expense != 500 || r.Unplanned.Income != 0 {
		t.Fatalf("a transfer, another currency or last month leaked in: %+v", r.Unplanned)
	}
	if r.Planned.Expense != 40000 || r.Actual.Expense != 2900+401 || r.Planned.Income != 200000 || r.Actual.Income != 200000 {
		t.Fatalf("%+v %+v", r.Planned, r.Actual)
	}
	// Every spent unit is somewhere: lines plus unassigned equal the period's non-transfer outflow, exactly.
	if r.Actual.Expense+r.Unplanned.Expense != 1999+301+1001+500 {
		t.Fatalf("money was lost or invented")
	}
	// The day picks the period: November holds only the November spend.
	r, _ = f.l.BudgetReport(ctx, f.mo, b.ID, "2026-11-15")
	if l := lineByCat(r, food.ID); r.Start != "2026-11-01" || l.Actual != 9999 {
		t.Fatalf("%+v", r)
	}
}

func TestRolloverCarriesOnlyWhatWasLeftAndAddsUpExactly(t *testing.T) {
	f, ctx := newFx(t)
	f.l.Clock = func() time.Time { return *f.now }
	usd := mustAccount(t, f, f.mo, "Wallet", "USD", 0)
	food, _ := f.l.CreateCategory(ctx, f.mo, CategoryInput{Name: "Food", Flow: Expense, ChangeID: cid()})
	fun, _ := f.l.CreateCategory(ctx, f.mo, CategoryInput{Name: "Fun", Flow: Expense, ChangeID: cid()})
	b, err := f.l.CreateBudget(ctx, f.mo, BudgetInput{Name: "Roll", Currency: "USD", Period: PeriodMonth, Rollover: true, Since: "2026-10-01", ChangeID: cid(),
		Lines: []Line{{food.ID, 30000}, {fun.ID, 10001}}})
	if err != nil {
		t.Fatal(err)
	}
	// Food: October spends 100.00 (200.00 left), November 50.00 (carry 200 + 300 - 50 = 450.00 into December).
	addTx(t, f, usd.ID, "2026-10-10", -10000, TxnInput{CategoryID: food.ID})
	addTx(t, f, usd.ID, "2026-11-10", -5000, TxnInput{CategoryID: food.ID})
	// Fun: October spends 0.01, November 250.00 (more than the 200.01 available: the overspend does not carry), December starts clean.
	addTx(t, f, usd.ID, "2026-10-11", -1, TxnInput{CategoryID: fun.ID})
	addTx(t, f, usd.ID, "2026-11-11", -25000, TxnInput{CategoryID: fun.ID})
	addTx(t, f, usd.ID, "2026-12-11", -2500, TxnInput{CategoryID: food.ID})
	r, err := f.l.BudgetReport(ctx, f.mo, b.ID, "2026-12-15")
	if err != nil {
		t.Fatal(err)
	}
	if l := lineByCat(r, food.ID); l.Carry != 20000+30000-5000 || l.Available != 30000+45000 || l.Left != 75000-2500 {
		t.Fatalf("food %+v", l)
	}
	if l := lineByCat(r, fun.ID); l.Carry != 0 || l.Available != 10001 {
		t.Fatalf("fun %+v", l)
	}
	// Month by month the carry plus the limit minus the spend is exactly the next month's carry.
	nov, _ := f.l.BudgetReport(ctx, f.mo, b.ID, "2026-11-15")
	if l := lineByCat(nov, food.ID); l.Carry != 20000 || l.Available != 50000 || l.Left != 45000 {
		t.Fatalf("november %+v", l)
	}
	oct, _ := f.l.BudgetReport(ctx, f.mo, b.ID, "2026-10-15")
	if l := lineByCat(oct, fun.ID); l.Carry != 0 || l.Left != 10000 {
		t.Fatalf("october %+v", l)
	}
	if early, _ := f.l.BudgetReport(ctx, f.mo, b.ID, "2026-08-15"); lineByCat(early, food.ID).Carry != 0 {
		t.Fatal("a period before the rollover began carried money")
	}
}

func TestWeeksStartOnMondayAndCustomRangesAreFixed(t *testing.T) {
	f, ctx := newFx(t)
	f.l.Clock = func() time.Time { return *f.now }
	usd := mustAccount(t, f, f.mo, "Wallet", "USD", 0)
	fun, _ := f.l.CreateCategory(ctx, f.mo, CategoryInput{Name: "Fun", Flow: Expense, ChangeID: cid()})
	w, err := f.l.CreateBudget(ctx, f.mo, BudgetInput{Name: "Weekly", Currency: "USD", Period: PeriodWeek, ChangeID: cid(), Lines: []Line{{fun.ID, 2000}}})
	if err != nil {
		t.Fatal(err)
	}
	c, err := f.l.CreateBudget(ctx, f.mo, BudgetInput{Name: "Trip", Currency: "USD", Period: PeriodCustom, Start: "2026-12-10", End: "2026-12-12", Rollover: true, ChangeID: cid(), Lines: []Line{{fun.ID, 5000}}})
	if err != nil || c.Rollover || c.Since != "" {
		t.Fatalf("a custom range rolls over: %+v %v", c, err)
	}
	addTx(t, f, usd.ID, "2026-12-14", -300, TxnInput{CategoryID: fun.ID}) // a Monday
	addTx(t, f, usd.ID, "2026-12-13", -100, TxnInput{CategoryID: fun.ID}) // the Sunday before
	addTx(t, f, usd.ID, "2026-12-20", -50, TxnInput{CategoryID: fun.ID})  // the Sunday of that week
	addTx(t, f, usd.ID, "2026-12-11", -700, TxnInput{CategoryID: fun.ID})
	rw, _ := f.l.BudgetReport(ctx, f.mo, w.ID, "2026-12-17")
	if rw.Start != "2026-12-14" || rw.End != "2026-12-20" || lineByCat(rw, fun.ID).Actual != 350 {
		t.Fatalf("%+v", rw)
	}
	rc, _ := f.l.BudgetReport(ctx, f.mo, c.ID, "2027-03-01")
	if rc.Start != "2026-12-10" || rc.End != "2026-12-12" || lineByCat(rc, fun.ID).Actual != 700 {
		t.Fatalf("%+v", rc)
	}
}

func TestBudgetsRefuseWhatDoesNotAddUp(t *testing.T) {
	f, ctx := newFx(t)
	f.l.Clock = func() time.Time { return *f.now }
	food, _ := f.l.CreateCategory(ctx, f.mo, CategoryInput{Name: "Food", Flow: Expense, ChangeID: cid()})
	snack, _ := f.l.CreateCategory(ctx, f.mo, CategoryInput{Name: "Snacks", Flow: Expense, ParentID: food.ID, ChangeID: cid()})
	ok := BudgetInput{Name: "B", Currency: "USD", Period: PeriodMonth, Lines: []Line{{food.ID, 100}}}
	for name, mod := range map[string]func(*BudgetInput){
		"no name":            func(b *BudgetInput) { b.Name = " " },
		"unknown currency":   func(b *BudgetInput) { b.Currency = "ZZZ" },
		"unknown period":     func(b *BudgetInput) { b.Period = "year" },
		"no lines":           func(b *BudgetInput) { b.Lines = nil },
		"zero limit":         func(b *BudgetInput) { b.Lines = []Line{{food.ID, 0}} },
		"huge limit":         func(b *BudgetInput) { b.Lines = []Line{{food.ID, MaxMinor + 1}} },
		"duplicate line":     func(b *BudgetInput) { b.Lines = []Line{{food.ID, 1}, {food.ID, 2}} },
		"unknown category":   func(b *BudgetInput) { b.Lines = []Line{{"nope", 1}} },
		"child and parent":   func(b *BudgetInput) { b.Lines = []Line{{snack.ID, 1}, {food.ID, 2}} },
		"parent and child":   func(b *BudgetInput) { b.Lines = []Line{{food.ID, 2}, {snack.ID, 1}} },
		"backwards custom":   func(b *BudgetInput) { b.Period, b.Start, b.End = PeriodCustom, "2026-12-10", "2026-12-01" },
		"rollover too early": func(b *BudgetInput) { b.Rollover, b.Since = true, "2000-01-01" },
	} {
		in := ok
		in.Lines = append([]Line(nil), ok.Lines...)
		mod(&in)
		in.ChangeID = cid()
		if _, err := f.l.CreateBudget(ctx, f.mo, in); !errors.Is(err, ErrBad) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	in := ok
	in.ChangeID = cid()
	b, err := f.l.CreateBudget(ctx, f.mo, in)
	if err != nil {
		t.Fatal(err)
	}
	in.Name, in.Archived, in.ChangeID = "Renamed", true, cid()
	up, err := f.l.UpdateBudget(ctx, f.mo, b.ID, in)
	if err != nil || up.Name != "Renamed" || !up.Archived {
		t.Fatalf("%+v %v", up, err)
	}
	if err := f.l.DeleteBudget(ctx, f.mo, b.ID); err != nil {
		t.Fatal(err)
	}
	if l, _ := f.l.Budgets(ctx, f.mo); len(l) != 0 {
		t.Fatalf("%+v", l)
	}
}

func TestGoalsSaveTowardATargetAndThePlanAddsUpExactly(t *testing.T) {
	f, ctx := newFx(t)
	f.l.Clock = func() time.Time { return *f.now } // 20 December 2026
	g, err := f.l.CreateGoal(ctx, f.mo, GoalInput{Name: "Bike", Currency: "USD", Target: 10001, Deadline: "2027-02-28", ChangeID: cid()})
	if err != nil {
		t.Fatal(err)
	}
	// December, January and February: 10001 over 3 months, the odd cent to the earliest.
	if len(g.Plan) != 3 || g.Plan[0] != 3334 || g.Plan[1] != 3334 || g.Plan[2] != 3333 || g.Plan[0]+g.Plan[1]+g.Plan[2] != g.Remaining {
		t.Fatalf("%+v", g)
	}
	g, err = f.l.Contribute(ctx, f.mo, g.ID, "2026-12-20", 2501, "birthday money", cid())
	if err != nil || g.Saved != 2501 || g.Remaining != 7500 || g.Permille != 250 || g.Reached {
		t.Fatalf("%+v %v", g, err)
	}
	sum := int64(0)
	for _, p := range g.Plan {
		sum += p
	}
	if sum != 7500 {
		t.Fatalf("the plan %v does not add up to what is left", g.Plan)
	}
	if _, err := f.l.Contribute(ctx, f.mo, g.ID, "2026-12-21", -2502, "", cid()); !errors.Is(err, ErrBad) {
		t.Fatalf("saved went below zero: %v", err)
	}
	if _, err := f.l.Contribute(ctx, f.mo, g.ID, "2026-12-21", 0, "", cid()); !errors.Is(err, ErrBad) {
		t.Fatalf("a zero contribution: %v", err)
	}
	id := cid()
	for i := 0; i < 3; i++ {
		if _, err = f.l.Contribute(ctx, f.mo, g.ID, "2026-12-22", 7500, "", id); err != nil {
			t.Fatal(err)
		}
	}
	list, _ := f.l.Goals(ctx, f.mo)
	if len(list) != 1 || list[0].Saved != 10001 || !list[0].Reached || list[0].Permille != 1000 || list[0].Remaining != 0 || list[0].Plan != nil {
		t.Fatalf("a retry counted twice, or the goal was not reached: %+v", list)
	}
	cs, _ := f.l.Contributions(ctx, f.mo, g.ID)
	if len(cs) != 2 || cs[0].Date != "2026-12-22" {
		t.Fatalf("%+v", cs)
	}
	up, err := f.l.UpdateGoal(ctx, f.mo, g.ID, GoalInput{Name: "Bike", Target: 20000, ChangeID: cid()})
	if err != nil || up.Currency != "USD" || up.Saved != 10001 || up.Reached {
		t.Fatalf("%+v %v", up, err)
	}
	if err := f.l.DeleteGoal(ctx, f.mo, g.ID); err != nil {
		t.Fatal(err)
	}
	if l, _ := f.l.Goals(ctx, f.mo); len(l) != 0 {
		t.Fatalf("%+v", l)
	}
}

func TestBudgetsAndGoalsArePrivateToo(t *testing.T) {
	f, ctx := newFx(t)
	f.l.Clock = func() time.Time { return *f.now }
	food, _ := f.l.CreateCategory(ctx, f.mo, CategoryInput{Name: "Food", Flow: Expense, ChangeID: cid()})
	b, _ := f.l.CreateBudget(ctx, f.mo, BudgetInput{Name: "B", Currency: "USD", Period: PeriodMonth, Lines: []Line{{food.ID, 100}}, ChangeID: cid()})
	g, _ := f.l.CreateGoal(ctx, f.mo, GoalInput{Name: "G", Currency: "USD", Target: 100, ChangeID: cid()})
	for name, who := range map[string]recordsActor{"jules": f.jules, "robin": f.robin} {
		if l, err := f.l.Budgets(ctx, who); err != nil || len(l) != 0 {
			t.Fatalf("%s: %v %v", name, l, err)
		}
		if l, err := f.l.Goals(ctx, who); err != nil || len(l) != 0 {
			t.Fatalf("%s: %v %v", name, l, err)
		}
		if _, err := f.l.BudgetReport(ctx, who, b.ID, ""); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s read a budget report: %v", name, err)
		}
		if _, err := f.l.Contribute(ctx, who, g.ID, "2026-12-20", 5, "", cid()); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s paid into someone else's goal: %v", name, err)
		}
		if _, err := f.l.Contributions(ctx, who, g.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s: %v", name, err)
		}
		if err := f.l.DeleteGoal(ctx, who, g.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s deleted a goal: %v", name, err)
		}
	}
}
