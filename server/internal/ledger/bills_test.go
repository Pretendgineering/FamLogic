package ledger

import (
	"context"
	"errors"
	"testing"
	"time"
)

func (f *fx) ctx() context.Context { return context.Background() }

func newBill(t *testing.T, f *fx, in BillInput) Bill {
	t.Helper()
	in.ChangeID = cid()
	if in.Name == "" {
		in.Name = "Power"
	}
	if in.Currency == "" {
		in.Currency = "USD"
	}
	b, err := f.l.CreateBill(f.ctx(), f.mo, in)
	if err != nil {
		t.Fatalf("%v", err)
	}
	return b
}

func occOn(t *testing.T, f *fx, b Bill, date string) BillOccurrence {
	t.Helper()
	o, err := f.l.BillOccurrence(f.ctx(), f.mo, b.ID, date)
	if err != nil {
		t.Fatalf("%s: %v", date, err)
	}
	return o
}

func TestBillStatusesFollowTheCalendarAndNeverTheAutopayFlag(t *testing.T) {
	f, _ := newFx(t)
	f.l.Clock = func() time.Time { return *f.now } // 2026-12-20
	cases := map[string]string{
		"2027-01-15": StUpcoming, "2026-12-24": StDueSoon, "2026-12-20": StDueToday, "2026-12-19": StGrace, "2026-12-17": StOverdue,
	}
	for date, want := range cases {
		b := newBill(t, f, BillInput{Amount: 5000, Start: date, GraceDays: 2, DueSoonDays: 5, Autopay: true})
		if o := occOn(t, f, b, date); o.Status != want || o.Paid != 0 || o.Outstanding != 5000 || !o.Autopay {
			t.Fatalf("%s: %+v", date, o)
		}
	}
	b := newBill(t, f, BillInput{Amount: 5000, Start: "2026-12-24"})
	o, err := f.l.MarkOccurrence(f.ctx(), f.mo, b.ID, "2026-12-24", MarkInput{State: StScheduled, ChangeID: cid()})
	if err != nil || o.Status != StScheduled || o.Outstanding != 5000 || o.Paid != 0 {
		t.Fatalf("a scheduled payment is not a paid one: %+v %v", o, err)
	}
	o, _ = f.l.MarkOccurrence(f.ctx(), f.mo, b.ID, "2026-12-24", MarkInput{State: StSkipped, ChangeID: cid()})
	if o.Status != StSkipped {
		t.Fatalf("%+v", o)
	}
	if _, err := f.l.AddPayment(f.ctx(), f.mo, b.ID, PaymentInput{Occurrence: "2026-12-24", Amount: 100, Date: "2026-12-20", ChangeID: cid()}); !errors.Is(err, ErrBad) {
		t.Fatalf("a skipped date took a payment: %v", err)
	}
	o, _ = f.l.MarkOccurrence(f.ctx(), f.mo, b.ID, "2026-12-24", MarkInput{ChangeID: cid()})
	if o.Status != StDueSoon || o.Mark != "" {
		t.Fatalf("%+v", o)
	}
}

