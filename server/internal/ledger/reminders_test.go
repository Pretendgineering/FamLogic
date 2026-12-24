package ledger

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/notify"
)

type sink struct{ got []notify.Notice }

func (k *sink) Notify(_ context.Context, n notify.Notice) (notify.Outcome, int, error) {
	k.got = append(k.got, n)
	return notify.Alert, 1, nil
}

func (k *sink) to(acc string) []notify.Notice {
	var out []notify.Notice
	for _, n := range k.got {
		if n.AccountID == acc {
			out = append(out, n)
		}
	}
	return out
}

func TestSubscriptionRemindersAreOncePerDateAndNeverNameAnything(t *testing.T) {
	f, _ := newFx(t)
	k := &sink{}
	f.l.Clock = func() time.Time { return *f.now } // 2026-12-20
	f.l.DB, f.l.Notify = f.db, k
	newSub(t, f, SubscriptionInput{Name: "Secret Therapy App", Provider: "SecretCo", Amount: 4242, TrialEnds: "2026-12-22", CancelBy: "2026-12-23", Renews: "2026-12-21", Review: "monthly"})
	newSub(t, f, SubscriptionInput{Name: "Far away", Renews: "2027-06-01"})
	newSub(t, f, SubscriptionInput{Name: "Weekly", Cycle: "weekly", Renews: "2026-12-21"})
	newSub(t, f, SubscriptionInput{Name: "Gone", Renews: "2026-12-21", State: SubCancelled})

	n, err := f.l.SweepReminders(f.ctx(), *f.now)
	if err != nil {
		t.Fatal(err)
	}
	mine := k.to("acc_mo")
	// trial, cancel-by, renewal and the review that has never happened: four, once each
	if n != 4 || len(mine) != 4 {
		t.Fatalf("told %d: %+v", n, k.got)
	}
	for _, g := range k.got {
		if g.AccountID != "acc_mo" {
			t.Fatalf("somebody else was told about a personal ledger: %+v", g)
		}
		if g.Category != Family || strings.Contains(g.Preview, "Secret") || strings.Contains(g.Preview, "4242") || strings.Contains(g.Preview, "42.42") {
			t.Fatalf("the notice named something or used the wrong area: %+v", g)
		}
	}
	// running it again the same day tells nobody twice
	if n, _ := f.l.SweepReminders(f.ctx(), *f.now); n != 0 {
		t.Fatalf("told again: %d", n)
	}
	// a changed date is a new reminder; a cancelled one is none
	subs, _, _ := f.l.Subscriptions(f.ctx(), f.mo)
	var id string
	for _, v := range subs {
		if v.Name == "Secret Therapy App" {
			id = v.ID
		}
	}
	in := SubscriptionInput{Name: "Secret Therapy App", Provider: "SecretCo", Cycle: "monthly", Amount: 4242, TrialEnds: "2026-12-23", CancelBy: "2026-12-23", Renews: "2026-12-21", Review: "monthly", Reviewed: true, ChangeID: cid()}
	if _, err := f.l.UpdateSubscription(f.ctx(), f.mo, id, in); err != nil {
		t.Fatal(err)
	}
	if n, _ := f.l.SweepReminders(f.ctx(), *f.now); n != 1 {
		t.Fatalf("a moved trial should be told once more: %d", n)
	}
	in.ChangeID, in.State = cid(), SubCancelled
	_, _ = f.l.UpdateSubscription(f.ctx(), f.mo, id, in)
	*f.now = f.now.AddDate(0, 0, 1)
	if n, _ := f.l.SweepReminders(f.ctx(), *f.now); n != 0 {
		t.Fatalf("a cancelled subscription reminded: %d", n)
	}
}

func TestFamilySubscriptionRemindersReachOnlyWhoMaySeeThem(t *testing.T) {
	f, _ := newFx(t)
	k := &sink{}
	hh := &Service{Records: f.rs, Allow: f.l.Allow, Household: true, Clock: func() time.Time { return *f.now }, DB: f.db, Notify: k}
	// Robin is an adult, Mo a teenager, Casey a younger child; Jules made the group
	if _, err := hh.CreateSubscription(f.ctx(), f.robin, SubscriptionInput{Name: "Films", Currency: "USD", Cycle: "monthly", Amount: 1599, Renews: "2026-12-21", ChangeID: cid()}); err != nil {
		t.Fatal(err)
	}
	if _, err := hh.SweepReminders(f.ctx(), *f.now); err != nil {
		t.Fatal(err)
	}
	if len(k.to("acc_robin")) != 1 || len(k.to("acc_jules")) != 1 {
		t.Fatalf("the adults should each be told once: %+v", k.got)
	}
	if len(k.to("acc_mo")) != 0 || len(k.to("acc_casey")) != 0 {
		t.Fatalf("someone the area does not reach was told: %+v", k.got)
	}
	for _, g := range k.got {
		if g.Category != HouseholdFamily {
			t.Fatalf("%+v", g)
		}
	}
}
