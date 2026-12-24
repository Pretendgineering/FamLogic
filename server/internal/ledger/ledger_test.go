package ledger

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

var chg int

func cid() string { chg++; return fmt.Sprintf("c%d", chg) }

func mustAccount(t *testing.T, f *fx, who records.Actor, name, cur string, opening int64) Account {
	t.Helper()
	ac, err := f.l.CreateAccount(context.Background(), who, AccountInput{Name: name, Kind: "checking", Currency: cur, Opening: opening, ChangeID: cid()})
	if err != nil {
		t.Fatal(err)
	}
	return ac
}

func TestBalancesAddUpPerCurrencyAndNeverAcrossThem(t *testing.T) {
	f, ctx := newFx(t)
	usd := mustAccount(t, f, f.mo, "Wallet", "USD", 5000)
	eur := mustAccount(t, f, f.mo, "Trip cash", "EUR", 2000)
	jpy := mustAccount(t, f, f.mo, "Yen", "JPY", 10000)
	for _, in := range []TxnInput{
		{AccountID: usd.ID, Date: "2026-12-01", Amount: -1299, Payee: "Cafe", Status: Cleared},
		{AccountID: usd.ID, Date: "2026-12-02", Amount: 2500, Payee: "Allowance", Status: Cleared},
		{AccountID: usd.ID, Date: "2026-12-03", Amount: -401, Status: Pending},
		{AccountID: eur.ID, Date: "2026-12-04", Amount: -550},
		{AccountID: jpy.ID, Date: "2026-12-05", Amount: -3000},
	} {
		in.ChangeID = cid()
		if _, err := f.l.AddTransaction(ctx, f.mo, in); err != nil {
			t.Fatal(err)
		}
	}
	accts, totals, err := f.l.Accounts(ctx, f.mo)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Account{}
	for _, a := range accts {
		got[a.Name] = a
	}
	if w := got["Wallet"]; w.Balance != 5000-1299+2500-401 || w.Cleared != 5000-1299+2500 || w.Count != 3 {
		t.Fatalf("wallet %+v", w)
	}
	if got["Trip cash"].Balance != 1450 || got["Yen"].Balance != 7000 {
		t.Fatalf("%+v", got)
	}
	if len(totals) != 3 {
		t.Fatalf("a total for each currency, none across them: %+v", totals)
	}
	for _, tt := range totals {
		if tt.Currency == "USD" && tt.Balance != 5800 {
			t.Fatalf("%+v", tt)
		}
	}
}