func TestPartialPaymentsReduceWhatIsOwedOnceAndCloseOnlyThatDate(t *testing.T) {
	f, _ := newFx(t)
	f.l.Clock = func() time.Time { return *f.now }
	acc := mustAccount(t, f, f.mo, "Bank", "USD", 100000)
	b := newBill(t, f, BillInput{Amount: 10000, Start: "2026-12-10", Rule: "FREQ=MONTHLY"})
	// a transaction the bank imported for part of it
	tx, err := f.l.AddTransaction(f.ctx(), f.mo, TxnInput{AccountID: acc.ID, Date: "2026-12-11", Amount: -4000, Payee: "Power", ChangeID: cid()})
	if err != nil {
		t.Fatal(err)
	}
	o := occOn(t, f, b, "2026-12-10")
	if o.Status != StOverdue || len(o.Matches) != 0 {
		t.Fatalf("an amount that is not what is left is not suggested: %+v", o)
	}
	o, err = f.l.AddPayment(f.ctx(), f.mo, b.ID, PaymentInput{Occurrence: "2026-12-10", Amount: 4000, Date: "2026-12-11", TransactionID: tx.ID, ChangeID: cid()})
	if err != nil || o.Status != StPartial || o.Paid != 4000 || o.Outstanding != 6000 || !o.Overdue || len(o.Payments) != 1 || !o.Payments[0].Linked {
		t.Fatalf("%+v %v", o, err)
	}
	if _, err := f.l.AddPayment(f.ctx(), f.mo, b.ID, PaymentInput{Occurrence: "2026-12-10", Amount: 1000, Date: "2026-12-12", TransactionID: tx.ID, ChangeID: cid()}); !errors.Is(err, ErrBad) {
		t.Fatalf("one transaction paid twice: %v", err)
	}
	if _, err := f.l.AddPayment(f.ctx(), f.mo, b.ID, PaymentInput{Occurrence: "2026-12-10", Amount: 6001, Date: "2026-12-12", ChangeID: cid()}); !errors.Is(err, ErrBad) {
		t.Fatalf("paid more than is left: %v", err)
	}
	// the rest, with a new ledger entry added from the payment
	o, err = f.l.AddPayment(f.ctx(), f.mo, b.ID, PaymentInput{Occurrence: "2026-12-10", Amount: 6000, Date: "2026-12-14", NewEntry: &NewEntry{AccountID: acc.ID}, ChangeID: cid()})
	if err != nil || o.Status != StPaid || o.Paid != 10000 || o.Outstanding != 0 || o.Overdue {
		t.Fatalf("%+v %v", o, err)
	}
	if got := occOn(t, f, b, "2027-01-10"); got.Status != StUpcoming || got.Paid != 0 || got.Outstanding != 10000 {
		t.Fatalf("paying one date touched the next: %+v", got)
	}
	list, _ := f.l.Transactions(f.ctx(), f.mo, acc.ID, "", "", 0)
	var n int
	for _, x := range list {
		if x.Payee == "Power" {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("an expense was duplicated or lost: %d", n)
	}
	// a correction takes a payment back, and deleting the transaction leaves the payment counting
	o, err = f.l.DeletePayment(f.ctx(), f.mo, b.ID, o.Payments[1].ID)
	if err != nil || o.Status != StPartial || o.Paid != 4000 {
		t.Fatalf("%+v %v", o, err)
	}
	if err := f.l.DeleteTransaction(f.ctx(), f.mo, tx.ID); err != nil {
		t.Fatal(err)
	}
	if o = occOn(t, f, b, "2026-12-10"); o.Paid != 4000 || o.Payments[0].Linked {
		t.Fatalf("%+v", o)
	}
}

func TestAMatchIsOnlySuggestedWhenTheAmountIsExactlyWhatIsLeft(t *testing.T) {
	f, _ := newFx(t)
	f.l.Clock = func() time.Time { return *f.now }
	acc := mustAccount(t, f, f.mo, "Bank", "USD", 0)
	b := newBill(t, f, BillInput{Amount: 7500, Start: "2026-12-22"})
	hit, _ := f.l.AddTransaction(f.ctx(), f.mo, TxnInput{AccountID: acc.ID, Date: "2026-12-21", Amount: -7500, ChangeID: cid()})
	f.l.AddTransaction(f.ctx(), f.mo, TxnInput{AccountID: acc.ID, Date: "2026-12-21", Amount: -7400, ChangeID: cid()})
	f.l.AddTransaction(f.ctx(), f.mo, TxnInput{AccountID: acc.ID, Date: "2026-11-01", Amount: -7500, ChangeID: cid()})
	o := occOn(t, f, b, "2026-12-22")
	if len(o.Matches) != 1 || o.Matches[0] != hit.ID {
		t.Fatalf("%+v", o.Matches)
	}
}

func TestChangingTheAmountOrScheduleLeavesEarlierMonthsAlone(t *testing.T) {
	f, _ := newFx(t)
	f.l.Clock = func() time.Time { return *f.now } // 2026-12-20
	b := newBill(t, f, BillInput{Amount: 10000, Start: "2026-10-05", Rule: "FREQ=MONTHLY"})
	up, err := f.l.UpdateBill(f.ctx(), f.mo, b.ID, BillInput{Name: "Power", Amount: 12000, Start: "2026-10-05", Rule: "FREQ=MONTHLY", EffectiveFrom: "2026-12-01", ChangeID: cid()})
	if err != nil || len(up.Terms) != 2 {
		t.Fatalf("%+v %v", up, err)
	}
	for date, want := range map[string]int64{"2026-10-05": 10000, "2026-11-05": 10000, "2026-12-05": 12000, "2027-01-05": 12000} {
		if o := occOn(t, f, b, date); o.Expected != want {
			t.Fatalf("%s: %d", date, o.Expected)
		}
	}
	// moving to a quarterly schedule from February keeps the monthly ones before it
	up, err = f.l.UpdateBill(f.ctx(), f.mo, b.ID, BillInput{Name: "Power", Amount: 12000, Start: "2027-02-05", Rule: "FREQ=MONTHLY;INTERVAL=3", EffectiveFrom: "2027-02-01", ChangeID: cid()})
	if err != nil || len(up.Terms) != 3 {
		t.Fatalf("%+v %v", up, err)
	}
	list, _ := f.l.BillOccurrences(f.ctx(), f.mo, "2027-01-01", "2027-06-30")
	var got []string
	for _, o := range list {
		got = append(got, o.Date)
	}
	if len(got) != 3 || got[0] != "2027-01-05" || got[1] != "2027-02-05" || got[2] != "2027-05-05" {
		t.Fatalf("%v", got)
	}
	// changing only the name makes no new terms
	up, _ = f.l.UpdateBill(f.ctx(), f.mo, b.ID, BillInput{Name: "Electric", Amount: 12000, Start: "2027-02-05", Rule: "FREQ=MONTHLY;INTERVAL=3", ChangeID: cid()})
	if len(up.Terms) != 3 || up.Name != "Electric" {
		t.Fatalf("%+v", up)
	}
}

func TestAVariableBillTakesItsAmountForEachDate(t *testing.T) {
	f, _ := newFx(t)
	f.l.Clock = func() time.Time { return *f.now }
	b := newBill(t, f, BillInput{Variable: true, Start: "2026-12-28", Rule: "FREQ=MONTHLY"})
	o := occOn(t, f, b, "2026-12-28")
	if o.Expected != 0 || !o.Variable || o.Status != StUpcoming {
		t.Fatalf("%+v", o)
	}
	o, err := f.l.MarkOccurrence(f.ctx(), f.mo, b.ID, "2026-12-28", MarkInput{Expected: 8123, ChangeID: cid()})
	if err != nil || o.Expected != 8123 || o.Outstanding != 8123 {
		t.Fatalf("%+v %v", o, err)
	}
	if got := occOn(t, f, b, "2027-01-28"); got.Expected != 0 {
		t.Fatalf("the estimate leaked to the next month: %+v", got)
	}
	o, _ = f.l.AddPayment(f.ctx(), f.mo, b.ID, PaymentInput{Occurrence: "2026-12-28", Amount: 8123, Date: "2026-12-20", ChangeID: cid()})
	if o.Status != StPaid {
		t.Fatalf("%+v", o)
	}
}

func TestBillsAreCheckedAndPrivate(t *testing.T) {
	f, _ := newFx(t)
	f.l.Clock = func() time.Time { return *f.now }
	bad := []BillInput{
		{Name: "", Currency: "USD", Amount: 1, Start: "2026-12-24"},
		{Name: "x", Currency: "USD", Amount: 0, Start: "2026-12-24"},
		{Name: "x", Currency: "USD", Amount: 1, Start: "soon"},
		{Name: "x", Currency: "USD", Amount: 1, Start: "2026-12-24", Rule: "EVERY MONDAY"},
		{Name: "x", Currency: "USD", Amount: 1, Start: "2026-12-24", PortalURL: "http://pay.example"},
		{Name: "x", Currency: "USD", Amount: 1, Start: "2026-12-24", GraceDays: 61},
		{Name: "x", Currency: "XXX", Amount: 1, Start: "2026-12-24"},
		{Name: "x", Currency: "USD", Amount: MaxMinor + 1, Start: "2026-12-24"},
	}
	for i, in := range bad {
		in.ChangeID = cid()
		if _, err := f.l.CreateBill(f.ctx(), f.mo, in); !errors.Is(err, ErrBad) {
			t.Fatalf("%d: %v", i, err)
		}
	}
	b := newBill(t, f, BillInput{Amount: 100, Start: "2026-12-24", PortalURL: "https://pay.example/x"})
	for name, who := range map[string]recordsActor{"jules": f.jules, "robin": f.robin} {
		if l, err := f.l.Bills(f.ctx(), who); err != nil || len(l) != 0 {
			t.Fatalf("%s: %v %v", name, l, err)
		}
		if l, err := f.l.BillOccurrences(f.ctx(), who, "", ""); err != nil || len(l) != 0 {
			t.Fatalf("%s: %v %v", name, l, err)
		}
		if _, err := f.l.AddPayment(f.ctx(), who, b.ID, PaymentInput{Occurrence: "2026-12-24", Amount: 1, Date: "2026-12-20", ChangeID: cid()}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s paid someone else's bill: %v", name, err)
		}
		if err := f.l.DeleteBill(f.ctx(), who, b.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s deleted a bill: %v", name, err)
		}
	}
	if _, err := f.l.MarkOccurrence(f.ctx(), f.mo, b.ID, "2026-12-25", MarkInput{State: StSkipped, ChangeID: cid()}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a day that is not a due date took a mark: %v", err)
	}
	if err := f.l.DeleteBill(f.ctx(), f.mo, b.ID); err != nil {
		t.Fatal(err)
	}
	if l, _ := f.l.Bills(f.ctx(), f.mo); len(l) != 0 {
		t.Fatalf("%v", l)
	}
}
