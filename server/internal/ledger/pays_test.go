package ledger

import (
	"errors"
	"testing"
	"time"
)

func TestAPayScheduleIsPrivateCheckedAndCountedInTheForecast(t *testing.T) {
	f, ctx := newFx(t)
	f.l.Clock = func() time.Time { return *f.now } // 2026-12-20
	usd := mustAccount(t, f, f.mo, "Everyday", "USD", 10000)
	eur := mustAccount(t, f, f.mo, "Trip cash", "EUR", 100)
	for name, in := range map[string]PayInput{
		"no name":      {Currency: "USD", Amount: 1, Start: "2026-12-24"},
		"zero amount":  {Name: "Job", Currency: "USD", Start: "2026-12-24"},
		"bad date":     {Name: "Job", Currency: "USD", Amount: 1, Start: "soon"},
		"daily":        {Name: "Job", Currency: "USD", Amount: 1, Start: "2026-12-24", Rule: "FREQ=DAILY"},
		"other money":  {Name: "Job", Currency: "USD", Amount: 1, Start: "2026-12-24", AccountID: eur.ID},
		"unknown acct": {Name: "Job", Currency: "USD", Amount: 1, Start: "2026-12-24", AccountID: "nope"},
	} {
		in.ChangeID = cid()
		if _, err := f.l.CreatePay(ctx, f.mo, in); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}
	// rent of 90 000 on the 22nd; pay of 50 000 every two weeks from the 22nd into the same account
	newBill(t, f, BillInput{Name: "Rent", Amount: 90000, Start: "2026-12-22", Rule: "FREQ=MONTHLY", AccountID: usd.ID})
	before, err := f.l.Forecast(ctx, f.mo, 30, "month")
	if err != nil {
		t.Fatal(err)
	}
	if len(before.Income) != 0 || before.Currencies[0].Income != 0 {
		t.Fatalf("income appeared without a schedule: %+v", before)
	}
	p, err := f.l.CreatePay(ctx, f.mo, PayInput{Name: "Job", Currency: "USD", Amount: 50000, Start: "2026-12-22", Rule: "FREQ=WEEKLY;INTERVAL=2", AccountID: usd.ID, ChangeID: cid()})
	if err != nil {
		t.Fatal(err)
	}
	fc, err := f.l.Forecast(ctx, f.mo, 30, "month")
	if err != nil {
		t.Fatal(err)
	}
	// 30 days from the 20th: pay on Dec 22, Jan 5 and Jan 19
	if len(fc.Income) != 3 || fc.Income[0].Date != "2026-12-22" || fc.Income[2].Date != "2027-01-19" {
		t.Fatalf("%+v", fc.Income)
	}
	c := fc.Currencies[0]
	if c.Income != 150000 || c.Left != c.Available+c.Income-c.Obligations || c.Obligations != 90000 {
		t.Fatalf("%+v", c)
	}
	// on the 22nd the rent goes first: 10 000 - 90 000 = -80 000 is the low point, then the pay brings it back up
	var a ForecastAccount
	for _, x := range fc.Accounts {
		if x.ID == usd.ID {
			a = x
		}
	}
	if a.Lowest != -80000 || a.LowestOn != "2026-12-22" || !a.Short {
		t.Fatalf("the shortfall on the rent day was hidden by the pay: %+v", a)
	}
	// nobody else sees it, and the family's bills have none
	if other, _ := f.l.Pays(ctx, f.jules); len(other) != 0 {
		t.Fatalf("another person saw a pay schedule: %+v", other)
	}
	if fj, _ := f.l.Forecast(ctx, f.jules, 30, "month"); len(fj.Income) != 0 {
		t.Fatalf("%+v", fj.Income)
	}
	hh := &Service{Records: f.rs, Allow: f.l.Allow, Household: true, Clock: f.l.Clock, DB: f.db}
	if _, err := hh.CreatePay(ctx, f.mo, PayInput{Name: "Job", Currency: "USD", Amount: 1, Start: "2026-12-24", ChangeID: cid()}); err == nil {
		t.Fatal("the family's bills took a pay schedule")
	}
	if list, _ := hh.Pays(ctx, f.mo); len(list) != 0 {
		t.Fatal("the family's bills listed pay")
	}
	if fh, _ := hh.Forecast(ctx, f.mo, 30, "month"); len(fh.Income) != 0 {
		t.Fatalf("the family's forecast held income: %+v", fh.Income)
	}
	// changing and removing: the currency stays; another person cannot touch it
	up, err := f.l.UpdatePay(ctx, f.mo, p.ID, PayInput{Name: "Job", Currency: "EUR", Amount: 60000, Start: "2026-12-23", Rule: "FREQ=MONTHLY", AccountID: usd.ID, ChangeID: cid()})
	if err != nil || up.Currency != "USD" || up.Amount != 60000 {
		t.Fatalf("%+v %v", up, err)
	}
	if _, err := f.l.UpdatePay(ctx, f.jules, p.ID, PayInput{Name: "x", Currency: "USD", Amount: 1, Start: "2026-12-24", ChangeID: cid()}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
	if err := f.l.DeletePay(ctx, f.jules, p.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
	if err := f.l.DeletePay(ctx, f.mo, p.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := f.l.Pays(ctx, f.mo); len(list) != 0 {
		t.Fatalf("%+v", list)
	}
	for i := 0; i <= MaxPays; i++ {
		_, err = f.l.CreatePay(ctx, f.mo, PayInput{Name: "J", Currency: "USD", Amount: 1, Start: "2026-12-24", ChangeID: cid()})
	}
	if err == nil {
		t.Fatalf("more than %d pay schedules", MaxPays)
	}
}
