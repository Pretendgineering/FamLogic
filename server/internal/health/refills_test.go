package health

import (
	"context"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/settings"
)

type fakeNotify struct {
	sent map[string][]string
	all  []notify.Notice
}

func (n *fakeNotify) Notify(_ context.Context, x notify.Notice) (notify.Outcome, int, error) {
	if n.sent == nil {
		n.sent = map[string][]string{}
	}
	n.sent[x.AccountID] = append(n.sent[x.AccountID], x.RecordRef)
	n.all = append(n.all, x)
	return notify.Alert, 1, nil
}

// A refill reminder goes to the person who keeps the medicine and to nobody else, once for each
// stage and refill day, and never carries the medicine's name or the dose.
func TestRefillRemindersGoOnlyToTheKeeperOnceAndNameNothing(t *testing.T) {
	f, ctx := newFx(t)
	m, err := f.h.AddMedicine(ctx, f.robin, MedicineInput{Name: "Ibuprofen", Dose: "5 ml", RefillOn: "2026-12-30", ChangeID: cid()})
	if err != nil {
		t.Fatal(err)
	}
	none, _ := f.h.AddMedicine(ctx, f.robin, MedicineInput{Name: "Vitamin D", ChangeID: cid()})
	stopped, _ := f.h.AddMedicine(ctx, f.robin, MedicineInput{Name: "Old one", RefillOn: "2026-12-25", StoppedOn: "2026-12-01", ChangeID: cid()})
	fn := &fakeNotify{}
	cat, _ := settings.Load()
	st := &settings.Service{DB: f.db, Cat: cat}
	f.h.Notify, f.h.Settings = fn, st
	refill := time.Date(2026, 12, 30, 7, 30, 0, 0, time.UTC)
	if n, _ := f.h.SweepRefills(ctx, refill.AddDate(0, 0, -20)); n != 0 {
		t.Fatalf("too early: %d", n)
	}
	n, err := f.h.SweepRefills(ctx, refill.AddDate(0, 0, -5))
	if err != nil || n != 1 || len(fn.sent["acc_robin"]) != 1 || len(fn.sent["acc_jules"])+len(fn.sent["acc_casey"])+len(fn.sent["acc_mo"]) != 0 {
		t.Fatalf("first sweep: %d %v %v", n, err, fn.sent)
	}
	got := fn.all[0]
	if got.RecordRef != m.ID || got.Category != Family || got.Preview != "" {
		t.Fatalf("the notice names only the area and an opaque reference: %+v", got)
	}
	for _, id := range []string{none.ID, stopped.ID} {
		for _, ref := range fn.sent["acc_robin"] {
			if ref == id {
				t.Fatalf("a reminder for a medicine with no refill day or one that was stopped: %s", id)
			}
		}
	}
	if n, _ := f.h.SweepRefills(ctx, refill.AddDate(0, 0, -4)); n != 0 {
		t.Fatalf("told twice: %d", n)
	}
	if n, _ := f.h.SweepRefills(ctx, refill.AddDate(0, 0, 2)); n != 1 {
		t.Fatalf("no overdue reminder: %d", n)
	}
	if n, _ := f.h.SweepRefills(ctx, refill.AddDate(0, 0, 3)); n != 0 {
		t.Fatalf("overdue told twice: %d", n)
	}
	// A new refill day starts again.
	if _, err := f.h.EditMedicine(ctx, f.robin, m.ID, m.Revision, MedicineEdit{RefillOn: ptr("2027-02-10")}, cid()); err != nil {
		t.Fatal(err)
	}
	if n, _ := f.h.SweepRefills(ctx, time.Date(2027, 2, 5, 7, 30, 0, 0, time.UTC)); n != 1 {
		t.Fatalf("a new refill day did not start new reminders: %d", n)
	}
}

func TestRefillRemindersCanBeTurnedOff(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.h.AddMedicine(ctx, f.robin, MedicineInput{Name: "Inhaler", RefillOn: "2026-12-30", ChangeID: cid()}); err != nil {
		t.Fatal(err)
	}
	fn := &fakeNotify{}
	cat, _ := settings.Load()
	st := &settings.Service{DB: f.db, Cat: cat}
	f.h.Notify, f.h.Settings = fn, st
	if err := st.Set(ctx, RefillSetting, f.group, f.robinMem, "acc_robin", false); err != nil {
		t.Fatal(err)
	}
	if n, _ := f.h.SweepRefills(ctx, time.Date(2026, 12, 28, 7, 30, 0, 0, time.UTC)); n != 0 || len(fn.all) != 0 {
		t.Fatalf("told after turning it off: %d", n)
	}
	if err := st.Set(ctx, RefillSetting, f.group, f.robinMem, "acc_robin", true); err != nil {
		t.Fatal(err)
	}
	if n, _ := f.h.SweepRefills(ctx, time.Date(2026, 12, 28, 7, 30, 0, 0, time.UTC)); n != 1 {
		t.Fatalf("not told after turning it back on: %d", n)
	}
}
