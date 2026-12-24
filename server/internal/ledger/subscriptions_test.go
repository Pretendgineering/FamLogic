package ledger

import (
	"errors"
	"testing"
	"time"
)

func newSub(t *testing.T, f *fx, in SubscriptionInput) SubscriptionView {
	t.Helper()
	in.ChangeID = cid()
	if in.Name == "" {
		in.Name = "Music"
	}
	if in.Currency == "" {
		in.Currency = "USD"
	}
	if in.Cycle == "" {
		in.Cycle = "monthly"
	}
	if in.Amount == 0 {
		in.Amount = 999
	}
	if in.Renews == "" {
		in.Renews = "2027-01-05"
	}
	v, err := f.l.CreateSubscription(f.ctx(), f.mo, in)
	if err != nil {
		t.Fatalf("%v", err)
	}
	return v
}

func TestSubscriptionCostsAreExactPerYearAndRoundedOncePerMonth(t *testing.T) {
	f, _ := newFx(t)
	f.l.Clock = func() time.Time { return *f.now } // 2026-12-20
	cases := []struct {
		cycle           string
		amount          int64
		annual, monthly int64
	}{
		{"monthly", 999, 11988, 999},
		{"weekly", 250, 13000, 1083}, // 13000 / 12 = 1083.33
		{"quarterly", 3000, 12000, 1000},
		{"yearly", 9999, 9999, 833}, // 833.25
		{"yearly", 1002, 1002, 84},  // 83.5 rounds half up
	}
	for _, c := range cases {
		v := newSub(t, f, SubscriptionInput{Cycle: c.cycle, Amount: c.amount})
		if v.Annual != c.annual || v.Monthly != c.monthly {
			t.Fatalf("%s %d: annual %d monthly %d, want %d and %d", c.cycle, c.amount, v.Annual, v.Monthly, c.annual, c.monthly)
		}
	}
}

func TestTheNextRenewalCountsForwardFromTheEnteredDateWithoutDrifting(t *testing.T) {
	f, _ := newFx(t)
	f.l.Clock = func() time.Time { return *f.now } // 2026-12-20
	cases := map[string][3]string{                 // cycle, renews -> next
		"a": {"monthly", "2026-01-31", "2026-12-31"},
		"b": {"monthly", "2026-11-30", "2026-12-30"},
		"c": {"yearly", "2024-02-29", "2027-02-28"},
		"d": {"weekly", "2026-12-01", "2026-12-22"},
		"e": {"quarterly", "2026-01-31", "2027-01-31"},
		"f": {"monthly", "2027-03-01", "2027-03-01"},
	}
	for k, c := range cases {
		v := newSub(t, f, SubscriptionInput{Name: k, Cycle: c[0], Renews: c[1]})
		if v.NextRenewal != c[2] {
			t.Fatalf("%s: %s %s -> %s, want %s", k, c[0], c[1], v.NextRenewal, c[2])
		}
	}
	// 31 January then February: the 28th, and March is the 31st again (counted from the anchor).
	if d := addMonths(mustDay("2026-01-31"), 1); fmtDay(d) != "2026-02-28" {
		t.Fatalf("%s", fmtDay(d))
	}
	if d := addMonths(mustDay("2026-01-31"), 2); fmtDay(d) != "2026-03-31" {
		t.Fatalf("%s", fmtDay(d))
	}
}

func mustDay(s string) time.Time { d, _ := day(s); return d }

func TestSubscriptionFlagsTotalsAndSavingsPerCurrency(t *testing.T) {
	f, _ := newFx(t)
	f.l.Clock = func() time.Time { return *f.now } // 2026-12-20
	a := newSub(t, f, SubscriptionInput{Name: "Tune", Kind: "Music", Amount: 1000, TrialEnds: "2026-12-24", CancelBy: "2026-12-30", Review: "monthly"})
	b := newSub(t, f, SubscriptionInput{Name: "Songs", Kind: "music", Amount: 500, State: SubPlanToCancel})
	c := newSub(t, f, SubscriptionInput{Name: "Films", Kind: "Video", Amount: 1500, Currency: "EUR"})
	d := newSub(t, f, SubscriptionInput{Name: "Old", Kind: "Music", Amount: 700, State: SubCancelled})
	has := func(v SubscriptionView, flag string) bool {
		for _, x := range v.Flags {
			if x == flag {
				return true
			}
		}
		return false
	}
	list, totals, err := f.l.Subscriptions(f.ctx(), f.mo)
	if err != nil || len(list) != 4 {
		t.Fatalf("%v %d", err, len(list))
	}
	by := map[string]SubscriptionView{}
	for _, v := range list {
		by[v.ID] = v
	}
	if !has(by[a.ID], "trial_ending") || !has(by[a.ID], "cancel_soon") || !has(by[a.ID], "review_due") || !has(by[a.ID], "possible_overlap") {
		t.Fatalf("flags: %v", by[a.ID].Flags)
	}
	if !has(by[b.ID], "possible_overlap") || has(by[c.ID], "possible_overlap") {
		t.Fatalf("overlap: %v %v", by[b.ID].Flags, by[c.ID].Flags)
	}
	if len(by[d.ID].Flags) != 0 {
		t.Fatalf("a cancelled one is flagged: %v", by[d.ID].Flags)
	}
	if list[len(list)-1].ID != d.ID {
		t.Fatalf("a cancelled one should be last")
	}
	if len(totals) != 2 {
		t.Fatalf("one total per currency, none across: %+v", totals)
	}
	for _, tt := range totals {
		switch tt.Currency {
		case "USD":
			if tt.Count != 2 || tt.Annual != (1000+500)*12 || tt.Monthly != 1500 || tt.Savings != 500*12 {
				t.Fatalf("%+v", tt)
			}
		case "EUR":
			if tt.Count != 1 || tt.Annual != 18000 || tt.Savings != 0 {
				t.Fatalf("%+v", tt)
			}
		}
	}
}