func TestSplitsMustAddUpExactly(t *testing.T) {
	f, ctx := newFx(t)
	ac := mustAccount(t, f, f.mo, "Wallet", "USD", 0)
	food, _ := f.l.CreateCategory(ctx, f.mo, CategoryInput{Name: "Food", Flow: Expense, ChangeID: cid()})
	fun, _ := f.l.CreateCategory(ctx, f.mo, CategoryInput{Name: "Fun", Flow: Expense, ChangeID: cid()})
	gas, _ := f.l.CreateCategory(ctx, f.mo, CategoryInput{Name: "Gas", Flow: Expense, ChangeID: cid()})
	base := TxnInput{AccountID: ac.ID, Date: "2026-12-10", Amount: -1000, Payee: "Store"}
	bad := func(name string, in TxnInput) {
		in.ChangeID = cid()
		if _, err := f.l.AddTransaction(ctx, f.mo, in); !errors.Is(err, ErrBad) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	in := base
	in.Splits = []Split{{food.ID, -600}, {fun.ID, -399}}
	bad("one cent short", in)
	in.Splits = []Split{{food.ID, -600}, {fun.ID, -401}}
	bad("one cent over", in)
	in.Splits = []Split{{food.ID, -1100}, {fun.ID, 100}}
	bad("a part the wrong way", in)
	in.Splits = []Split{{food.ID, -1000}}
	bad("one part is not a split", in)
	in.Splits = []Split{{food.ID, -500}, {"nope", -500}}
	bad("an unknown category", in)
	in.Splits = []Split{{food.ID, -500}, {fun.ID, -500}}
	in.CategoryID = food.ID
	bad("a category and splits", in)
	in = base
	in.Splits = []Split{{food.ID, -600}, {fun.ID, -400}}
	in.ChangeID = cid()
	if _, err := f.l.AddTransaction(ctx, f.mo, in); err != nil {
		t.Fatal(err)
	}
	// An even split of 1000 across three leaves no cent behind: 334 + 333 + 333.
	in = base
	in.SplitEvenly = []string{food.ID, fun.ID, gas.ID}
	in.ChangeID = cid()
	tx, err := f.l.AddTransaction(ctx, f.mo, in)
	if err != nil {
		t.Fatal(err)
	}
	var s int64
	for _, sp := range tx.Splits {
		s += sp.Amount
	}
	if len(tx.Splits) != 3 || s != -1000 || tx.Splits[0].Amount != -334 || tx.Splits[2].Amount != -333 {
		t.Fatalf("%+v", tx.Splits)
	}
}

func TestATransferMovesBetweenAccountsOfOneCurrencyAndDeletesAsOne(t *testing.T) {
	f, ctx := newFx(t)
	a := mustAccount(t, f, f.mo, "Checking", "USD", 10000)
	b := mustAccount(t, f, f.mo, "Savings", "USD", 0)
	e := mustAccount(t, f, f.mo, "Euro", "EUR", 0)
	if _, err := f.l.Transfer(ctx, f.mo, TransferInput{From: a.ID, To: e.ID, Date: "2026-12-11", Amount: 100, ChangeID: cid()}); !errors.Is(err, ErrBad) {
		t.Fatalf("a transfer between currencies: %v", err)
	}
	if _, err := f.l.Transfer(ctx, f.mo, TransferInput{From: a.ID, To: a.ID, Date: "2026-12-11", Amount: 100, ChangeID: cid()}); !errors.Is(err, ErrBad) {
		t.Fatalf("a transfer to itself: %v", err)
	}
	id := cid()
	legs, err := f.l.Transfer(ctx, f.mo, TransferInput{From: a.ID, To: b.ID, Date: "2026-12-11", Amount: 2500, ChangeID: id})
	if err != nil || len(legs) != 2 || legs[0].Amount != -2500 || legs[1].Amount != 2500 || legs[0].TransferID != legs[1].TransferID {
		t.Fatalf("%+v %v", legs, err)
	}
	// A retry with the same change id is the same pair, not a second transfer.
	if _, err := f.l.Transfer(ctx, f.mo, TransferInput{From: a.ID, To: b.ID, Date: "2026-12-11", Amount: 2500, ChangeID: id}); err != nil {
		t.Fatal(err)
	}
	accts, _, _ := f.l.Accounts(ctx, f.mo)
	bal := map[string]int64{}
	for _, x := range accts {
		bal[x.Name] = x.Balance
	}
	if bal["Checking"] != 7500 || bal["Savings"] != 2500 {
		t.Fatalf("%v", bal)
	}
	if _, err := f.l.UpdateTransaction(ctx, f.mo, legs[0].ID, TxnInput{Date: "2026-12-11", Amount: -1, ChangeID: cid()}); !errors.Is(err, ErrBad) {
		t.Fatalf("a transfer leg was edited: %v", err)
	}
	if err := f.l.DeleteTransaction(ctx, f.mo, legs[1].ID); err != nil {
		t.Fatal(err)
	}
	accts, _, _ = f.l.Accounts(ctx, f.mo)
	for _, x := range accts {
		if (x.Name == "Checking" && x.Balance != 10000) || (x.Name == "Savings" && x.Balance != 0) {
			t.Fatalf("deleting one side left the other: %+v", x)
		}
	}
}

func TestEditingAndArchiving(t *testing.T) {
	f, ctx := newFx(t)
	ac := mustAccount(t, f, f.mo, "Wallet", "USD", 0)
	cat, _ := f.l.CreateCategory(ctx, f.mo, CategoryInput{Name: "Food", Flow: Expense, ChangeID: cid()})
	sub, err := f.l.CreateCategory(ctx, f.mo, CategoryInput{Name: "Snacks", Flow: Expense, ParentID: cat.ID, ChangeID: cid()})
	if err != nil || sub.ParentID != cat.ID {
		t.Fatalf("%+v %v", sub, err)
	}
	if _, err := f.l.CreateCategory(ctx, f.mo, CategoryInput{Name: "Deeper", Flow: Expense, ParentID: sub.ID, ChangeID: cid()}); !errors.Is(err, ErrBad) {
		t.Fatalf("a third level: %v", err)
	}
	if _, err := f.l.CreateCategory(ctx, f.mo, CategoryInput{Name: "Wages", Flow: Income, ParentID: cat.ID, ChangeID: cid()}); !errors.Is(err, ErrBad) {
		t.Fatalf("a child of another flow: %v", err)
	}
	tx, err := f.l.AddTransaction(ctx, f.mo, TxnInput{AccountID: ac.ID, Date: "2026-12-12", Amount: -250, Payee: "Kiosk", CategoryID: sub.ID, ChangeID: cid()})
	if err != nil {
		t.Fatal(err)
	}
	if tx.Status != Cleared {
		t.Fatalf("%+v", tx)
	}
	up, err := f.l.UpdateTransaction(ctx, f.mo, tx.ID, TxnInput{Date: "2026-12-13", Amount: -275, Payee: "Kiosk", CategoryID: cat.ID, Status: Pending, ChangeID: cid()})
	if err != nil || up.Amount != -275 || up.Date != "2026-12-13" || up.CategoryID != cat.ID || up.Status != Pending || up.AccountID != ac.ID {
		t.Fatalf("%+v %v", up, err)
	}
	if _, err := f.l.UpdateAccount(ctx, f.mo, ac.ID, "Wallet (old)", true, cid()); err != nil {
		t.Fatal(err)
	}
	if _, err := f.l.AddTransaction(ctx, f.mo, TxnInput{AccountID: ac.ID, Date: "2026-12-14", Amount: -1, ChangeID: cid()}); !errors.Is(err, ErrBad) {
		t.Fatalf("an archived account took a transaction: %v", err)
	}
	// Archived accounts keep their history and drop out of the totals.
	l, err := f.l.Transactions(ctx, f.mo, ac.ID, "", "", 0)
	if err != nil || len(l) != 1 {
		t.Fatalf("%v %v", l, err)
	}
	if _, totals, _ := f.l.Accounts(ctx, f.mo); len(totals) != 0 {
		t.Fatalf("%+v", totals)
	}
	for name, in := range map[string]TxnInput{
		"zero amount":   {Date: "2026-12-01", Amount: 0},
		"bad date":      {Date: "12/01/2026", Amount: 5},
		"huge amount":   {Date: "2026-12-01", Amount: MaxMinor + 1},
		"unknown state": {Date: "2026-12-01", Amount: 5, Status: "posted"},
	} {
		open := mustAccount(t, f, f.mo, "Open "+name, "USD", 0)
		in.AccountID, in.ChangeID = open.ID, cid()
		if _, err := f.l.AddTransaction(ctx, f.mo, in); !errors.Is(err, ErrBad) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := f.l.CreateAccount(ctx, f.mo, AccountInput{Name: "X", Kind: "checking", Currency: "XXX", ChangeID: cid()}); !errors.Is(err, ErrBad) {
		t.Fatalf("an unsupported currency: %v", err)
	}
	if _, err := f.l.CreateAccount(ctx, f.mo, AccountInput{Name: strings.Repeat("n", 81), Kind: "checking", Currency: "USD", ChangeID: cid()}); !errors.Is(err, ErrBad) {
		t.Fatalf("a long name: %v", err)
	}
}

// The ledger is private. Jules is a Group Admin, so holds every grant, yet gets nothing, not even a sign that Mo
// keeps a ledger; Robin, an adult, has a ledger of their own that Mo cannot see either.
func TestAGroupAdminWhoIsNotTheOwnerGetsNothingFromAPersonalLedger(t *testing.T) {
	f, ctx := newFx(t)
	ac := mustAccount(t, f, f.mo, "Mo's savings", "USD", 12345)
	tx, err := f.l.AddTransaction(ctx, f.mo, TxnInput{AccountID: ac.ID, Date: "2026-12-12", Amount: -999, Payee: "A surprise", ChangeID: cid()})
	if err != nil {
		t.Fatal(err)
	}
	for name, who := range map[string]records.Actor{"jules": f.jules, "robin": f.robin, "casey": f.casey} {
		accts, totals, err := f.l.Accounts(ctx, who)
		if err != nil || len(accts) != 0 || len(totals) != 0 {
			t.Fatalf("%s sees accounts: %+v %+v %v", name, accts, totals, err)
		}
		if l, err := f.l.Transactions(ctx, who, "", "", "", 0); err != nil || len(l) != 0 {
			t.Fatalf("%s lists transactions: %v %v", name, l, err)
		}
		if _, err := f.l.Transactions(ctx, who, ac.ID, "", "", 0); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s reads one account's transactions: %v", name, err)
		}
		if cats, err := f.l.Categories(ctx, who); err != nil || len(cats) != 0 {
			t.Fatalf("%s sees categories: %v %v", name, cats, err)
		}
		if _, err := f.l.AddTransaction(ctx, who, TxnInput{AccountID: ac.ID, Date: "2026-12-12", Amount: 1, ChangeID: cid()}); err == nil {
			t.Fatalf("%s added to someone else's account", name)
		}
		if err := f.l.DeleteTransaction(ctx, who, tx.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s deleted someone else's transaction: %v", name, err)
		}
		if _, err := f.l.UpdateAccount(ctx, who, ac.ID, "mine", false, cid()); err == nil {
			t.Fatalf("%s renamed someone else's account", name)
		}
	}
	// The records layer agrees, through the paths an admin tool could use.
	if l, _ := f.rs.List(ctx, f.jules, Family); len(l) != 0 {
		t.Fatalf("the admin lists %d ledger records", len(l))
	}
	if _, err := f.rs.Get(ctx, f.jules, ac.ID); !errors.Is(err, records.ErrNotFound) {
		t.Fatalf("the admin got the account: %v", err)
	}
	if bin, _ := f.rs.RecycleBin(ctx, f.jules); len(bin) != 0 {
		t.Fatalf("the admin's recycle bin shows %d", len(bin))
	}
	if err := f.l.DeleteTransaction(ctx, f.mo, tx.ID); err != nil {
		t.Fatal(err)
	}
	if bin, _ := f.rs.RecycleBin(ctx, f.jules); len(bin) != 0 {
		t.Fatalf("the admin's recycle bin shows a deleted private transaction: %d", len(bin))
	}
	// Robin is an adult and keeps a ledger of their own, but a younger child has none.
	if _, err := f.l.CreateAccount(ctx, f.robin, AccountInput{Name: "Robin", Kind: "cash", Currency: "USD", ChangeID: cid()}); err != nil {
		t.Fatalf("an adult could not start a ledger: %v", err)
	}
	if accts, _, _ := f.l.Accounts(ctx, f.mo); len(accts) != 1 || accts[0].Name != "Mo's savings" {
		t.Fatalf("one person saw another's accounts: %+v", accts)
	}
	if _, err := f.l.CreateAccount(ctx, f.casey, AccountInput{Name: "Casey", Kind: "cash", Currency: "USD", ChangeID: cid()}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a younger child started a ledger: %v", err)
	}
}

// When Budget is switched off the owner still reads and deletes what is theirs, and nothing new can be added.
func TestSwitchingBudgetOffKeepsTheOwnersLedgerReadableAndDeletable(t *testing.T) {
	f, ctx := newFx(t)
	ac := mustAccount(t, f, f.mo, "Wallet", "USD", 100)
	tx, err := f.l.AddTransaction(ctx, f.mo, TxnInput{AccountID: ac.ID, Date: "2026-12-12", Amount: -10, ChangeID: cid()})
	if err != nil {
		t.Fatal(err)
	}
	f.l.Enabled = func(context.Context, string, string) (bool, error) { return false, nil }
	if _, err := f.l.AddTransaction(ctx, f.mo, TxnInput{AccountID: ac.ID, Date: "2026-12-13", Amount: -1, ChangeID: cid()}); !errors.Is(err, ErrOff) {
		t.Fatalf("%v", err)
	}
	if _, err := f.l.CreateAccount(ctx, f.mo, AccountInput{Name: "New", Kind: "cash", Currency: "USD", ChangeID: cid()}); !errors.Is(err, ErrOff) {
		t.Fatalf("%v", err)
	}
	if l, err := f.l.Transactions(ctx, f.mo, "", "", "", 0); err != nil || len(l) != 1 {
		t.Fatalf("%v %v", l, err)
	}
	if accts, _, err := f.l.Accounts(ctx, f.mo); err != nil || len(accts) != 1 || accts[0].Balance != 90 {
		t.Fatalf("%+v %v", accts, err)
	}
	if err := f.l.DeleteTransaction(ctx, f.mo, tx.ID); err != nil {
		t.Fatal(err)
	}
}

func TestRetriesWithTheSameChangeIDAddOnce(t *testing.T) {
	f, ctx := newFx(t)
	ac := mustAccount(t, f, f.mo, "Wallet", "USD", 0)
	id := cid()
	for i := 0; i < 3; i++ {
		if _, err := f.l.AddTransaction(ctx, f.mo, TxnInput{AccountID: ac.ID, Date: "2026-12-12", Amount: -10, ChangeID: id}); err != nil {
			t.Fatal(err)
		}
	}
	if accts, _, _ := f.l.Accounts(ctx, f.mo); accts[0].Balance != -10 || accts[0].Count != 1 {
		t.Fatalf("%+v", accts)
	}
}

func TestAnAmountAtTheLimitSurvivesStorageExactly(t *testing.T) {
	f, ctx := newFx(t)
	ac := mustAccount(t, f, f.mo, "Big", "USD", MaxMinor)
	if _, err := f.l.AddTransaction(ctx, f.mo, TxnInput{AccountID: ac.ID, Date: "2026-12-12", Amount: -(MaxMinor - 1), ChangeID: cid()}); err != nil {
		t.Fatal(err)
	}
	accts, _, _ := f.l.Accounts(ctx, f.mo)
	if accts[0].Opening != MaxMinor || accts[0].Balance != 1 {
		t.Fatalf("%+v", accts[0])
	}
}
