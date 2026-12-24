package ledger

import (
	"testing"
	"time"
)

func TestForecastLooksAheadPerCurrencyAndWarnsWhenCashFallsShort(t *testing.T) {
	f, ctx := newFx(t)
	f.l.Clock = func() time.Time { return *f.now } // today is 2026-12-20
	usd := mustAccount(t, f, f.mo, "Everyday", "USD", 100000)
	eur := mustAccount(t, f, f.mo, "Trip cash", "EUR", 500)
	// rent 90 000 on the 22nd from the everyday account, power 8 000 on the 28th, a euro bill, and a paid one
	newBill(t, f, BillInput{Name: "Rent", Amount: 90000, Start: "2026-12-22", Rule: "FREQ=MONTHLY", AccountID: usd.ID})
	newBill(t, f, BillInput{Name: "Power", Amount: 8000, Start: "2026-12-28", Rule: "FREQ=MONTHLY"})
	newBill(t, f, BillInput{Name: "Museum", Currency: "EUR", Amount: 900, Start: "2026-12-24"})
	paid := newBill(t, f, BillInput{Name: "Phone", Amount: 3000, Start: "2026-12-21"})
	if _, err := f.l.AddPayment(ctx, f.mo, paid.ID, PaymentInput{Occurrence: "2026-12-21", Amount: 3000, Date: "2026-12-20", ChangeID: cid()}); err != nil {
		t.Fatal(err)
	}
	// a subscription renewing monthly, and a cancelled one that never shows
	if _, err := f.l.CreateSubscription(ctx, f.mo, SubscriptionInput{Name: "Films", Currency: "USD", Cycle: "monthly", Amount: 1599, Renews: "2027-01-05", ChangeID: cid()}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.l.CreateSubscription(ctx, f.mo, SubscriptionInput{Name: "Old", Currency: "USD", Cycle: "monthly", Amount: 500, Renews: "2027-01-06", State: SubCancelled, ChangeID: cid()}); err != nil {
		t.Fatal(err)
	}
	fc, err := f.l.Forecast(ctx, f.mo, 60, "month")
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]int{}
	for _, it := range fc.Items {
		names[it.Name]++
	}
	// Window is Dec 20 to Feb 18: Rent falls on Dec 22 and Jan 22, Films on Jan 5 and Feb 5, Old never
	if names["Rent"] != 2 || names["Films"] != 2 || names["Old"] != 0 || names["Museum"] < 1 {
		t.Fatalf("%v", names)
	}
	for _, it := range fc.Items {
		if it.Name == "Phone" && it.Date == "2026-12-21" {
			t.Fatalf("a paid due date is still listed: %+v", it)
		}
	}
	var u, e ForecastCurrency
	for _, c := range fc.Currencies {
		switch c.Currency {
		case "USD":
			u = c
		case "EUR":
			e = c
		}
	}
	if !u.Known || u.Available != 100000 || u.Obligations <= 0 || u.Left != u.Available-u.Obligations || !u.Short {
		t.Fatalf("dollars: %+v", u)
	}
	if !e.Known || e.Available != 500 || e.Obligations < 900 || !e.Short {
		t.Fatalf("euros stand apart: %+v", e)
	}
	var acct ForecastAccount
	for _, a := range fc.Accounts {
		if a.ID == usd.ID {
			acct = a
		}
	}
	// after the first rent, 10 000 is left; it goes below zero when the next rent falls due
	if acct.Balance != 100000 || acct.Lowest >= 0 || !acct.Short || acct.LowestOn == "" {
		t.Fatalf("account: %+v", acct)
	}
	for _, a := range fc.Accounts {
		if a.ID == eur.ID && a.Lowest > 500 {
			t.Fatalf("%+v", a)
		}
	}
	// every period's total adds up to the currency's total, exactly, and nothing crosses currencies
	sums := map[string]int64{}
	for _, p := range fc.Periods {
		sums[p.Currency] += p.Obligations
	}
	if sums["USD"] != u.Obligations || sums["EUR"] != e.Obligations {
		t.Fatalf("periods %v do not add up to %d and %d", sums, u.Obligations, e.Obligations)
	}
}

func TestForecastEstimatesAVariableBillAndTreatsOverdueAsDueToday(t *testing.T) {
	f, ctx := newFx(t)
	f.l.Clock = func() time.Time { return *f.now }
	mustAccount(t, f, f.mo, "Everyday", "USD", 50000)
	water := newBill(t, f, BillInput{Name: "Water", Amount: 0, Variable: true, Start: "2026-10-05", Rule: "FREQ=MONTHLY"})
	for occ, amt := range map[string]int64{"2026-10-05": 4001, "2026-11-05": 4100} {
		if _, err := f.l.AddPayment(ctx, f.mo, water.ID, PaymentInput{Occurrence: occ, Amount: amt, Date: occ, ChangeID: cid()}); err != nil {
			t.Fatal(err)
		}
	}
	newBill(t, f, BillInput{Name: "Late", Amount: 1500, Start: "2026-12-01"}) // a one-off nobody paid
	fc, err := f.l.Forecast(ctx, f.mo, 30, "week")
	if err != nil {
		t.Fatal(err)
	}
	var w, late *ForecastItem
	for i := range fc.Items {
		switch fc.Items[i].Name {
		case "Water":
			if w == nil {
				w = &fc.Items[i]
			}
		case "Late":
			late = &fc.Items[i]
		}
	}
	// the average of 4001 and 4100 is 4050.5, which rounds half up to 4051
	if w == nil || !w.Estimated || w.Amount != 4051 {
		t.Fatalf("estimate: %+v", w)
	}
	if late == nil || !late.Overdue || late.Date != fc.From || late.Amount != 1500 {
		t.Fatalf("overdue: %+v", late)
	}
	for _, p := range fc.Periods {
		if p.Start > p.End {
			t.Fatalf("%+v", p)
		}
	}
	for _, bad := range []struct {
		days   int
		period string
	}{{3, "month"}, {400, "month"}, {30, "year"}} {
		if _, err := f.l.Forecast(ctx, f.mo, bad.days, bad.period); err == nil {
			t.Fatalf("%v was accepted", bad)
		}
	}
}

func TestForecastIsOnlyWhatThePersonMayRead(t *testing.T) {
	f, ctx := newFx(t)
	f.l.Clock = func() time.Time { return *f.now }
	newBill(t, f, BillInput{Name: "Secret bill", Amount: 1234, Start: "2026-12-22"})
	fc, err := f.l.Forecast(ctx, f.jules, 60, "month")
	if err != nil {
		t.Fatal(err)
	}
	if len(fc.Items) != 0 || len(fc.Accounts) != 0 || len(fc.Currencies) != 0 {
		t.Fatalf("a Group Admin read someone else's ledger: %+v", fc)
	}
}