func TestChangingThePriceKeepsAHistoryAndAReviewIsRemembered(t *testing.T) {
	f, _ := newFx(t)
	f.l.Clock = func() time.Time { return *f.now } // 2026-12-20
	v := newSub(t, f, SubscriptionInput{Amount: 1000, Review: "monthly"})
	if len(v.Prices) != 1 || v.Prices[0].Amount != 1000 || v.Prices[0].From != "2026-12-20" {
		t.Fatalf("%+v", v.Prices)
	}
	in := SubscriptionInput{Name: v.Name, Cycle: v.Cycle, Amount: 1200, Renews: v.Renews, Review: "monthly", EffectiveFrom: "2027-01-05", ChangeID: cid()}
	u, err := f.l.UpdateSubscription(f.ctx(), f.mo, v.ID, in)
	if err != nil || u.Amount != 1200 || len(u.Prices) != 2 || u.Prices[1].From != "2027-01-05" || u.Prices[0].Amount != 1000 {
		t.Fatalf("%+v %v", u, err)
	}
	// changing nothing about the price adds no history; saying it was reviewed clears the review flag
	in.ChangeID = cid()
	in.Reviewed = true
	u, err = f.l.UpdateSubscription(f.ctx(), f.mo, v.ID, in)
	if err != nil || len(u.Prices) != 2 || u.LastReviewed != "2026-12-20" {
		t.Fatalf("%+v %v", u, err)
	}
	for _, x := range u.Flags {
		if x == "review_due" {
			t.Fatalf("still due: %v", u.Flags)
		}
	}
	// the currency stays; a status change records the date and nothing else
	in.ChangeID = cid()
	in.Currency = "EUR"
	in.State = SubCancelled
	u, _ = f.l.UpdateSubscription(f.ctx(), f.mo, v.ID, in)
	if u.Currency != "USD" || u.State != SubCancelled {
		t.Fatalf("%+v", u)
	}
}

func TestSubscriptionsAreCheckedAndPrivate(t *testing.T) {
	f, _ := newFx(t)
	bad := []SubscriptionInput{
		{Name: "", Currency: "USD", Cycle: "monthly", Amount: 100, Renews: "2027-01-01"},
		{Name: "X", Currency: "ZZZ", Cycle: "monthly", Amount: 100, Renews: "2027-01-01"},
		{Name: "X", Currency: "USD", Cycle: "daily", Amount: 100, Renews: "2027-01-01"},
		{Name: "X", Currency: "USD", Cycle: "monthly", Amount: 0, Renews: "2027-01-01"},
		{Name: "X", Currency: "USD", Cycle: "monthly", Amount: 100, Renews: "soon"},
		{Name: "X", Currency: "USD", Cycle: "monthly", Amount: 100, Renews: "2027-01-01", CancelURL: "http://example.org"},
		{Name: "X", Currency: "USD", Cycle: "monthly", Amount: 100, Renews: "2027-01-01", State: "gone"},
	}
	for i, in := range bad {
		in.ChangeID = cid()
		if _, err := f.l.CreateSubscription(f.ctx(), f.mo, in); !errors.Is(err, ErrBad) {
			t.Fatalf("%d: %v", i, err)
		}
	}
	v := newSub(t, f, SubscriptionInput{})
	// somebody else's personal ledger holds none of it, an admin included
	for _, who := range []string{"jules", "robin"} {
		a := f.jules
		if who == "robin" {
			a = f.robin
		}
		list, _, _ := f.l.Subscriptions(f.ctx(), a)
		if len(list) != 0 {
			t.Fatalf("%s saw %d subscriptions", who, len(list))
		}
		if err := f.l.DeleteSubscription(f.ctx(), a, v.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s: %v", who, err)
		}
	}
	if err := f.l.DeleteSubscription(f.ctx(), f.mo, v.ID); err != nil {
		t.Fatal(err)
	}
}
