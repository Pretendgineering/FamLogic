package ledger

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

type taskLog struct {
	made   []string // title|due|assignees
	assign [][]string
	closed []string
	n      int
}

func (k *taskLog) MakeTask(_ context.Context, group, as, title, due string, assignees []string, changeID string) (string, error) {
	k.n++
	k.made = append(k.made, fmt.Sprintf("%s|%s|%s|%s", title, due, as, strings.Join(assignees, ",")))
	k.assign = append(k.assign, assignees)
	return fmt.Sprintf("task%d", k.n), nil
}

func (k *taskLog) CloseTask(_ context.Context, group, as, id string) error {
	k.closed = append(k.closed, id)
	return nil
}

func TestABillsChoreIsMadeOnceAheadAndClosedByPaymentNeverTheOtherWayAround(t *testing.T) {
	f, _ := newFx(t)
	k := &taskLog{}
	f.l.Clock = func() time.Time { return *f.now } // 2026-12-20
	f.l.DB, f.l.Tasks = f.db, k
	b := newBill(t, f, BillInput{Amount: 8000, Start: "2026-12-22", Rule: "FREQ=MONTHLY", ChoreLead: 3})
	newBill(t, f, BillInput{Name: "No chore", Amount: 100, Start: "2026-12-22"})
	newBill(t, f, BillInput{Name: "Too far", Amount: 100, Start: "2027-02-01", ChoreLead: 3})

	n, err := f.l.SweepChores(f.ctx(), *f.now)
	if err != nil || n != 1 || len(k.made) != 1 {
		t.Fatalf("%d %v %v", n, err, k.made)
	}
	if k.made[0] != "Pay Power|2026-12-22T09:00:00Z|"+f.moMem+"|" {
		t.Fatalf("a personal bill's chore should be private, titled with the name only: %s", k.made[0])
	}
	// again the same day: none; the chore is never a second time
	if n, _ := f.l.SweepChores(f.ctx(), *f.now); n != 0 || len(k.made) != 1 {
		t.Fatalf("a second chore: %d %v", n, k.made)
	}
	// nothing the chore does touches the bill: paying is the only thing that closes it
	o, _ := f.l.BillOccurrence(f.ctx(), f.mo, b.ID, "2026-12-22")
	if o.Status == StPaid {
		t.Fatalf("a chore marked the bill paid: %+v", o)
	}
	if len(k.closed) != 0 {
		t.Fatalf("closed too early: %v", k.closed)
	}
	// a part payment does not close it; the rest does, at once
	if _, err := f.l.AddPayment(f.ctx(), f.mo, b.ID, PaymentInput{Occurrence: "2026-12-22", Amount: 3000, Date: "2026-12-20", ChangeID: cid()}); err != nil {
		t.Fatal(err)
	}
	if len(k.closed) != 0 {
		t.Fatalf("a part payment closed the chore: %v", k.closed)
	}
	if _, err := f.l.AddPayment(f.ctx(), f.mo, b.ID, PaymentInput{Occurrence: "2026-12-22", Amount: 5000, Date: "2026-12-20", ChangeID: cid()}); err != nil {
		t.Fatal(err)
	}
	if len(k.closed) != 1 || k.closed[0] != "task1" {
		t.Fatalf("paying should close this due date's chore: %v", k.closed)
	}
	// the next month gets its own, and a skipped one is closed by the sweep
	*f.now = time.Date(2027, 1, 20, 12, 0, 0, 0, time.UTC)
	if n, _ := f.l.SweepChores(f.ctx(), *f.now); n != 1 || len(k.made) != 2 {
		t.Fatalf("the next month's chore: %d %v", n, k.made)
	}
	if _, err := f.l.MarkOccurrence(f.ctx(), f.mo, b.ID, "2027-01-22", MarkInput{State: StSkipped, ChangeID: cid()}); err != nil {
		t.Fatal(err)
	}
	if len(k.closed) != 2 {
		t.Fatalf("skipping should close it: %v", k.closed)
	}
}

func TestChoresAreCheckedAndFamilyChoresOnlyNameThoseWhoMaySeeTheBill(t *testing.T) {
	f, _ := newFx(t)
	k := &taskLog{}
	hh := &Service{Records: f.rs, Allow: f.l.Allow, Household: true, Clock: func() time.Time { return *f.now }, DB: f.db, Tasks: k}
	// a personal bill cannot name people; a lead of 2 days is not offered
	if _, err := f.l.CreateBill(f.ctx(), f.mo, BillInput{Name: "X", Currency: "USD", Amount: 100, Start: "2027-01-01", ChoreLead: 3, ChoreAssignees: []string{f.robinMem}, ChangeID: cid()}); err == nil {
		t.Fatal("a personal bill named someone")
	}
	if _, err := hh.CreateBill(f.ctx(), f.robin, BillInput{Name: "X", Currency: "USD", Amount: 100, Start: "2027-01-01", ChoreLead: 2, ChangeID: cid()}); err == nil {
		t.Fatal("a lead of two days was accepted")
	}
	if _, err := hh.CreateBill(f.ctx(), f.robin, BillInput{Name: "X", Currency: "USD", Amount: 100, Start: "2027-01-01", ChoreAssignees: []string{f.julesMem}, ChangeID: cid()}); err == nil {
		t.Fatal("people were named with the chore switched off")
	}
	// Robin (an adult) makes a family bill for himself, Jules (adult) and Mo (a teenager the area does not reach)
	if _, err := hh.CreateBill(f.ctx(), f.robin, BillInput{Name: "Rent", Currency: "USD", Amount: 120000, Start: "2026-12-22", Rule: "FREQ=MONTHLY", ChoreLead: 7,
		ChoreAssignees: []string{f.robinMem, f.julesMem, f.moMem}, ChangeID: cid()}); err != nil {
		t.Fatal(err)
	}
	n, err := hh.SweepChores(f.ctx(), *f.now)
	if err != nil || n != 1 || len(k.assign) != 1 {
		t.Fatalf("%d %v %v", n, err, k.made)
	}
	got := strings.Join(k.assign[0], ",")
	if !strings.Contains(got, f.robinMem) || !strings.Contains(got, f.julesMem) || strings.Contains(got, f.moMem) {
		t.Fatalf("the chore went to someone who cannot open the bill, or missed one who can: %s", got)
	}
	if !strings.HasPrefix(k.made[0], "Pay Rent|2026-12-22T09:00:00Z|"+f.robinMem) {
		t.Fatalf("%s", k.made[0])
	}
}
